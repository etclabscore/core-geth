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

package forkid

import (
	"encoding/json"
	"math/big"
	"reflect"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/confp"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/params/types/goethereum"
)

// Conformance of the Ethereum Classic genesis file format
// (https://github.com/etc-clients#ethereum-classic-genesis-file-format). The
// mainnet and Mordor files are built here: the genesis fields and fork blocks
// of each network, and the alloc of the client's preset in the alloc format
// of EIP-7949.

// etcGenesisAlloc returns the alloc of a preset in the alloc format of
// EIP-7949. The accounts of the presets have only a balance.
func etcGenesisAlloc(t *testing.T, alloc genesisT.GenesisAlloc) map[string]interface{} {
	t.Helper()
	m := make(map[string]interface{}, len(alloc))
	for addr, account := range alloc {
		if len(account.Code) != 0 || len(account.Storage) != 0 || account.Nonce != 0 || account.PrivateKey != nil {
			t.Fatalf("account %x of the preset has more than a balance", addr)
		}
		m[hexutil.Encode(addr[:])] = map[string]string{"balance": hexutil.EncodeBig(account.Balance)}
	}
	return m
}

// mainnetETCGenesis returns the mainnet genesis file of the format, as a JSON
// object.
func mainnetETCGenesis(t *testing.T) map[string]interface{} {
	t.Helper()
	return map[string]interface{}{
		"config": map[string]interface{}{
			"chainId":                   61,
			"networkId":                 1,
			"homesteadBlock":            1_150_000,
			"gasRepriceBlock":           2_500_000,
			"dieHardBlock":              3_000_000,
			"gothamBlock":               5_000_000,
			"defuseDifficultyBombBlock": 5_900_000,
			"atlantisBlock":             8_772_000,
			"aghartaBlock":              9_573_000,
			"phoenixBlock":              10_500_839,
			"thanosBlock":               11_700_000,
			"magnetoBlock":              13_189_133,
			"mystiqueBlock":             14_525_000,
			"spiralBlock":               19_250_000,
		},
		"nonce":      "0x42",
		"extraData":  "0x11bbe8db4e347b4e8c937c1c8370e4b5ed33adb3db69cbdb7a38e1e50b1b82fa",
		"gasLimit":   "0x1388",
		"difficulty": "0x400000000",
		"alloc":      etcGenesisAlloc(t, params.DefaultClassicGenesisBlock().Alloc),
	}
}

// mordorETCGenesis returns the Mordor genesis file of the format, as a JSON
// object. The Mordor preset has no accounts.
func mordorETCGenesis(t *testing.T) map[string]interface{} {
	t.Helper()
	return map[string]interface{}{
		"config": map[string]interface{}{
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
		},
		"nonce":      "0x0",
		"timestamp":  "0x5d9676db",
		"extraData":  "0x70686f656e697820636869636b656e206162737572642062616e616e61",
		"gasLimit":   "0x2fefd8",
		"difficulty": "0x20000",
		"mixhash":    "0x0000000000000000000000000000000000000000000000000000000000000000",
		"coinbase":   "0x0000000000000000000000000000000000000000",
		"alloc":      etcGenesisAlloc(t, params.DefaultMordorGenesisBlock().Alloc),
	}
}

// decodeETCGenesis decodes m as a genesis file is decoded.
func decodeETCGenesis(t *testing.T, m map[string]interface{}) *genesisT.Genesis {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	g := new(genesisT.Genesis)
	if err := json.Unmarshal(b, g); err != nil {
		t.Fatal(err)
	}
	return g
}

// etcPresetOnlyKeys are the config keys that the format leaves to the
// presets: MESS, the block hashes required from peers and the supported
// protocol versions.
var etcPresetOnlyKeys = []string{"ecbp1100FBlock", "ecbp1100DeactivateFBlockFBlock", "requireBlockHashes", "supportedProtocolVersions"}

// etcConfigJSON returns a config as a JSON object, without etcPresetOnlyKeys.
// When fromFile is set, those keys must be absent or null.
func etcConfigJSON(t *testing.T, c ctypes.ChainConfigurator, fromFile bool) map[string]interface{} {
	t.Helper()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range etcPresetOnlyKeys {
		if v := m[k]; fromFile && v != nil {
			t.Errorf("config from the file sets %s: %v", k, v)
		}
		delete(m, k)
	}
	return m
}

