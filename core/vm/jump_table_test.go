// Copyright 2022 The go-ethereum Authors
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

package vm

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
)

// TestJumpTableCopy tests that deep copy is necessary to prevent modify shared jump table
func TestJumpTableCopy(t *testing.T) {
	zero := uint64(0)
	tbl := instructionSetForConfig(params.TestChainConfig, true, big.NewInt(0), &zero)
	require.Equal(t, uint64(0), tbl[SLOAD].constantGas)

	// a deep copy won't modify the shared jump table
	deepCopy := copyJumpTable(tbl)
	deepCopy[SLOAD].constantGas = 100
	require.Equal(t, uint64(100), deepCopy[SLOAD].constantGas)
	require.Equal(t, uint64(0), tbl[SLOAD].constantGas)
}

// TestMintMeCLZActivation checks that EIP-7939 (CLZ) is an invalid opcode on
// MintMe before block 13,548,000 and a valid one at and after that block.
func TestMintMeCLZActivation(t *testing.T) {
	const fork = 13_548_000
	zero := uint64(0)
	for _, tc := range []struct {
		block   uint64
		enabled bool
	}{
		{0, false},
		{fork - 1, false},
		{fork, true},
		{fork + 1, true},
	} {
		tbl := instructionSetForConfig(params.MintMeChainConfig, false, new(big.Int).SetUint64(tc.block), &zero)
		op := tbl[CLZ]
		if got := op.HasCost(); got != tc.enabled {
			t.Fatalf("block %d: CLZ defined = %v, want %v", tc.block, got, tc.enabled)
		}
		if tc.enabled {
			require.Equal(t, GasFastStep, op.constantGas)
			require.Equal(t, 1, op.minStack)
			require.Equal(t, maxStack(1, 1), op.maxStack)
		}
	}

	// Execute PUSH1 1, CLZ, PUSH1 0, MSTORE, PUSH1 32, PUSH1 0, RETURN.
	code := common.FromHex("60011e60005260206000f3")
	to := common.Address{0xc1}
	for _, tc := range []struct {
		block   uint64
		wantErr bool
		want    uint64
	}{
		{fork - 1, true, 0},
		{fork, false, 255},
	} {
		statedb, _ := state.New(types.EmptyRootHash, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
		statedb.CreateAccount(to)
		statedb.SetCode(to, code)
		blockCtx := BlockContext{
			CanTransfer: func(StateDB, common.Address, *uint256.Int) bool { return true },
			Transfer:    func(StateDB, common.Address, common.Address, *uint256.Int) {},
			BlockNumber: new(big.Int).SetUint64(tc.block),
			Difficulty:  big.NewInt(1),
		}
		evm := NewEVM(blockCtx, TxContext{}, statedb, params.MintMeChainConfig, Config{})
		ret, _, err := evm.Call(AccountRef(common.Address{}), to, nil, 100000, new(uint256.Int))
		if tc.wantErr {
			if err == nil {
				t.Fatalf("block %d: expected invalid opcode error, got none", tc.block)
			}
			continue
		}
		if err != nil {
			t.Fatalf("block %d: unexpected error: %v", tc.block, err)
		}
		if got := new(uint256.Int).SetBytes(ret).Uint64(); got != tc.want {
			t.Fatalf("block %d: clz(1) = %d, want %d", tc.block, got, tc.want)
		}
	}
}
