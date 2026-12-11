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
	"bytes"
	"crypto/ecdsa"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/ethash"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/ethereum/go-ethereum/params/vars"
	"github.com/holiman/uint256"
)

// These tests cover the ETC Wasp feature set: EIP-1153, EIP-1559 without
// EIP-3198 and with the base fee pinned at zero, EIP-5656, EIP-6780 and
// EIP-7702, all activated by block number, and the closed transaction type
// list {0, 1, 2, 4}.
// See https://github.com/orgs/ethereumclassic/discussions/593.

// etcWaspTestChainConfig returns an ETC style configuration with the Wasp
// EIPs activated at the given block. It is built from eip7702TestChainConfig
// in blockchain_test.go, not from scheduleWasp in tests/init_etc.go, which
// this package cannot import, and sets the same Wasp values as scheduleWasp.
func etcWaspTestChainConfig(fork int64) *coregeth.CoreGethChainConfig {
	one, zero := uint64(1), uint64(0)
	config := eip7702TestChainConfig()
	config.EIP1559FBlock = big.NewInt(fork)
	config.EIP1559ElasticityMultiplier = &one
	config.EIP1559InitialBaseFee = &zero
	config.EIP1153FBlock = big.NewInt(fork)
	config.EIP5656FBlock = big.NewInt(fork)
	config.EIP6780FBlock = big.NewInt(fork)
	config.EIP7702FBlock = big.NewInt(fork)
	return config
}

// selfdestructCode returns code that self-destructs to the beneficiary.
func selfdestructCode(beneficiary common.Address) []byte {
	return append(append([]byte{byte(vm.PUSH20)}, beneficiary.Bytes()...), byte(vm.SELFDESTRUCT))
}

// fillBlock fills the block with value transfers: legacy transactions before
// the fork, type 2 transactions from it.
func fillBlock(b *BlockGen, key *ecdsa.PrivateKey, fork int64) {
	var (
		addr   = crypto.PubkeyToAddress(key.PublicKey)
		to     = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
		signer = b.Signer()
	)
	for b.Gas() >= vars.TxGas {
		var txdata types.TxData
		if b.Number().Int64() < fork {
			txdata = &types.LegacyTx{Nonce: b.TxNonce(addr), To: &to, Gas: vars.TxGas, GasPrice: big.NewInt(1)}
		} else {
			txdata = &types.DynamicFeeTx{Nonce: b.TxNonce(addr), To: &to, Gas: vars.TxGas, GasFeeCap: big.NewInt(1), GasTipCap: big.NewInt(1)}
		}
		b.AddTx(types.MustSignNewTx(key, signer, txdata))
	}
}

// TestETCWaspBaseFee checks that the base fee is zero from the fork block on,
// with full blocks, and that the gas limit does not double at the fork.
func TestETCWaspBaseFee(t *testing.T) {
	const fork = 2
	var (
		config   = etcWaspTestChainConfig(fork)
		engine   = ethash.NewFaker()
		key, _   = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		addr     = crypto.PubkeyToAddress(key.PublicKey)
		gasLimit = uint64(20 * vars.TxGas)
		gspec    = &genesisT.Genesis{
			Config:   config,
			GasLimit: gasLimit,
			Alloc:    genesisT.GenesisAlloc{addr: {Balance: big.NewInt(vars.Ether)}},
		}
	)
	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 5, func(i int, b *BlockGen) {
		fillBlock(b, key, fork)
	})
	for _, block := range blocks {
		n := block.NumberU64()
		if block.GasLimit() != gasLimit {
			t.Errorf("block %d: gas limit %d, want %d", n, block.GasLimit(), gasLimit)
		}
		if block.GasUsed() != block.GasLimit() {
			t.Errorf("block %d: not full, gas used %d of %d", n, block.GasUsed(), block.GasLimit())
		}
		if n < fork {
			if block.BaseFee() != nil {
				t.Errorf("block %d: base fee %v before the fork", n, block.BaseFee())
			}
		} else if block.BaseFee() == nil || block.BaseFee().Sign() != 0 {
			t.Errorf("block %d: base fee %v, want 0", n, block.BaseFee())
		}
	}
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d: failed to insert into chain: %v", n, err)
	}
}

