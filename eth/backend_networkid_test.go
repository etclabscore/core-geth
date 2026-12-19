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
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/eth/ethconfig"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/triedb"
)

// startWithStoredConfig initializes a data directory with a genesis of the
// given config, then starts the eth service on it with no genesis and the
// given network id, as geth does without a network flag.
func startWithStoredConfig(t *testing.T, config *coregeth.CoreGethChainConfig, networkID uint64) *Ethereum {
	t.Helper()
	stack, err := node.New(&node.Config{DataDir: t.TempDir(), P2P: p2p.Config{NoDiscovery: true, NoDial: true}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stack.Close() })
	db, err := stack.OpenDatabaseWithFreezer("chaindata", 0, 0, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	genesis := &genesisT.Genesis{Config: config, Difficulty: big.NewInt(0x20000), GasLimit: 0x2fefd8, Alloc: genesisT.GenesisAlloc{}}
	if _, _, err := core.SetupGenesisBlock(db, triedb.NewDatabase(db, nil), genesis); err != nil {
		t.Fatal(err)
	}
	db.Close()

	cfg := ethconfig.Defaults
	cfg.Genesis = nil
	cfg.NetworkId = networkID
	cfg.Ethash.DatasetDir = t.TempDir()
	cfg.Ethash.CacheDir = t.TempDir()
	eth, err := New(stack, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	return eth
}

// Tests that the network id of the stored chain config is used when none is
// given, that the chain id is used when the config has none, and that
// --networkid comes first.
func TestNetworkIDFromStoredConfig(t *testing.T) {
	for _, tc := range []struct {
		configNetworkID, flag, want uint64
	}{
		{7, 0, 7},
		{0, 0, 4242},
		{7, 9, 9},
	} {
		config := &coregeth.CoreGethChainConfig{NetworkID: tc.configNetworkID, ChainID: big.NewInt(4242), Ethash: new(ctypes.EthashConfig)}
		if have := startWithStoredConfig(t, config, tc.flag).networkID; have != tc.want {
			t.Errorf("config network id %d, --networkid %d: have %d, want %d", tc.configNetworkID, tc.flag, have, tc.want)
		}
	}
}
