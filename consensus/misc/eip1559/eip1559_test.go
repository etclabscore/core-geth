// Copyright 2021 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package eip1559

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/goethereum"
	"github.com/ethereum/go-ethereum/params/vars"
)

// copyConfig does a _shallow_ copy of a given config. Safe to set new values, but
// do not use e.g. SetInt() on the numbers. For testing only
func copyConfig(original *goethereum.ChainConfig) *goethereum.ChainConfig {
	return &goethereum.ChainConfig{
		ChainID:                 original.ChainID,
		HomesteadBlock:          original.HomesteadBlock,
		DAOForkBlock:            original.DAOForkBlock,
		DAOForkSupport:          original.DAOForkSupport,
		EIP150Block:             original.EIP150Block,
		EIP155Block:             original.EIP155Block,
		EIP158Block:             original.EIP158Block,
		ByzantiumBlock:          original.ByzantiumBlock,
		ConstantinopleBlock:     original.ConstantinopleBlock,
		PetersburgBlock:         original.PetersburgBlock,
		IstanbulBlock:           original.IstanbulBlock,
		MuirGlacierBlock:        original.MuirGlacierBlock,
		BerlinBlock:             original.BerlinBlock,
		LondonBlock:             original.LondonBlock,
		EWASMBlock:              original.EWASMBlock,
		TerminalTotalDifficulty: original.TerminalTotalDifficulty,
		Ethash:                  original.Ethash,
		Clique:                  original.Clique,
	}
}

func config() *goethereum.ChainConfig {
	config := copyConfig(params.TestChainConfig)
	config.LondonBlock = big.NewInt(5)
	return config
}