// TestETCWaspFeeAccounting checks that with a base fee of 0 nothing is
// burned: the sender pays the effective tip for the gas used, and the
// coinbase receives all of it. A tip of 0 makes the transaction free.
func TestETCWaspFeeAccounting(t *testing.T) {
	var (
		sender   = common.HexToAddress("0x71562b71999873DB5b286dF957af199Ec94617F7")
		coinbase = common.HexToAddress("0x000000000000000000000000000000000000c0ff")
		to       = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
	)
	for _, tt := range []struct {
		feeCap, tip int64
	}{
		{feeCap: 3, tip: 2},
		{feeCap: 3, tip: 0},
	} {
		statedb, _ := state.New(types.EmptyRootHash, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
		statedb.SetBalance(sender, uint256.NewInt(vars.Ether))

		header := &types.Header{Number: big.NewInt(0), Difficulty: big.NewInt(1), GasLimit: 1000000, BaseFee: new(big.Int), Coinbase: coinbase}
		// The effective gas price is min(feeCap, baseFee + tip) = tip.
		msg := &Message{From: sender, To: &to, Value: new(big.Int), GasLimit: 100000, GasPrice: big.NewInt(tt.tip), GasFeeCap: big.NewInt(tt.feeCap), GasTipCap: big.NewInt(tt.tip)}
		evm := vm.NewEVM(NewEVMBlockContext(header, nil, &coinbase), NewEVMTxContext(msg), statedb, etcWaspTestChainConfig(0), vm.Config{})
		res, err := ApplyMessage(evm, msg, new(GasPool).AddGas(header.GasLimit))
		if err != nil {
			t.Fatalf("tip %d: %v", tt.tip, err)
		}
		fee := uint256.NewInt(res.UsedGas * uint64(tt.tip))
		if have := statedb.GetBalance(coinbase); have.Cmp(fee) != 0 {
			t.Errorf("tip %d: coinbase balance %v, want %v", tt.tip, have, fee)
		}
		if have, want := statedb.GetBalance(sender), new(uint256.Int).Sub(uint256.NewInt(vars.Ether), fee); have.Cmp(want) != 0 {
			t.Errorf("tip %d: sender balance %v, want %v", tt.tip, have, want)
		}
	}
}

// TestETCWaspDesignatorCallBeforeFork checks that CALL, DELEGATECALL and
// STATICCALL follow a delegation designator only when EIP-7702 is active. On
// ETC, contracts deployed before EIP-3541 can start with 0xef0100. Before
// EIP-7702 that code is an ordinary contract whose first byte is invalid, so
// the call fails instead of running the code of the address it names.
func TestETCWaspDesignatorCallBeforeFork(t *testing.T) {
	var (
		sender   = common.HexToAddress("0x71562b71999873DB5b286dF957af199Ec94617F7")
		target   = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
		contract = common.HexToAddress("0x000000000000000000000000000000000000ef01")
		caller   = common.HexToAddress("0x000000000000000000000000000000000000cccc")
		ops      = []vm.OpCode{vm.CALL, vm.DELEGATECALL, vm.STATICCALL}
		code     []byte
	)
	// For each call: success flag -> slot 2i, returned word -> slot 2i+1. Each
	// call returns into its own memory word, and forwards a fixed amount of
	// gas, so that a failing call does not consume the gas of the next ones.
	for i, op := range ops {
		ret := byte(32 * i)
		code = append(code, byte(vm.PUSH1), 32, byte(vm.PUSH1), ret, byte(vm.PUSH1), 0, byte(vm.PUSH1), 0)
		if op == vm.CALL {
			code = append(code, byte(vm.PUSH1), 0)
		}
		code = append(code, byte(vm.PUSH20))
		code = append(code, contract.Bytes()...)
		code = append(code, byte(vm.PUSH3), 0x01, 0x00, 0x00, byte(op))
		code = append(code, byte(vm.PUSH1), byte(2*i), byte(vm.SSTORE))
		code = append(code, byte(vm.PUSH1), ret, byte(vm.MLOAD), byte(vm.PUSH1), byte(2*i+1), byte(vm.SSTORE))
	}
	// The target returns the word 42.
	targetCode := []byte{byte(vm.PUSH1), 42, byte(vm.PUSH1), 0, byte(vm.MSTORE), byte(vm.PUSH1), 32, byte(vm.PUSH1), 0, byte(vm.RETURN)}

	for _, tt := range []struct {
		fork   int64
		result int64
	}{
		{fork: 1, result: 0},
		{fork: 0, result: 42},
	} {
		config := etcWaspTestChainConfig(0)
		config.EIP7702FBlock = big.NewInt(tt.fork)
		statedb, _ := state.New(types.EmptyRootHash, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
		statedb.SetBalance(sender, uint256.NewInt(vars.Ether))
		statedb.SetCode(contract, types.AddressToDelegation(target))
		statedb.SetCode(target, targetCode)
		statedb.SetCode(caller, code)

		header := &types.Header{Number: big.NewInt(0), Difficulty: big.NewInt(1), GasLimit: 1000000, BaseFee: new(big.Int)}
		msg := &Message{From: sender, To: &caller, Value: new(big.Int), GasLimit: 1000000, GasPrice: new(big.Int), GasFeeCap: new(big.Int), GasTipCap: new(big.Int)}
		evm := vm.NewEVM(NewEVMBlockContext(header, nil, &common.Address{}), NewEVMTxContext(msg), statedb, config, vm.Config{})
		res, err := ApplyMessage(evm, msg, new(GasPool).AddGas(header.GasLimit))
		if err != nil || res.Failed() {
			t.Fatalf("EIP-7702 at block %d: err %v, result %v", tt.fork, err, res)
		}
		success := tt.result != 0
		for i, op := range ops {
			if have := statedb.GetState(caller, common.BigToHash(big.NewInt(int64(2*i)))) != (common.Hash{}); have != success {
				t.Errorf("EIP-7702 at block %d: %v success %v, want %v", tt.fork, op, have, success)
			}
			if have, want := statedb.GetState(caller, common.BigToHash(big.NewInt(int64(2*i+1)))), common.BigToHash(big.NewInt(tt.result)); have != want {
				t.Errorf("EIP-7702 at block %d: %v returned %x, want %x", tt.fork, op, have, want)
			}
		}
	}
}

// TestETCWaspBaseFeeHeader checks that headers with a non-zero base fee after
// the fork, or with any base fee before it, are rejected.
func TestETCWaspBaseFeeHeader(t *testing.T) {
	const fork = 2
	var (
		config = etcWaspTestChainConfig(fork)
		engine = ethash.NewFaker()
		key, _ = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		gspec  = &genesisT.Genesis{
			Config:   config,
			GasLimit: 20 * vars.TxGas,
			Alloc:    genesisT.GenesisAlloc{crypto.PubkeyToAddress(key.PublicKey): {Balance: big.NewInt(vars.Ether)}},
		}
	)
	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 4, func(i int, b *BlockGen) {
		fillBlock(b, key, fork)
	})

	// The non-zero values are the ones the default EIP-1559 parameters give:
	// the initial base fee at the fork block, and 1 after a full block with
	// base fee 0.
	for _, tt := range []struct {
		name    string
		index   int
		baseFee *big.Int
	}{
		{"pre-fork block with base fee", fork - 2, new(big.Int)},
		{"fork block with the default initial base fee", fork - 1, big.NewInt(vars.InitialBaseFee)},
		{"post-fork block with non-zero base fee", fork, big.NewInt(1)},
	} {
		header := blocks[tt.index].Header()
		header.BaseFee = tt.baseFee
		bad := types.NewBlockWithHeader(header).WithBody(blocks[tt.index].Transactions(), blocks[tt.index].Uncles())

		chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
		if err != nil {
			t.Fatalf("failed to create tester chain: %v", err)
		}
		if _, err := chain.InsertChain(blocks[:tt.index]); err != nil {
			t.Fatalf("%s: failed to insert parent blocks: %v", tt.name, err)
		}
		if _, err := chain.InsertChain(types.Blocks{bad}); err == nil || !strings.Contains(err.Error(), "baseFee") {
			t.Errorf("%s: have %v, want invalid baseFee error", tt.name, err)
		}
		chain.Stop()
	}
}

// TestETCWaspNoBaseFeeOpcode checks that BASEFEE (0x48) is an invalid opcode
// when EIP-1559 is active without EIP-3198, while type 2 transactions work.
func TestETCWaspNoBaseFeeOpcode(t *testing.T) {
	var (
		key, _ = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		addr   = crypto.PubkeyToAddress(key.PublicKey)
		aa     = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
	)
	run := func(config *coregeth.CoreGethChainConfig) types.Receipts {
		gspec := &genesisT.Genesis{
			Config: config,
			Alloc: genesisT.GenesisAlloc{
				addr: {Balance: big.NewInt(vars.Ether)},
				// BASEFEE PUSH1 0 SSTORE
				aa: {Code: []byte{byte(vm.BASEFEE), byte(vm.PUSH1), 0, byte(vm.SSTORE)}},
			},
		}
		engine := ethash.NewFaker()
		_, blocks, receipts := GenerateChainWithGenesis(gspec, engine, 1, func(i int, b *BlockGen) {
			tx := types.MustSignNewTx(key, b.Signer(), &types.DynamicFeeTx{
				ChainID:   config.GetChainID(),
				Nonce:     0,
				To:        &aa,
				Gas:       100000,
				GasFeeCap: big.NewInt(1),
				GasTipCap: big.NewInt(1),
			})
			b.AddTx(tx)
		})
		chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
		if err != nil {
			t.Fatalf("failed to create tester chain: %v", err)
		}
		defer chain.Stop()
		if n, err := chain.InsertChain(blocks); err != nil {
			t.Fatalf("block %d: failed to insert into chain: %v", n, err)
		}
		return receipts[0]
	}

	receipt := run(etcWaspTestChainConfig(0))[0]
	if receipt.Type != types.DynamicFeeTxType {
		t.Fatalf("receipt type %d, want %d", receipt.Type, types.DynamicFeeTxType)
	}
	if receipt.Status != types.ReceiptStatusFailed || receipt.GasUsed != 100000 {
		t.Fatalf("BASEFEE executed: status %d, gas used %d", receipt.Status, receipt.GasUsed)
	}

	// The same call succeeds once EIP-3198 is enabled.
	config := etcWaspTestChainConfig(0)
	config.EIP3198FBlock = big.NewInt(0)
	if receipt := run(config)[0]; receipt.Status != types.ReceiptStatusSuccessful {
		t.Fatalf("BASEFEE failed with EIP-3198 enabled")
	}
}

// TestETCWaspTransientStorageAndMcopy checks that TLOAD, TSTORE (EIP-1153)
// and MCOPY (EIP-5656) are invalid before their activation blocks and valid
// from them, that each EIP has its own gate, and that transient storage is
// cleared between transactions of the same block and between blocks.
func TestETCWaspTransientStorageAndMcopy(t *testing.T) {
	const fork = 2
	var (
		key, _ = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		addr   = crypto.PubkeyToAddress(key.PublicKey)
		tstore = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
		mcopy  = common.HexToAddress("0x000000000000000000000000000000000000bbbb")
		slot0  = common.Hash{}
		slot1  = common.BigToHash(big.NewInt(1))
		slot2  = common.BigToHash(big.NewInt(2))
		one    = common.BigToHash(big.NewInt(1))
		word   = common.BigToHash(big.NewInt(0x42))
	)
	// slot 0 = TLOAD(0) + 1, then TSTORE(0, 1), then slot 2 = TLOAD(0)
	tstoreCode := []byte{
		byte(vm.PUSH1), 0, byte(vm.TLOAD), byte(vm.PUSH1), 1, byte(vm.ADD), byte(vm.PUSH1), 0, byte(vm.SSTORE),
		byte(vm.PUSH1), 1, byte(vm.PUSH1), 0, byte(vm.TSTORE),
		byte(vm.PUSH1), 0, byte(vm.TLOAD), byte(vm.PUSH1), 2, byte(vm.SSTORE),
	}
	// mem[0:32] = 0x42, MCOPY(32, 0, 32), slot 1 = mem[32:64]
	mcopyCode := []byte{
		byte(vm.PUSH1), 0x42, byte(vm.PUSH1), 0, byte(vm.MSTORE),
		byte(vm.PUSH1), 32, byte(vm.PUSH1), 0, byte(vm.PUSH1), 32, byte(vm.MCOPY),
		byte(vm.PUSH1), 32, byte(vm.MLOAD), byte(vm.PUSH1), 1, byte(vm.SSTORE),
	}
	for _, tt := range []struct {
		fork1153, fork5656 int64
	}{
		{fork, fork},
		{fork, fork + 1},
		{fork + 1, fork},
	} {
		config := etcWaspTestChainConfig(fork)
		if tt.fork1153 != fork {
			config.EIP1153FBlock = big.NewInt(tt.fork1153)
		}
		if tt.fork5656 != fork {
			config.EIP5656FBlock = big.NewInt(tt.fork5656)
		}
		gspec := &genesisT.Genesis{
			Config: config,
			Alloc: genesisT.GenesisAlloc{
				addr:   {Balance: big.NewInt(vars.Ether)},
				tstore: {Code: tstoreCode},
				mcopy:  {Code: mcopyCode},
			},
		}
		engine := ethash.NewFaker()
		// The same calls in every block: tstore twice, then mcopy.
		_, blocks, receipts := GenerateChainWithGenesis(gspec, engine, 3, func(i int, b *BlockGen) {
			for _, to := range []common.Address{tstore, tstore, mcopy} {
				b.AddTx(types.MustSignNewTx(key, b.Signer(), &types.LegacyTx{Nonce: b.TxNonce(addr), To: &to, Gas: 100000, GasPrice: big.NewInt(1)}))
			}
		})
		chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
		if err != nil {
			t.Fatalf("failed to create tester chain: %v", err)
		}
		if n, err := chain.InsertChain(blocks); err != nil {
			t.Fatalf("block %d: failed to insert into chain: %v", n, err)
		}
		for i, block := range blocks {
			n := block.Number().Int64()
			statedb, _ := chain.StateAt(block.Root())
			for j, enabled := range []bool{n >= tt.fork1153, n >= tt.fork1153, n >= tt.fork5656} {
				receipt := receipts[i][j]
				if enabled && receipt.Status != types.ReceiptStatusSuccessful {
					t.Errorf("1153 at %d, 5656 at %d: block %d tx %d failed", tt.fork1153, tt.fork5656, n, j)
				}
				if !enabled && (receipt.Status != types.ReceiptStatusFailed || receipt.GasUsed != 100000) {
					t.Errorf("1153 at %d, 5656 at %d: block %d tx %d: status %d, gas used %d, want an invalid opcode failure", tt.fork1153, tt.fork5656, n, j, receipt.Status, receipt.GasUsed)
				}
			}
			// Each call reads back the 1 it stored, so slot 2 is 1. The
			// second call in a block reads 0 first, so slot 0 is 1 and not 2.
			want := common.Hash{}
			if n >= tt.fork1153 {
				want = one
			}
			if have := statedb.GetState(tstore, slot0); have != want {
				t.Errorf("1153 at %d, 5656 at %d: block %d: tstore slot 0 is %x, want %x", tt.fork1153, tt.fork5656, n, have, want)
			}
			if have := statedb.GetState(tstore, slot2); have != want {
				t.Errorf("1153 at %d, 5656 at %d: block %d: tstore slot 2 is %x, want %x", tt.fork1153, tt.fork5656, n, have, want)
			}
			want = common.Hash{}
			if n >= tt.fork5656 {
				want = word
			}
			if have := statedb.GetState(mcopy, slot1); have != want {
				t.Errorf("1153 at %d, 5656 at %d: block %d: mcopy slot 1 is %x, want %x", tt.fork1153, tt.fork5656, n, have, want)
			}
		}
		chain.Stop()
	}
}

// TestETCWaspBlobTxRejected checks that a block containing a type 3
// transaction is rejected, because the Wasp signer only accepts types
// 0, 1, 2 and 4.
func TestETCWaspBlobTxRejected(t *testing.T) {
	var (
		config = etcWaspTestChainConfig(0)
		engine = ethash.NewFaker()
		key, _ = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		addr   = crypto.PubkeyToAddress(key.PublicKey)
		gspec  = &genesisT.Genesis{
			Config: config,
			Alloc:  genesisT.GenesisAlloc{addr: {Balance: big.NewInt(vars.Ether)}},
		}
	)
	// Sign with a signer that accepts every type, and leave the blob hashes
	// empty so that the block body checks pass and the transaction type is
	// what makes the block invalid.
	tx := types.MustSignNewTx(key, types.LatestSignerForChainID(config.GetChainID()), &types.BlobTx{
		ChainID:    uint256.MustFromBig(config.GetChainID()),
		Nonce:      0,
		To:         common.HexToAddress("0x000000000000000000000000000000000000aaaa"),
		Gas:        100000,
		GasFeeCap:  uint256.NewInt(1),
		GasTipCap:  uint256.NewInt(1),
		BlobFeeCap: uint256.NewInt(1),
	})
	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 1, func(i int, b *BlockGen) {
		b.AddUncheckedTx(tx)
	})
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if _, err := chain.InsertChain(blocks); !errors.Is(err, types.ErrTxTypeNotSupported) {
		t.Fatalf("have %v, want %v", err, types.ErrTxTypeNotSupported)
	}
}

