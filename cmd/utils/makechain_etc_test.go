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

package utils

import (
	"encoding/json"
	"flag"
	"reflect"
	"testing"

	"github.com/ethereum/go-ethereum/consensus/beacon"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/node"
	"github.com/ethereum/go-ethereum/p2p"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/triedb"
	"github.com/urfave/cli/v2"
)

// Tests that MakeChain, used by the import and export commands, takes the
// ECIP-1099 block from the chain config stored in the database when no
// network flag is given, in read-write and read-only mode.
func TestMakeChainECIP1099FromStoredConfig(t *testing.T) {
	dir := t.TempDir()
	stack, err := node.New(&node.Config{DataDir: dir, P2P: p2p.Config{NoDiscovery: true, NoDial: true}})
	if err != nil {
		t.Fatal(err)
	}
	db, err := stack.OpenDatabaseWithFreezer("chaindata", 0, 0, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	genesis := new(genesisT.Genesis)
	if err := json.Unmarshal([]byte(`{
		"config": {"networkId": 4242, "chainId": 4242, "ethash": {}, "ecip1099FBlock": 60000},
		"difficulty": "0x20000", "gasLimit": "0x2fefd8", "alloc": {}
	}`), genesis); err != nil {
		t.Fatal(err)
	}
	if _, _, err := core.SetupGenesisBlock(db, triedb.NewDatabase(db, nil), genesis); err != nil {
		t.Fatal(err)
	}
	db.Close()
	stack.Close()

	for _, readonly := range []bool{false, true} {
		stack, err := node.New(&node.Config{DataDir: dir, P2P: p2p.Config{NoDiscovery: true, NoDial: true}})
		if err != nil {
			t.Fatal(err)
		}
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.String(GCModeFlag.Name, "full", "")
		fs.String(StateSchemeFlag.Name, "", "")
		fs.Int(CacheFlag.Name, 1024, "")
		fs.Int(CacheDatabaseFlag.Name, 50, "")
		fs.Int(FDLimitFlag.Name, 128, "")
		fs.Bool(SnapshotFlag.Name, false, "")
		chain, chainDb := MakeChain(cli.NewContext(cli.NewApp(), fs, nil), stack, readonly)

		ethash := reflect.ValueOf(chain.Engine().(*beacon.Beacon).InnerEngine()).Elem()
		block := ethash.FieldByName("config").FieldByName("ECIP1099Block")
		if block.IsNil() || block.Elem().Uint() != 60_000 {
			t.Errorf("readonly %v: ethash ECIP-1099 block: have %v, want 60000", readonly, block)
		}
		chain.Stop()
		chainDb.Close()
		stack.Close()
	}
}