// The mainnet and Mordor files give the genesis block, the fork identifiers
// and the consensus config of the --classic and --mordor presets.
func TestETCGenesisConformance(t *testing.T) {
	for _, tc := range []struct {
		name    string
		file    func(t *testing.T) map[string]interface{}
		hash    common.Hash
		preset  *coregeth.CoreGethChainConfig
		genesis *genesisT.Genesis
	}{
		{"mainnet", mainnetETCGenesis, common.HexToHash("0xd4e56740f876aef8c010b86a40d5f56745a118d0906a34e69aec8c0db1cb8fa3"),
			params.ClassicChainConfig, params.DefaultClassicGenesisBlock()},
		{"mordor", mordorETCGenesis, common.HexToHash("0xa68ebde7932eccb177d38d55dcc6461a019dd795a681e59b5a3e4f3a7259a3f1"),
			params.MordorChainConfig, params.DefaultMordorGenesisBlock()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := decodeETCGenesis(t, tc.file(t))
			block := core.GenesisToBlock(g, nil)
			if block.Hash() != tc.hash {
				t.Fatalf("genesis hash: have %x, want %x", block.Hash(), tc.hash)
			}
			if have, want := etcConfigJSON(t, g.Config, true), etcConfigJSON(t, tc.preset, false); !reflect.DeepEqual(have, want) {
				t.Errorf("config differs from the preset:\nhave %v\nwant %v", have, want)
			}
			presetBlock := core.GenesisToBlock(tc.genesis, nil)
			forks := confp.BlockForks(tc.preset)
			if len(forks) == 0 {
				t.Fatal("preset has no forks")
			}
			for _, fork := range forks {
				for _, head := range []uint64{fork - 1, fork} {
					if have, want := NewID(g.Config, block, head, 0), NewID(tc.preset, presetBlock, head, 0); have != want {
						t.Errorf("fork id at block %d: have %v, preset %v", head, have, want)
					}
				}
			}
		})
	}
}

// A fork whose key is absent never activates, and is not in the fork
// identifier.
func TestETCGenesisAbsentFork(t *testing.T) {
	m := mordorETCGenesis(t)
	delete(m["config"].(map[string]interface{}), "spiralBlock")
	g := decodeETCGenesis(t, m)
	for _, f := range []func() *uint64{
		g.Config.GetEIP3651Transition, g.Config.GetEIP3855Transition,
		g.Config.GetEIP3860Transition, g.Config.GetEIP6049Transition,
	} {
		if g.Config.IsEnabled(f, big.NewInt(100_000_000)) {
			t.Error("a Spiral EIP is enabled without spiralBlock")
		}
	}
	want := []uint64{301_243, 999_983, 2_520_000, 3_985_893, 5_520_000}
	if have := confp.BlockForks(g.Config); !reflect.DeepEqual(have, want) {
		t.Errorf("forks: have %v, want %v", have, want)
	}
}

// A config key and a top-level field that the format does not define are
// ignored.
func TestETCGenesisUnknownKeys(t *testing.T) {
	want := decodeETCGenesis(t, mordorETCGenesis(t))
	m := mordorETCGenesis(t)
	m["config"].(map[string]interface{})["fooBlock"] = 100
	m["config"].(map[string]interface{})["blockReward"] = map[string]string{"0x0": "0x1"}
	m["fooField"] = "0x1"
	have := decodeETCGenesis(t, m)
	if !reflect.DeepEqual(have, want) {
		t.Errorf("genesis with unknown keys differs:\nhave %+v\nwant %+v", have, want)
	}
}

// The mix hash is read under its EIP-7949 name, mixhash.
func TestETCGenesisMixhash(t *testing.T) {
	m := mordorETCGenesis(t)
	want := common.HexToHash("0x0102030405060708091011121314151617181920212223242526272829303132")
	m["mixhash"] = want.Hex()
	if have := decodeETCGenesis(t, m).Mixhash; have != want {
		t.Errorf("mixhash: have %x, want %x", have, want)
	}
}

// A file without config is not in the format, and is read as before: with
// the go-ethereum schema, which "difficulty" selects, and an empty config.
func TestETCGenesisNoConfig(t *testing.T) {
	m := mordorETCGenesis(t)
	delete(m, "config")
	g := decodeETCGenesis(t, m)
	if c, ok := g.Config.(*goethereum.ChainConfig); !ok || !reflect.DeepEqual(c, &goethereum.ChainConfig{}) {
		t.Errorf("config %T %+v, want an empty go-ethereum config", g.Config, g.Config)
	}
}

// A mainnet file with waspBlock gives the config and the fork identifiers of
// the --classic preset with the transitions of Wasp at that block.
func TestETCGenesisWasp(t *testing.T) {
	const wasp = 25_000_000
	m := mainnetETCGenesis(t)
	m["config"].(map[string]interface{})["waspBlock"] = wasp
	g := decodeETCGenesis(t, m)

	preset := *params.ClassicChainConfig
	for _, f := range []**big.Int{
		&preset.EIP1153FBlock, &preset.EIP1559FBlock, &preset.EIP5656FBlock,
		&preset.EIP6780FBlock, &preset.EIP7702FBlock,
	} {
		*f = big.NewInt(wasp)
	}
	if have, want := etcConfigJSON(t, g.Config, true), etcConfigJSON(t, &preset, false); !reflect.DeepEqual(have, want) {
		t.Errorf("config differs from the preset with Wasp:\nhave %v\nwant %v", have, want)
	}
	block := core.GenesisToBlock(g, nil)
	presetBlock := core.GenesisToBlock(params.DefaultClassicGenesisBlock(), nil)
	for _, head := range []uint64{wasp - 1, wasp} {
		if have, want := NewID(g.Config, block, head, 0), NewID(&preset, presetBlock, head, 0); have != want {
			t.Errorf("fork id at block %d: have %v, preset %v", head, have, want)
		}
	}
	if NewID(g.Config, block, wasp-1, 0) == NewID(g.Config, block, wasp, 0) {
		t.Error("the fork id does not change at waspBlock")
	}
}