// TestETCWaspSetCodeTxBeforeFork checks that a block with a type 4
// transaction is rejected before EIP-7702 activates, even with EIP-1559
// already active.
func TestETCWaspSetCodeTxBeforeFork(t *testing.T) {
	var (
		config = etcWaspTestChainConfig(0)
		engine = ethash.NewFaker()
		key, _ = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		addr   = crypto.PubkeyToAddress(key.PublicKey)
		gspec  = &genesisT.Genesis{
			Config: config,
			Alloc:  genesisT.GenesisAlloc{addr: {Balance: big.NewInt(vars.Ether)}},
		}
		chainID = *uint256.MustFromBig(config.GetChainID())
	)
	config.EIP7702FBlock = big.NewInt(2)
	auth, err := types.SignSetCode(key, types.SetCodeAuthorization{ChainID: chainID, Address: common.HexToAddress("0x000000000000000000000000000000000000aaaa"), Nonce: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Sign with a signer that accepts every type, so that the block is built
	// and the transaction type is what makes it invalid.
	tx := types.MustSignNewTx(key, types.LatestSignerForChainID(config.GetChainID()), &types.SetCodeTx{
		ChainID:   &chainID,
		Nonce:     0,
		To:        common.HexToAddress("0x000000000000000000000000000000000000aaaa"),
		Gas:       100000,
		GasFeeCap: uint256.NewInt(1),
		GasTipCap: uint256.NewInt(1),
		AuthList:  []types.SetCodeAuthorization{auth},
	})
	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 1, func(i int, b *BlockGen) {
		b.AddUncheckedTx(tx)
	})
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if _, err := chain.InsertChain(blocks); !errors.Is(err, types.ErrTxTypeNotSupported) {
		t.Fatalf("have %v, want %v", err, types.ErrTxTypeNotSupported)
	}
}

// TestETCWaspSelfDestruct checks EIP-6780 activated by block number. Before
// the fork SELFDESTRUCT deletes a pre-existing contract. From the fork on it
// only moves the balance, unless the contract was created in the same
// transaction.
func TestETCWaspSelfDestruct(t *testing.T) {
	const fork = 2
	var (
		config      = etcWaspTestChainConfig(fork)
		engine      = ethash.NewFaker()
		key, _      = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		addr        = crypto.PubkeyToAddress(key.PublicKey)
		beneficiary = common.HexToAddress("0x000000000000000000000000000000000000bbbb")
		preFork     = common.HexToAddress("0x000000000000000000000000000000000000d001")
		postFork    = common.HexToAddress("0x000000000000000000000000000000000000d002")
		code        = selfdestructCode(beneficiary)
		slot        = common.HexToHash("0x01")
		gspec       = &genesisT.Genesis{
			Config: config,
			Alloc: genesisT.GenesisAlloc{
				addr:        {Balance: big.NewInt(vars.Ether)},
				beneficiary: {Balance: big.NewInt(1)},
				preFork:     {Balance: big.NewInt(1000), Code: code, Storage: map[common.Hash]common.Hash{slot: slot}},
				postFork:    {Balance: big.NewInt(1000), Code: code, Storage: map[common.Hash]common.Hash{slot: slot}},
			},
		}
		created = make(map[uint64]common.Address)
	)
	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 2, func(i int, b *BlockGen) {
		target := preFork
		if b.Number().Int64() >= fork {
			target = postFork
		}
		signer := b.Signer()
		b.AddTx(types.MustSignNewTx(key, signer, &types.LegacyTx{Nonce: b.TxNonce(addr), To: &target, Gas: 100000, GasPrice: big.NewInt(1)}))

		// Create a contract whose init code self-destructs, with a value.
		nonce := b.TxNonce(addr)
		created[b.Number().Uint64()] = crypto.CreateAddress(addr, nonce)
		b.AddTx(types.MustSignNewTx(key, signer, &types.LegacyTx{Nonce: nonce, Value: big.NewInt(500), Gas: 100000, GasPrice: big.NewInt(1), Data: code}))
	})
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d: failed to insert into chain: %v", n, err)
	}

	// Before the fork: the pre-existing contract is deleted.
	statedb, _ := chain.StateAt(blocks[0].Root())
	if statedb.Exist(preFork) {
		t.Errorf("pre-fork: self-destructed contract still exists")
	}
	if statedb.Exist(created[1]) {
		t.Errorf("pre-fork: contract created and self-destructed in one tx still exists")
	}
	if !statedb.Exist(postFork) {
		t.Fatalf("pre-fork: untouched contract missing")
	}

	// From the fork: the pre-existing contract keeps its code and storage and
	// only loses its balance. A contract created in the same tx is deleted.
	statedb, _ = chain.StateAt(blocks[1].Root())
	if !bytes.Equal(statedb.GetCode(postFork), code) {
		t.Errorf("post-fork: code removed")
	}
	if have := statedb.GetState(postFork, slot); have != slot {
		t.Errorf("post-fork: storage removed, slot is %x", have)
	}
	if have := statedb.GetBalance(postFork); !have.IsZero() {
		t.Errorf("post-fork: balance %v, want 0", have)
	}
	if statedb.Exist(created[2]) {
		t.Errorf("post-fork: contract created and self-destructed in one tx still exists")
	}
	if have, want := statedb.GetBalance(beneficiary), uint256.NewInt(1+1000+500+1000+500); have.Cmp(want) != 0 {
		t.Errorf("beneficiary balance %v, want %v", have, want)
	}
}

