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

package core

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/params/vars"
)

// The gas limit cap of 2^63-1 is a client rule that the specification does
// not have, so the ECES fixtures cannot check it. The chain uses the Ethereum
// Classic mainnet configuration.

// A header's gas limit may not exceed 2^63-1, even when it is within the
// adjustment bound of its parent's.
func TestHeaderGasLimitAbove2p63m1(t *testing.T) {
	gspec := &genesisT.Genesis{
		Config:     params.ClassicChainConfig,
		GasLimit:   vars.MaxGasLimit,
		Difficulty: big.NewInt(131072),
		Alloc:      genesisT.GenesisAlloc{},
	}
	_, blocks, _ := GenerateChainWithGenesis(gspec, ethash.NewFaker(), 1, nil)
	header := blocks[0].Header()
	header.GasLimit = vars.MaxGasLimit + 1
	block := types.NewBlockWithHeader(header)

	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), DefaultCacheConfigWithScheme(rawdb.HashScheme), gspec, nil, ethash.NewFaker(), vm.Config{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer chain.Stop()
	if _, err := chain.InsertChain(types.Blocks{block}); err == nil || !strings.Contains(err.Error(), "invalid gasLimit") {
		t.Fatalf("block with gas limit 2^63 imported with error %v, want invalid gasLimit", err)
	}
}
