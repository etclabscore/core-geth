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

package legacypool

import (
	"errors"
	"math/big"
	"sync/atomic"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/event"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/vars"
	"github.com/holiman/uint256"
)

// etcWaspTestChain is a testBlockChain whose head number can be moved, with
// the zero base fee of ETC Wasp.
type etcWaspTestChain struct {
	*testBlockChain
	number atomic.Uint64
}

func (bc *etcWaspTestChain) CurrentBlock() *types.Header {
	head := bc.testBlockChain.CurrentBlock()
	head.Number = new(big.Int).SetUint64(bc.number.Load())
	head.BaseFee = new(big.Int)
	return head
}

// TestETCWaspTxTypes checks the pool on an ETC Wasp style config: EIP-1559
// from block 0 with elasticity 1 and initial base fee 0, and EIP-7702 from
// block 1. Type 3 is always rejected, type 4 only before the EIP-7702 block,
// and type 2 and 4 transactions that only pay a tip are accepted with base
// fee 0. See https://github.com/orgs/ethereumclassic/discussions/593.
func TestETCWaspTxTypes(t *testing.T) {
	t.Parallel()

	one, zero := uint64(1), uint64(0)
	config := &coregeth.CoreGethChainConfig{
		NetworkID:                   1,
		ChainID:                     big.NewInt(61),
		Ethash:                      new(ctypes.EthashConfig),
		EIP155Block:                 big.NewInt(0),
		EIP2028FBlock:               big.NewInt(0),
		EIP2565FBlock:               big.NewInt(0),
		EIP2718FBlock:               big.NewInt(0),
		EIP2929FBlock:               big.NewInt(0),
		EIP2930FBlock:               big.NewInt(0),
		EIP1559FBlock:               big.NewInt(0),
		EIP1559ElasticityMultiplier: &one,
		EIP1559InitialBaseFee:       &zero,
		EIP7702FBlock:               big.NewInt(1),
	}
	statedb, _ := state.New(types.EmptyRootHash, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
	blockchain := &etcWaspTestChain{testBlockChain: newTestBlockChain(config, 1000000, statedb, new(event.Feed))}

	pool := New(testTxPoolConfig, blockchain)
	pool.Init(testTxPoolConfig.PriceLimit, blockchain.CurrentBlock(), makeAddressReserver())
	defer pool.Close()

	var (
		key, _     = crypto.GenerateKey()
		authKey, _ = crypto.GenerateKey()
		addr       = crypto.PubkeyToAddress(key.PublicKey)
		signer     = types.LatestSignerForChainID(config.ChainID)
		chainID    = uint256.MustFromBig(config.ChainID)
		tip        = uint256.NewInt(testTxPoolConfig.PriceLimit)
	)
	testAddBalance(pool, addr, big.NewInt(vars.Ether))

	auth, err := types.SignSetCode(authKey, types.SetCodeAuthorization{ChainID: *chainID, Address: common.Address{0x42}})
	if err != nil {
		t.Fatal(err)
	}
	setCode := func(nonce uint64) *types.Transaction {
		return types.MustSignNewTx(key, signer, &types.SetCodeTx{
			ChainID:   chainID,
			Nonce:     nonce,
			GasTipCap: tip,
			GasFeeCap: tip,
			Gas:       100000,
			To:        common.Address{0xaa},
			AuthList:  []types.SetCodeAuthorization{auth},
		})
	}
	blob := types.MustSignNewTx(key, signer, &types.BlobTx{
		ChainID:    chainID,
		Nonce:      0,
		GasTipCap:  tip,
		GasFeeCap:  tip,
		Gas:        100000,
		To:         common.Address{0xaa},
		BlobFeeCap: uint256.NewInt(1),
		BlobHashes: []common.Hash{{0x01}},
	})

	// Block 0: EIP-7702 is not active yet.
	if err := pool.addRemoteSync(blob); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Fatalf("type 3 before EIP-7702: have %v, want %v", err, core.ErrTxTypeNotSupported)
	}
	if err := pool.addRemoteSync(setCode(0)); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Fatalf("type 4 before EIP-7702: have %v, want %v", err, core.ErrTxTypeNotSupported)
	}
	dynamic := types.MustSignNewTx(key, signer, &types.DynamicFeeTx{
		ChainID:   config.ChainID,
		Nonce:     0,
		GasTipCap: tip.ToBig(),
		GasFeeCap: tip.ToBig(),
		Gas:       vars.TxGas,
		To:        &common.Address{0xaa},
	})
	if err := pool.addRemoteSync(dynamic); err != nil {
		t.Fatalf("tip-only type 2 with base fee 0: %v", err)
	}

	// Block 1: EIP-7702 is active.
	blockchain.number.Store(1)
	<-pool.requestReset(nil, nil)
	if err := pool.addRemoteSync(blob); !errors.Is(err, core.ErrTxTypeNotSupported) {
		t.Fatalf("type 3 after EIP-7702: have %v, want %v", err, core.ErrTxTypeNotSupported)
	}
	if err := pool.addRemoteSync(setCode(1)); err != nil {
		t.Fatalf("tip-only type 4 after EIP-7702 with base fee 0: %v", err)
	}
	if pending, _ := pool.Stats(); pending != 2 {
		t.Fatalf("pending transactions: have %d, want 2", pending)
	}
}

// TestETCWaspZeroFeeFromNewAccount checks that an account that is not in the
// state yet is not treated as delegated. With base fee 0 a local transaction
// can cost nothing, so such an account passes the balance check and can have
// more than one transaction in flight.
func TestETCWaspZeroFeeFromNewAccount(t *testing.T) {
	t.Parallel()

	one, zero := uint64(1), uint64(0)
	config := &coregeth.CoreGethChainConfig{
		NetworkID:                   1,
		ChainID:                     big.NewInt(61),
		Ethash:                      new(ctypes.EthashConfig),
		EIP155Block:                 big.NewInt(0),
		EIP2028FBlock:               big.NewInt(0),
		EIP2565FBlock:               big.NewInt(0),
		EIP2718FBlock:               big.NewInt(0),
		EIP2929FBlock:               big.NewInt(0),
		EIP2930FBlock:               big.NewInt(0),
		EIP1559FBlock:               big.NewInt(0),
		EIP1559ElasticityMultiplier: &one,
		EIP1559InitialBaseFee:       &zero,
		EIP7702FBlock:               big.NewInt(0),
	}
	statedb, _ := state.New(types.EmptyRootHash, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
	blockchain := &etcWaspTestChain{testBlockChain: newTestBlockChain(config, 1000000, statedb, new(event.Feed))}

	pool := New(testTxPoolConfig, blockchain)
	pool.Init(testTxPoolConfig.PriceLimit, blockchain.CurrentBlock(), makeAddressReserver())
	defer pool.Close()

	key, _ := crypto.GenerateKey()
	signer := types.NewEIP155Signer(config.ChainID)
	for nonce := uint64(0); nonce < 3; nonce++ {
		tx, err := types.SignTx(types.NewTransaction(nonce, common.Address{0x01}, new(big.Int), vars.TxGas, new(big.Int), nil), signer, key)
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.addLocal(tx); err != nil {
			t.Fatalf("nonce %d: %v", nonce, err)
		}
	}
	if pending, queued := pool.Stats(); pending != 3 || queued != 0 {
		t.Fatalf("pending %d queued %d, want 3 and 0", pending, queued)
	}
}