// TestETCWaspSetCodeSelfDestruct checks EIP-7702 together with EIP-6780. An
// authority delegated to code that self-destructs keeps its nonce and its
// delegation, and only loses its balance. This holds both for an authority
// that did not exist before the transaction and for a pre-existing one.
func TestETCWaspSetCodeSelfDestruct(t *testing.T) {
	var (
		config         = etcWaspTestChainConfig(0)
		engine         = ethash.NewFaker()
		senderKey, _   = crypto.HexToECDSA("b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		newAuthKey, _  = crypto.HexToECDSA("8a1f9a8f95be41cd7ccb6168179afb4504aefe388d1e14474d32c45c72ce7b7a")
		oldAuthKey, _  = crypto.HexToECDSA("49a7b37aa6f6645917e7b807e9d1c00d4fa71f18343b0d4122a4d2df64dd6fee")
		sender         = crypto.PubkeyToAddress(senderKey.PublicKey)
		newAuth        = crypto.PubkeyToAddress(newAuthKey.PublicKey)
		oldAuth        = crypto.PubkeyToAddress(oldAuthKey.PublicKey)
		beneficiary    = common.HexToAddress("0x000000000000000000000000000000000000bbbb")
		destructor     = common.HexToAddress("0x000000000000000000000000000000000000dddd")
		oldAuthBalance = int64(5000)
		value          = int64(1000)
		gspec          = &genesisT.Genesis{
			Config: config,
			Alloc: genesisT.GenesisAlloc{
				sender:      {Balance: big.NewInt(vars.Ether)},
				oldAuth:     {Balance: big.NewInt(oldAuthBalance), Nonce: 3},
				beneficiary: {Balance: big.NewInt(1)},
				destructor:  {Code: selfdestructCode(beneficiary)},
			},
		}
		auths = map[common.Address]types.SetCodeAuthorization{}
	)
	for _, a := range []struct {
		key   *ecdsa.PrivateKey
		nonce uint64
	}{
		{newAuthKey, 0},
		{oldAuthKey, 3},
	} {
		auth, err := types.SignSetCode(a.key, types.SetCodeAuthorization{
			ChainID: *uint256.MustFromBig(config.GetChainID()),
			Address: destructor,
			Nonce:   a.nonce,
		})
		if err != nil {
			t.Fatal(err)
		}
		auths[crypto.PubkeyToAddress(a.key.PublicKey)] = auth
	}
	if _, ok := gspec.Alloc[newAuth]; ok {
		t.Fatal("new authority must not exist at genesis")
	}

	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 1, func(i int, b *BlockGen) {
		for _, authority := range []common.Address{newAuth, oldAuth} {
			to := authority
			b.AddTx(types.MustSignNewTx(senderKey, b.Signer(), &types.SetCodeTx{
				ChainID:   uint256.MustFromBig(config.GetChainID()),
				Nonce:     b.TxNonce(sender),
				To:        to,
				Value:     uint256.NewInt(uint64(value)),
				Gas:       200000,
				GasFeeCap: uint256.NewInt(1),
				GasTipCap: uint256.NewInt(1),
				AuthList:  []types.SetCodeAuthorization{auths[authority]},
			}))
		}
	})
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d: failed to insert into chain: %v", n, err)
	}
	statedb, _ := chain.State()
	for _, authority := range []common.Address{newAuth, oldAuth} {
		if !statedb.Exist(authority) {
			t.Fatalf("authority %x was deleted", authority)
		}
		if have, want := statedb.GetNonce(authority), auths[authority].Nonce+1; have != want {
			t.Errorf("authority %x: nonce %d, want %d", authority, have, want)
		}
		if have, want := statedb.GetCode(authority), types.AddressToDelegation(destructor); !bytes.Equal(have, want) {
			t.Errorf("authority %x: code %x, want %x", authority, have, want)
		}
		if have := statedb.GetBalance(authority); !have.IsZero() {
			t.Errorf("authority %x: balance %v, want 0", authority, have)
		}
	}
	if have, want := statedb.GetBalance(beneficiary), uint256.NewInt(uint64(1+2*value+oldAuthBalance)); have.Cmp(want) != 0 {
		t.Errorf("beneficiary balance %v, want %v", have, want)
	}
}

