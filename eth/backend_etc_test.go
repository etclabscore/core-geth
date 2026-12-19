// Copyright 2026 The core-geth Authors
// This file is part of the core-geth library.
//
// The core-geth library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The core-geth library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the core-geth library. If not, see <http://www.gnu.org/licenses/>.

package eth

import (
	"encoding/json"
	"math/big"
	"reflect"
	"testing"

	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/triedb"
)

// ecip1099Genesis decodes a genesis file of a private network, as geth init
// does. ecip1099 is the value of ecip1099FBlock, or absent when negative.
func ecip1099Genesis(t *testing.T, ecip1099 int64) *genesisT.Genesis {
	t.Helper()
	config := map[string]interface{}{"networkId": 4242, "chainId": 4242, "ethash": map[string]interface{}{}}
	if ecip1099 >= 0 {
		config["ecip1099FBlock"] = ecip1099
	}
	b, err := json.Marshal(map[string]interface{}{
		"config": config, "difficulty": "0x20000", "gasLimit": "0x2fefd8", "alloc": map[string]interface{}{},
	})
	if err != nil {
		t.Fatal(err)
	}
	g := new(genesisT.Genesis)
	if err := json.Unmarshal(b, g); err != nil {
		t.Fatal(err)
	}
	return g
}

// engineECIP1099 starts the eth service on a data directory that holds the
// genesis stored, if any, with the genesis of a network flag, if any, and an
// ECIP-1099 block set in its ethash config, if any, and returns the ECIP-1099
// block of its ethash engine.
func engineECIP1099(t *testing.T, stored, flag *genesisT.Genesis, configured *uint64) *uint64 {
	t.Helper()
	stack, err := node.New(&node.Config{DataDir: t.TempDir(), P2P: p2p.Config{NoDiscovery: true, NoDial: true}})
	if err != nil {
		t.Fatal(err)
	}
	defer stack.Close()
	if stored != nil {
		db, err := stack.OpenDatabaseWithFreezer("chaindata", 0, 0, "", "", false)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := core.SetupGenesisBlock(db, triedb.NewDatabase(db, nil), stored); err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
	config := ethconfig.Defaults
	config.Genesis = flag
	config.Ethash.DatasetDir = t.TempDir()
	config.Ethash.CacheDir = t.TempDir()
	config.Ethash.ECIP1099Block = configured
	eth, err := New(stack, &config)
	if err != nil {
		t.Fatal(err)
	}
	if err := stack.Start(); err != nil {
		t.Fatal(err)
	}
	ethash := reflect.ValueOf(eth.engine.(*beacon.Beacon).InnerEngine()).Elem()
	block := ethash.FieldByName("config").FieldByName("ECIP1099Block")
	if block.IsNil() {
		return nil
	}
	n := block.Elem().Uint()
	return &n
}

// Tests that the ethash engine takes the ECIP-1099 block from the chain
// config stored in the database when geth starts without a network flag, as
// after geth init with a genesis file, and from the genesis of a network flag
// when there is one.
func TestECIP1099FromStoredConfig(t *testing.T) {
	for _, tc := range []struct {
		name         string
		stored, flag *genesisT.Genesis
		configured   *uint64
		want         *uint64
	}{
		{"stored config", ecip1099Genesis(t, 60_000), nil, nil, newUint64(60_000)},
		{"stored config without ECIP-1099", ecip1099Genesis(t, -1), nil, nil, nil},
		{"empty data directory", nil, nil, nil, nil},
		{"network flag over the stored config", ecip1099Genesis(t, -1), ecip1099Genesis(t, 60_000), nil, newUint64(60_000)},
		{"ethash config kept without stored ECIP-1099", ecip1099Genesis(t, -1), nil, newUint64(120_000), newUint64(120_000)},
		{"stored config over the ethash config", ecip1099Genesis(t, 60_000), nil, newUint64(120_000), newUint64(60_000)},
		{"network flag over the ethash config", nil, ecip1099Genesis(t, -1), newUint64(120_000), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			have := engineECIP1099(t, tc.stored, tc.flag, tc.configured)
			if (have == nil) != (tc.want == nil) || (have != nil && *have != *tc.want) {
				t.Errorf("ethash ECIP-1099 block: have %v, want %v", ptrString(have), ptrString(tc.want))
			}
		})
	}
}

func TestECIP1099Block(t *testing.T) {
	stored := &coregeth.CoreGethChainConfig{Ethash: new(ctypes.EthashConfig), ECIP1099FBlock: big.NewInt(5)}
	flag := &genesisT.Genesis{Config: &coregeth.CoreGethChainConfig{Ethash: new(ctypes.EthashConfig), ECIP1099FBlock: big.NewInt(7)}}
	flagWithout := &genesisT.Genesis{Config: &coregeth.CoreGethChainConfig{Ethash: new(ctypes.EthashConfig)}}
	for _, tc := range []struct {
		name    string
		genesis *genesisT.Genesis
		stored  ctypes.ChainConfigurator
		want    *uint64
	}{
		{"network flag", flag, stored, newUint64(7)},
		{"network flag without ECIP-1099", flagWithout, stored, nil},
		{"genesis without config", &genesisT.Genesis{}, stored, newUint64(5)},
		{"stored config", nil, stored, newUint64(5)},
		{"stored config without ECIP-1099", nil, &coregeth.CoreGethChainConfig{Ethash: new(ctypes.EthashConfig)}, nil},
		{"none", nil, nil, nil},
	} {
		have := ethconfig.ECIP1099Block(tc.genesis, tc.stored)
		if (have == nil) != (tc.want == nil) || (have != nil && *have != *tc.want) {
			t.Errorf("%s: have %v, want %v", tc.name, ptrString(have), ptrString(tc.want))
		}
	}
}

func newUint64(n uint64) *uint64 { return &n }

func ptrString(n *uint64) interface{} {
	if n == nil {
		return "none"
	}
	return *n
}