// TestBlockGasLimits tests the gasLimit checks for blocks both across
// the EIP-1559 boundary and post-1559 blocks
func TestBlockGasLimits(t *testing.T) {
	initial := new(big.Int).SetUint64(vars.InitialBaseFee)

	for i, tc := range []struct {
		pGasLimit uint64
		pNum      int64
		gasLimit  uint64
		ok        bool
	}{
		// Transitions from non-london to london
		{10000000, 4, 20000000, true},  // No change
		{10000000, 4, 20019530, true},  // Upper limit
		{10000000, 4, 20019531, false}, // Upper +1
		{10000000, 4, 19980470, true},  // Lower limit
		{10000000, 4, 19980469, false}, // Lower limit -1
		// London to London
		{20000000, 5, 20000000, true},
		{20000000, 5, 20019530, true},  // Upper limit
		{20000000, 5, 20019531, false}, // Upper limit +1
		{20000000, 5, 19980470, true},  // Lower limit
		{20000000, 5, 19980469, false}, // Lower limit -1
		{40000000, 5, 40039061, true},  // Upper limit
		{40000000, 5, 40039062, false}, // Upper limit +1
		{40000000, 5, 39960939, true},  // lower limit
		{40000000, 5, 39960938, false}, // Lower limit -1
	} {
		parent := &types.Header{
			GasUsed:  tc.pGasLimit / 2,
			GasLimit: tc.pGasLimit,
			BaseFee:  initial,
			Number:   big.NewInt(tc.pNum),
		}
		header := &types.Header{
			GasUsed:  tc.gasLimit / 2,
			GasLimit: tc.gasLimit,
			BaseFee:  initial,
			Number:   big.NewInt(tc.pNum + 1),
		}
		err := VerifyEIP1559Header(config(), parent, header)
		if tc.ok && err != nil {
			t.Errorf("test %d: Expected valid header: %s", i, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("test %d: Expected invalid header", i)
		}
	}
}

// TestCalcBaseFee assumes all blocks are 1559-blocks
func TestCalcBaseFee(t *testing.T) {
	tests := []struct {
		parentBaseFee   int64
		parentGasLimit  uint64
		parentGasUsed   uint64
		expectedBaseFee int64
	}{
		{vars.InitialBaseFee, 20000000, 10000000, vars.InitialBaseFee}, // usage == target
		{vars.InitialBaseFee, 20000000, 9000000, 987500000},            // usage below target
		{vars.InitialBaseFee, 20000000, 11000000, 1012500000},          // usage above target
	}
	for i, test := range tests {
		parent := &types.Header{
			Number:   common.Big32,
			GasLimit: test.parentGasLimit,
			GasUsed:  test.parentGasUsed,
			BaseFee:  big.NewInt(test.parentBaseFee),
		}
		if have, want := CalcBaseFee(config(), parent), big.NewInt(test.expectedBaseFee); have.Cmp(want) != 0 {
			t.Errorf("test %d: have %d  want %d, ", i, have, want)
		}
	}
}

// TestConfigurableFeeMarket checks that a core-geth config with elasticity 1 and
// initial base fee 0 keeps the base fee at zero across the fork block and after
// it, and that leaving the parameters unset keeps the EIP-1559 defaults.
func TestConfigurableFeeMarket(t *testing.T) {
	zero, one := uint64(0), uint64(1)
	pinned := &coregeth.CoreGethChainConfig{
		ChainID:                     big.NewInt(1),
		EIP1559FBlock:               big.NewInt(5),
		EIP1559ElasticityMultiplier: &one,
		EIP1559InitialBaseFee:       &zero,
	}
	defaults := &coregeth.CoreGethChainConfig{
		ChainID:       big.NewInt(1),
		EIP1559FBlock: big.NewInt(5),
	}

	// Defaults are unchanged when the parameters are not set.
	if have, want := defaults.GetElasticityMultiplier(), uint64(vars.DefaultElasticityMultiplier); have != want {
		t.Errorf("default elasticity: have %d, want %d", have, want)
	}
	if have, want := defaults.GetEIP1559InitialBaseFee(), uint64(vars.InitialBaseFee); have != want {
		t.Errorf("default initial base fee: have %d, want %d", have, want)
	}
	// An explicit elasticity multiplier of 0 (only possible from JSON) is
	// returned as is. core.SetupGenesisBlock refuses such a config.
	if have := (&coregeth.CoreGethChainConfig{EIP1559ElasticityMultiplier: &zero}).GetElasticityMultiplier(); have != 0 {
		t.Errorf("elasticity 0: have %d, want 0", have)
	}
	preFork := &types.Header{Number: big.NewInt(4), GasLimit: 10000000}
	if have, want := CalcBaseFee(defaults, preFork), new(big.Int).SetUint64(vars.InitialBaseFee); have.Cmp(want) != 0 {
		t.Errorf("default fork block base fee: have %v, want %v", have, want)
	}
	header := &types.Header{Number: big.NewInt(5), GasLimit: 20000000, BaseFee: new(big.Int).SetUint64(vars.InitialBaseFee)}
	if err := VerifyEIP1559Header(defaults, preFork, header); err != nil {
		t.Errorf("default fork block: gas limit jump rejected: %v", err)
	}

	// Fork block: the base fee is the configured initial value and the gas
	// limit does not jump with elasticity 1.
	if have := CalcBaseFee(pinned, preFork); have.Sign() != 0 {
		t.Errorf("pinned fork block base fee: have %v, want 0", have)
	}
	header = &types.Header{Number: big.NewInt(5), GasLimit: 10000000, BaseFee: new(big.Int)}
	if err := VerifyEIP1559Header(pinned, preFork, header); err != nil {
		t.Errorf("pinned fork block rejected: %v", err)
	}
	header = &types.Header{Number: big.NewInt(5), GasLimit: 20000000, BaseFee: new(big.Int)}
	if err := VerifyEIP1559Header(pinned, preFork, header); err == nil {
		t.Error("pinned fork block: gas limit jump accepted")
	}

	// After the fork the base fee stays zero for full, half full and empty parents.
	for _, gasUsed := range []uint64{10000000, 5000000, 0} {
		parent := &types.Header{Number: big.NewInt(5), GasLimit: 10000000, GasUsed: gasUsed, BaseFee: new(big.Int)}
		if have := CalcBaseFee(pinned, parent); have.Sign() != 0 {
			t.Errorf("gasUsed %d: have base fee %v, want 0", gasUsed, have)
		}
		header := &types.Header{Number: big.NewInt(6), GasLimit: 10000000, BaseFee: new(big.Int)}
		if err := VerifyEIP1559Header(pinned, parent, header); err != nil {
			t.Errorf("gasUsed %d: header rejected: %v", gasUsed, err)
		}
		header.BaseFee = big.NewInt(1)
		if err := VerifyEIP1559Header(pinned, parent, header); err == nil {
			t.Errorf("gasUsed %d: non-zero base fee accepted", gasUsed)
		}
	}
}