// TestETCWaspSetCodeTransientStorage checks EIP-1153 together with EIP-7702.
// Two authorities delegate to the same code, which runs TSTORE when called
// with data and returns TLOAD otherwise. The transient storage it uses is the
// authority's: each authority reads back its own value, and a direct call to
// the delegate target reads 0. TSTORE fails under STATICCALL and succeeds in a
// call that only has the 2300 gas stipend, since EIP-1153 has no stipend
// check. A TSTORE in a delegated call that reverts is undone. A later
// transaction in the same block, and one in the next block, read 0.
func TestETCWaspSetCodeTransientStorage(t *testing.T) {
	var (
		config      = etcWaspTestChainConfig(0)
		engine      = ethash.NewFaker()
		senderKey   = mustKey(t, "b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		auth1Key    = mustKey(t, "8a1f9a8f95be41cd7ccb6168179afb4504aefe388d1e14474d32c45c72ce7b7a")
		auth2Key    = mustKey(t, "49a7b37aa6f6645917e7b807e9d1c00d4fa71f18343b0d4122a4d2df64dd6fee")
		sender      = crypto.PubkeyToAddress(senderKey.PublicKey)
		auth1       = crypto.PubkeyToAddress(auth1Key.PublicKey)
		auth2       = crypto.PubkeyToAddress(auth2Key.PublicKey)
		delegate    = common.HexToAddress("0x000000000000000000000000000000000000dddd")
		driver      = common.HexToAddress("0x000000000000000000000000000000000000cccc")
		reader      = common.HexToAddress("0x000000000000000000000000000000000000c001")
		blockReader = common.HexToAddress("0x000000000000000000000000000000000000c002")
		chainID     = *uint256.MustFromBig(config.GetChainID())
	)
	// With calldata: TSTORE(0, calldata[0:32]), then REVERT if
	// calldata[32:64] is not 0. Without: return TLOAD(0).
	delegateCode := []byte{
		byte(vm.CALLDATASIZE), byte(vm.PUSH1), 15, byte(vm.JUMPI),
		byte(vm.PUSH1), 0, byte(vm.TLOAD), byte(vm.PUSH1), 0, byte(vm.MSTORE),
		byte(vm.PUSH1), 32, byte(vm.PUSH1), 0, byte(vm.RETURN),
		byte(vm.JUMPDEST), byte(vm.PUSH1), 0, byte(vm.CALLDATALOAD), byte(vm.PUSH1), 0, byte(vm.TSTORE),
		byte(vm.PUSH1), 32, byte(vm.CALLDATALOAD), byte(vm.ISZERO), byte(vm.PUSH1), 34, byte(vm.JUMPI),
		byte(vm.PUSH1), 0, byte(vm.PUSH1), 0, byte(vm.REVERT),
		byte(vm.JUMPDEST),
	}
	type call struct {
		op     vm.OpCode
		to     common.Address
		store  byte   // value to TSTORE, 0 to TLOAD
		value  bool   // CALL with value 1 and no gas besides the stipend
		revert bool   // make the delegate revert after its TSTORE
		ok     bool   // expected success flag
		result uint64 // expected returned word
	}
	// callerCode makes each call in turn and stores, for call i, the success
	// flag in slot 2i and the returned word in slot 2i+1.
	callerCode := func(calls []call) []byte {
		var code []byte
		for i, c := range calls {
			ret := uint16(32 * (i + 1))
			argsSize := byte(0)
			if c.store != 0 {
				code = append(code, byte(vm.PUSH1), c.store, byte(vm.PUSH1), 0, byte(vm.MSTORE))
				argsSize = 32
			}
			if c.revert {
				code = append(code, byte(vm.PUSH1), 1, byte(vm.PUSH1), 32, byte(vm.MSTORE))
				argsSize = 64
			}
			code = append(code, byte(vm.PUSH1), 32, byte(vm.PUSH2), byte(ret>>8), byte(ret), byte(vm.PUSH1), argsSize, byte(vm.PUSH1), 0)
			if c.op == vm.CALL {
				if c.value {
					code = append(code, byte(vm.PUSH1), 1)
				} else {
					code = append(code, byte(vm.PUSH1), 0)
				}
			}
			code = append(code, byte(vm.PUSH20))
			code = append(code, c.to.Bytes()...)
			if c.value {
				code = append(code, byte(vm.PUSH1), 0)
			} else {
				code = append(code, byte(vm.PUSH3), 0x01, 0x00, 0x00)
			}
			code = append(code, byte(c.op), byte(vm.PUSH1), byte(2*i), byte(vm.SSTORE))
			code = append(code, byte(vm.PUSH2), byte(ret>>8), byte(ret), byte(vm.MLOAD), byte(vm.PUSH1), byte(2*i+1), byte(vm.SSTORE))
		}
		return code
	}
	driverCalls := []call{
		{op: vm.CALL, to: auth1, store: 0x11, ok: true},
		{op: vm.CALL, to: auth2, store: 0x22, ok: true},
		{op: vm.CALL, to: auth1, ok: true, result: 0x11},
		{op: vm.CALL, to: auth2, ok: true, result: 0x22},
		{op: vm.CALL, to: delegate, ok: true, result: 0},
		{op: vm.STATICCALL, to: auth1, store: 0x33, ok: false},
		{op: vm.CALL, to: auth1, ok: true, result: 0x11},
		{op: vm.CALL, to: auth1, store: 0x55, value: true, ok: true},
		{op: vm.CALL, to: auth1, ok: true, result: 0x55},
		{op: vm.CALL, to: auth1, store: 0x66, revert: true, ok: false},
		{op: vm.CALL, to: auth1, ok: true, result: 0x55},
	}
	readerCalls := []call{
		{op: vm.CALL, to: auth1, ok: true, result: 0},
		{op: vm.CALL, to: auth2, ok: true, result: 0},
	}
	gspec := &genesisT.Genesis{
		Config: config,
		Alloc: genesisT.GenesisAlloc{
			sender:      {Balance: big.NewInt(vars.Ether)},
			delegate:    {Code: delegateCode},
			driver:      {Code: callerCode(driverCalls), Balance: big.NewInt(1)},
			reader:      {Code: callerCode(readerCalls)},
			blockReader: {Code: callerCode(readerCalls)},
		},
	}
	var authList []types.SetCodeAuthorization
	for _, key := range []*ecdsa.PrivateKey{auth1Key, auth2Key} {
		auth, err := types.SignSetCode(key, types.SetCodeAuthorization{ChainID: chainID, Address: delegate})
		if err != nil {
			t.Fatal(err)
		}
		authList = append(authList, auth)
	}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, engine, 2, func(i int, b *BlockGen) {
		if i == 0 {
			b.AddTx(types.MustSignNewTx(senderKey, b.Signer(), &types.SetCodeTx{
				ChainID:   &chainID,
				Nonce:     b.TxNonce(sender),
				To:        driver,
				Gas:       1000000,
				GasFeeCap: uint256.NewInt(1),
				GasTipCap: uint256.NewInt(1),
				AuthList:  authList,
			}))
			b.AddTx(types.MustSignNewTx(senderKey, b.Signer(), &types.LegacyTx{Nonce: b.TxNonce(sender), To: &reader, Gas: 500000, GasPrice: big.NewInt(1)}))
		} else {
			b.AddTx(types.MustSignNewTx(senderKey, b.Signer(), &types.LegacyTx{Nonce: b.TxNonce(sender), To: &blockReader, Gas: 500000, GasPrice: big.NewInt(1)}))
		}
	})
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d: failed to insert into chain: %v", n, err)
	}
	for i, txs := range receipts {
		for j, receipt := range txs {
			if receipt.Status != types.ReceiptStatusSuccessful {
				t.Fatalf("block %d tx %d failed", i+1, j)
			}
		}
	}
	statedb, _ := chain.State()
	for _, authority := range []common.Address{auth1, auth2} {
		if have, want := statedb.GetCode(authority), types.AddressToDelegation(delegate); !bytes.Equal(have, want) {
			t.Fatalf("authority %x: code %x, want %x", authority, have, want)
		}
	}
	for _, c := range []struct {
		name  string
		addr  common.Address
		calls []call
	}{
		{"driver", driver, driverCalls},
		{"reader", reader, readerCalls},
		{"next block reader", blockReader, readerCalls},
	} {
		for i, call := range c.calls {
			if have := statedb.GetState(c.addr, common.BigToHash(big.NewInt(int64(2*i)))) != (common.Hash{}); have != call.ok {
				t.Errorf("%s call %d: %v to %x success %v, want %v", c.name, i, call.op, call.to, have, call.ok)
			}
			if have, want := statedb.GetState(c.addr, common.BigToHash(big.NewInt(int64(2*i+1)))), common.BigToHash(new(big.Int).SetUint64(call.result)); have != want {
				t.Errorf("%s call %d: %v to %x returned %x, want %x", c.name, i, call.op, call.to, have, want)
			}
		}
	}
}

