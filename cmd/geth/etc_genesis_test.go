// Copyright 2026 The core-geth Authors
// This file is part of core-geth.
//
// core-geth is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// core-geth is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with core-geth. If not, see <http://www.gnu.org/licenses/>.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// writeETCGenesis writes a genesis file in the Ethereum Classic genesis file
// format (https://github.com/etc-clients#ethereum-classic-genesis-file-format)
// and returns its path.
func writeETCGenesis(t *testing.T, config map[string]interface{}, fields map[string]interface{}) string {
	t.Helper()
	fields["config"] = config
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "genesis.json")
	if err := os.WriteFile(file, b, 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

// runETCGenesis initializes a data directory with a genesis file, starts geth
// on it and returns the output of a console expression.
func runETCGenesis(t *testing.T, file, expr, want string) {
	t.Helper()
	datadir := t.TempDir()
	runGeth(t, "--datadir", datadir, "init", file).WaitExit()
	geth := runGeth(t, "--syncmode=full", "--cache", "16",
		"--datadir", datadir, "--maxpeers", "0", "--port", "0", "--authrpc.port", "0",
		"--nodiscover", "--nat", "none", "--ipcdisable",
		"--exec", expr, "console")
	geth.ExpectRegexp(want)
	geth.ExpectExit()
}

// Tests that geth init with a Mordor genesis file in the format writes the
// Mordor genesis block. The Mordor preset has no accounts.
func TestETCGenesisInitMordor(t *testing.T) {
	t.Parallel()
	file := writeETCGenesis(t, map[string]interface{}{
		"chainId":                   63,
		"networkId":                 7,
		"homesteadBlock":            0,
		"gasRepriceBlock":           0,
		"dieHardBlock":              0,
		"gothamBlock":               0,
		"defuseDifficultyBombBlock": 0,
		"atlantisBlock":             0,
		"aghartaBlock":              301_243,
		"phoenixBlock":              999_983,
		"thanosBlock":               2_520_000,
		"magnetoBlock":              3_985_893,
		"mystiqueBlock":             5_520_000,
		"spiralBlock":               9_957_000,
		"ecip1017EraRounds":         2_000_000,
	}, map[string]interface{}{
		"timestamp":  "0x5d9676db",
		"extraData":  "0x70686f656e697820636869636b656e206162737572642062616e616e61",
		"gasLimit":   "0x2fefd8",
		"difficulty": "0x20000",
		"mixhash":    "0x0000000000000000000000000000000000000000000000000000000000000000",
		"alloc":      map[string]interface{}{},
	})
	runETCGenesis(t, file, "eth.getBlock(0).hash", "0xa68ebde7932eccb177d38d55dcc6461a019dd795a681e59b5a3e4f3a7259a3f1")
}

// Tests that a node started on a network that is not a preset runs with the
// config translated from the file: Gas Reprice at its block, and Spiral,
// whose key is absent, never.
func TestETCGenesisInitPrivate(t *testing.T) {
	t.Parallel()
	file := writeETCGenesis(t, map[string]interface{}{
		"chainId":         4242,
		"homesteadBlock":  0,
		"gasRepriceBlock": 7,
		"dieHardBlock":    7,
		"gothamBlock":     7,
	}, map[string]interface{}{
		"gasLimit":   "0x2fefd8",
		"difficulty": "0x20000",
		"alloc":      map[string]interface{}{},
	})
	runETCGenesis(t, file,
		"c = admin.nodeInfo.protocols.eth.config; [c.eip150Block, c.eip3855FBlock === undefined, c.ecip1017EraRounds]",
		`\[7, true, 5000000\]`)
}

// Tests that a node started from a file with waspBlock runs Wasp from that
// block: EIP-1559 with the initial base fee of Wasp, 0, and EIP-7702.
func TestETCGenesisInitWasp(t *testing.T) {
	t.Parallel()
	config := map[string]interface{}{"chainId": 4243}
	for _, k := range []string{
		"homesteadBlock", "gasRepriceBlock", "dieHardBlock", "gothamBlock", "defuseDifficultyBombBlock",
		"atlantisBlock", "aghartaBlock", "phoenixBlock", "thanosBlock", "magnetoBlock", "mystiqueBlock",
		"spiralBlock", "waspBlock",
	} {
		config[k] = 0
	}
	file := writeETCGenesis(t, config, map[string]interface{}{
		"gasLimit":   "0x2fefd8",
		"difficulty": "0x20000",
		"alloc":      map[string]interface{}{},
	})
	runETCGenesis(t, file,
		"c = admin.nodeInfo.protocols.eth.config; [eth.getBlock(0).baseFeePerGas.toString(), c.eip1559FBlock, c.eip7702FBlock, c.eip3198FBlock === undefined]",
		`\["0", 0, 0, true\]`)
}
