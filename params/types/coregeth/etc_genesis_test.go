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

package coregeth

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"testing"
)

func decodeETCConfig(t *testing.T, input string) *CoreGethChainConfig {
	t.Helper()
	c := new(CoreGethChainConfig)
	if err := json.Unmarshal([]byte(input), c); err != nil {
		t.Fatal(err)
	}
	return c
}

// networkId defaults to chainId, and ecip1017EraRounds to 5,000,000.
func TestETCGenesisConfigDefaults(t *testing.T) {
	c := decodeETCConfig(t, `{"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 0, "dieHardBlock": 0, "gothamBlock": 0}`)
	if c.NetworkID != 63 {
		t.Errorf("networkId: have %d, want 63", c.NetworkID)
	}
	if r := c.ECIP1017EraRounds; r == nil || r.Uint64() != 5_000_000 {
		t.Errorf("ecip1017EraRounds: have %v, want 5000000", r)
	}
	if c.Ethash == nil {
		t.Error("no Ethash config")
	}
}

// Keys that the format does not define are ignored, also those of the
// core-geth schema, and a fork whose key is absent never activates.
func TestETCGenesisConfigUnknownKeys(t *testing.T) {
	want := decodeETCConfig(t, `{"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 0, "dieHardBlock": 0}`)
	have := decodeETCConfig(t, `{"chainId": 63, "homesteadBlock": 0, "gasRepriceBlock": 0, "dieHardBlock": 0,
		"fooBlock": 1, "eip1559FBlock": 0, "requireBlockHashes": {"1": "0x01"}, "blockReward": {"0x0": "0x1"}, "ethash": "etchash"}`)
	if !reflect.DeepEqual(have, want) {
		t.Errorf("unknown keys not ignored:\nhave %+v\nwant %+v", have, want)
	}
	if have.EIP150Block == nil || have.EIP150Block.Sign() != 0 || have.EIP155Block == nil {
		t.Errorf("fork keys not translated: %+v", have)
	}
	if have.ECIP1017FBlock != nil || have.EIP1559FBlock != nil || have.RequireBlockHashes != nil {
		t.Errorf("absent fork or unknown key set: %+v", have)
	}
}

// The ECIP-1010 pause runs from Die Hard to Gotham. Without Gotham it does not
// end, and with Gotham at Die Hard there is none.
func TestETCGenesisConfigBombPause(t *testing.T) {
	for _, tc := range []struct {
		config        string
		pause, length uint64
		none          bool
	}{
		{`{"dieHardBlock": 3000000, "gothamBlock": 5000000}`, 3_000_000, 2_000_000, false},
		{`{"dieHardBlock": 100}`, 100, math.MaxUint64 - 100, false},
		{`{"dieHardBlock": 0, "gothamBlock": 0}`, 0, 0, true},
	} {
		c := decodeETCConfig(t, tc.config)
		if tc.none {
			if c.ECIP1010PauseBlock != nil || c.ECIP1010Length != nil {
				t.Errorf("%s: pause %v, length %v, want none", tc.config, c.ECIP1010PauseBlock, c.ECIP1010Length)
			}
			continue
		}
		if c.ECIP1010PauseBlock == nil || c.ECIP1010PauseBlock.Uint64() != tc.pause ||
			c.ECIP1010Length == nil || c.ECIP1010Length.Uint64() != tc.length {
			t.Errorf("%s: pause %v, length %v, want %d, %d", tc.config, c.ECIP1010PauseBlock, c.ECIP1010Length, tc.pause, tc.length)
		}
	}
}

// A config in the core-geth schema is read as before.
func TestETCGenesisConfigCoreGethSchema(t *testing.T) {
	c := decodeETCConfig(t, `{"networkId": 7, "chainId": 63, "eip2FBlock": 5, "ecbp1100FBlock": 10, "ethash": {}}`)
	if c.NetworkID != 7 || c.EIP2FBlock.Uint64() != 5 || c.ECBP1100FBlock.Uint64() != 10 || c.Ethash == nil {
		t.Errorf("core-geth schema: %+v", c)
	}
}

// waspBlock sets the transitions of Wasp at its block. The EIP-1559 fee
// parameters of Wasp are set with or without it.
func TestETCGenesisConfigWasp(t *testing.T) {
	c := decodeETCConfig(t, `{"chainId": 63, "spiralBlock": 0, "waspBlock": 10}`)
	for name, b := range map[string]*big.Int{
		"EIP-1153": c.EIP1153FBlock, "EIP-1559": c.EIP1559FBlock, "EIP-5656": c.EIP5656FBlock,
		"EIP-6780": c.EIP6780FBlock, "EIP-7702": c.EIP7702FBlock,
	} {
		if b == nil || b.Uint64() != 10 {
			t.Errorf("%s: have %v, want 10", name, b)
		}
	}
	if c.EIP3198FBlock != nil {
		t.Errorf("EIP-3198: have %v, want none", c.EIP3198FBlock)
	}
	for _, input := range []string{`{"spiralBlock": 0, "waspBlock": 10}`, `{"spiralBlock": 0}`} {
		c := decodeETCConfig(t, input)
		if c.GetElasticityMultiplier() != 1 || c.GetEIP1559InitialBaseFee() != 0 {
			t.Errorf("%s: elasticity multiplier %d, initial base fee %d, want 1, 0",
				input, c.GetElasticityMultiplier(), c.GetEIP1559InitialBaseFee())
		}
	}
	if c := decodeETCConfig(t, `{"spiralBlock": 0}`); c.EIP1559FBlock != nil || c.EIP7702FBlock != nil {
		t.Errorf("Wasp set without waspBlock: %+v", c)
	}
}