// TestETCWaspDelegationWarming checks that the target of a delegation
// designator in the recipient's code is warmed only when EIP-7702 is active.
// On ETC, contracts deployed before EIP-3541 can start with 0xef0100, and
// before EIP-7702 that code is an ordinary contract. Executing it fails at
// the first byte and uses all the gas whether the target is warm or not, so
// the test reads the access list after the transaction instead of the gas.
func TestETCWaspDelegationWarming(t *testing.T) {
	var (
		sender   = common.HexToAddress("0x71562b71999873DB5b286dF957af199Ec94617F7")
		target   = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
		contract = common.HexToAddress("0x000000000000000000000000000000000000ef01")
	)
	for _, tt := range []struct {
		fork int64
		warm bool
	}{
		{fork: 1, warm: false},
		{fork: 0, warm: true},
	} {
		config := etcWaspTestChainConfig(0)
		config.EIP7702FBlock = big.NewInt(tt.fork)
		statedb, _ := state.New(types.EmptyRootHash, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
		statedb.SetBalance(sender, uint256.NewInt(vars.Ether))
		statedb.SetCode(contract, types.AddressToDelegation(target))

		header := &types.Header{Number: big.NewInt(0), Difficulty: big.NewInt(1), GasLimit: 1000000, BaseFee: new(big.Int)}
		msg := &Message{From: sender, To: &contract, Value: new(big.Int), GasLimit: 100000, GasPrice: new(big.Int), GasFeeCap: new(big.Int), GasTipCap: new(big.Int)}
		evm := vm.NewEVM(NewEVMBlockContext(header, nil, &common.Address{}), NewEVMTxContext(msg), statedb, config, vm.Config{})
		if _, err := ApplyMessage(evm, msg, new(GasPool).AddGas(header.GasLimit)); err != nil {
			t.Fatalf("EIP-7702 at block %d: %v", tt.fork, err)
		}
		if have := statedb.AddressInAccessList(target); have != tt.warm {
			t.Errorf("EIP-7702 at block %d: target warm %v, want %v", tt.fork, have, tt.warm)
		}
	}
}

// TestETCWaspInvalidAuthorizations checks that invalid authorizations are
// skipped without failing the transaction: one with the wrong chain ID, one
// with a nonce ahead of the authority's, and one with s > secp256k1n/2. The
// valid authorization in the same list is applied.
func TestETCWaspInvalidAuthorizations(t *testing.T) {
	var (
		config      = etcWaspTestChainConfig(0)
		engine      = ethash.NewFaker()
		senderKey   = mustKey(t, "b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		wrongIDKey  = mustKey(t, "8a1f9a8f95be41cd7ccb6168179afb4504aefe388d1e14474d32c45c72ce7b7a")
		aheadKey    = mustKey(t, "49a7b37aa6f6645917e7b807e9d1c00d4fa71f18343b0d4122a4d2df64dd6fee")
		highSKey    = mustKey(t, "0202020202020202020202020202020202020202020202020202020202020202")
		validKey    = mustKey(t, "0303030303030303030303030303030303030303030303030303030303030303")
		sender      = crypto.PubkeyToAddress(senderKey.PublicKey)
		target      = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
		chainID     = *uint256.MustFromBig(config.GetChainID())
		authorities = map[string]common.Address{}
		alloc       = genesisT.GenesisAlloc{sender: {Balance: big.NewInt(vars.Ether)}}
	)
	for name, key := range map[string]*ecdsa.PrivateKey{"wrong chain id": wrongIDKey, "nonce ahead": aheadKey, "high s": highSKey, "valid": validKey} {
		authorities[name] = crypto.PubkeyToAddress(key.PublicKey)
		alloc[authorities[name]] = genesisT.GenesisAccount{Balance: big.NewInt(1)}
	}
	sign := func(key *ecdsa.PrivateKey, auth types.SetCodeAuthorization) types.SetCodeAuthorization {
		signed, err := types.SignSetCode(key, auth)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	// The same signature with s replaced by secp256k1n - s recovers the same
	// address, but is not allowed.
	highS := sign(highSKey, types.SetCodeAuthorization{ChainID: chainID, Address: target})
	highS.S.Sub(uint256.MustFromBig(crypto.S256().Params().N), &highS.S)
	highS.V ^= 1
	authList := []types.SetCodeAuthorization{
		sign(wrongIDKey, types.SetCodeAuthorization{ChainID: *uint256.NewInt(1), Address: target}),
		sign(aheadKey, types.SetCodeAuthorization{ChainID: chainID, Address: target, Nonce: 1}),
		highS,
		sign(validKey, types.SetCodeAuthorization{ChainID: chainID, Address: target}),
	}
	gspec := &genesisT.Genesis{Config: config, Alloc: alloc}
	_, blocks, receipts := GenerateChainWithGenesis(gspec, engine, 1, func(i int, b *BlockGen) {
		b.AddTx(types.MustSignNewTx(senderKey, b.Signer(), &types.SetCodeTx{
			ChainID:   &chainID,
			Nonce:     0,
			To:        target,
			Gas:       200000,
			GasFeeCap: uint256.NewInt(1),
			GasTipCap: uint256.NewInt(1),
			AuthList:  authList,
		}))
	})
	if receipts[0][0].Status != types.ReceiptStatusSuccessful {
		t.Fatalf("transaction failed")
	}
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d: failed to insert into chain: %v", n, err)
	}
	statedb, _ := chain.State()
	for name, authority := range authorities {
		nonce, code := statedb.GetNonce(authority), statedb.GetCode(authority)
		if name == "valid" {
			if nonce != 1 || !bytes.Equal(code, types.AddressToDelegation(target)) {
				t.Errorf("%s: nonce %d, code %x, want nonce 1 and a delegation to %x", name, nonce, code, target)
			}
		} else if nonce != 0 || len(code) != 0 {
			t.Errorf("%s: nonce %d, code %x, want an untouched account", name, nonce, code)
		}
	}
}

// TestETCWaspExtCodeOfDelegatedAccount checks that EXTCODESIZE and
// EXTCODEHASH on a delegated account return the size and hash of the
// delegation designator, not of the code it points to (#31089).
func TestETCWaspExtCodeOfDelegatedAccount(t *testing.T) {
	var (
		config    = etcWaspTestChainConfig(0)
		engine    = ethash.NewFaker()
		key       = mustKey(t, "b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291")
		sender    = crypto.PubkeyToAddress(key.PublicKey)
		delegated = common.HexToAddress("0x000000000000000000000000000000000000dddd")
		target    = common.HexToAddress("0x000000000000000000000000000000000000aaaa")
		checker   = common.HexToAddress("0x000000000000000000000000000000000000cccc")
		code      []byte
	)
	// EXTCODESIZE(delegated) -> slot 0, EXTCODEHASH(delegated) -> slot 1
	for i, op := range []vm.OpCode{vm.EXTCODESIZE, vm.EXTCODEHASH} {
		code = append(code, byte(vm.PUSH20))
		code = append(code, delegated.Bytes()...)
		code = append(code, byte(op), byte(vm.PUSH1), byte(i), byte(vm.SSTORE))
	}
	gspec := &genesisT.Genesis{
		Config: config,
		Alloc: genesisT.GenesisAlloc{
			sender:    {Balance: big.NewInt(vars.Ether)},
			delegated: {Code: types.AddressToDelegation(target)},
			target:    {Code: bytes.Repeat([]byte{byte(vm.JUMPDEST)}, 100)},
			checker:   {Code: code},
		},
	}
	_, blocks, _ := GenerateChainWithGenesis(gspec, engine, 1, func(i int, b *BlockGen) {
		b.AddTx(types.MustSignNewTx(key, b.Signer(), &types.LegacyTx{Nonce: 0, To: &checker, Gas: 100000, GasPrice: big.NewInt(1)}))
	})
	chain, err := NewBlockChain(rawdb.NewMemoryDatabase(), nil, gspec, nil, engine, vm.Config{}, nil, nil)
	if err != nil {
		t.Fatalf("failed to create tester chain: %v", err)
	}
	defer chain.Stop()
	if n, err := chain.InsertChain(blocks); err != nil {
		t.Fatalf("block %d: failed to insert into chain: %v", n, err)
	}
	statedb, _ := chain.State()
	designator := types.AddressToDelegation(target)
	if have, want := statedb.GetState(checker, common.Hash{}), common.BigToHash(big.NewInt(int64(len(designator)))); have != want {
		t.Errorf("EXTCODESIZE: have %x, want %x", have, want)
	}
	if have, want := statedb.GetState(checker, common.BigToHash(big.NewInt(1))), crypto.Keccak256Hash(designator); have != want {
		t.Errorf("EXTCODEHASH: have %x, want %x", have, want)
	}
}

func mustKey(t *testing.T, hex string) *ecdsa.PrivateKey {
	key, err := crypto.HexToECDSA(hex)
	if err != nil {
		t.Fatal(err)
	}
	return key
}
