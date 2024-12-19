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

package tests

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/txpool"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/vars"
	"github.com/holiman/uint256"
)

// specTransactionTest checks the decoding, sender, hash and intrinsic gas of a
// transaction, in the transaction_test format of the execution spec fixtures.
type specTransactionTest struct {
	Txbytes hexutil.Bytes            `json:"txbytes"`
	Result  map[string]*specTxResult `json:"result"`
}

type specTxResult struct {
	Sender       *common.UnprefixedAddress `json:"sender"`
	Hash         *common.UnprefixedHash    `json:"hash"`
	Exception    *string                   `json:"exception"`
	IntrinsicGas math.HexOrDecimal64       `json:"intrinsicGas"`
}

// validateTx decodes and validates a transaction with the rules of the network
// forkName at block 0. It returns the sender, the hash and the intrinsic gas.
func validateTx(txbytes []byte, forkName string) (sender common.Address, hash common.Hash, gas uint64, err error) {
	config, _, err := GetChainConfig(forkName)
	if err != nil {
		return sender, hash, 0, err
	}
	tx := new(types.Transaction)
	if err = tx.UnmarshalBinary(txbytes); err != nil {
		return sender, hash, 0, err
	}
	signer := types.MakeSigner(config, new(big.Int), 0)
	if sender, err = types.Sender(signer, tx); err != nil {
		return sender, hash, 0, err
	}
	zero := uint64(0)
	var (
		eip2f    = config.IsEnabled(config.GetEIP2Transition, new(big.Int))
		eip2028f = config.IsEnabled(config.GetEIP2028Transition, new(big.Int))
		eip3860f = config.IsEnabledByTime(config.GetEIP3860TransitionTime, &zero) ||
			config.IsEnabled(config.GetEIP3860Transition, new(big.Int))
	)
	// The stateless checks a node applies to a transaction it receives: the
	// size and fee field limits, the signature and the intrinsic gas. The
	// field checks of the evm t9n tool map onto production code: decoding
	// rejects a nonce above 2^64-1, the pool rejects a fee cap or tip above
	// 256 bits and a fee cap below the tip, and the state transition (below)
	// rejects a value or a gas cost above 256 bits.
	head := &types.Header{Number: new(big.Int), Difficulty: new(big.Int), GasLimit: math.MaxUint64}
	if config.IsEnabled(config.GetEIP1559Transition, head.Number) {
		head.BaseFee = new(big.Int)
	}
	opts := &txpool.ValidationOptions{
		Config:  config,
		Accept:  1<<types.LegacyTxType | 1<<types.AccessListTxType | 1<<types.DynamicFeeTxType | 1<<types.SetCodeTxType,
		MaxSize: math.MaxUint64,
		MinTip:  new(big.Int),
	}
	if err = txpool.ValidateTransaction(tx, head, signer, opts); err != nil {
		return sender, hash, 0, err
	}
	// The pool assumes Homestead rules for the intrinsic gas, so the gas of the
	// fork under test is computed here, as the state transition does.
	gas, err = core.IntrinsicGas(tx.Data(), tx.AccessList(), tx.SetCodeAuthorizations(), tx.To() == nil, eip2f, eip2028f, eip3860f)
	if err != nil {
		return sender, hash, gas, err
	}
	if tx.Gas() < gas {
		return sender, hash, gas, fmt.Errorf("%w: have %d, want %d", core.ErrIntrinsicGas, tx.Gas(), gas)
	}
	if eip3860f && tx.To() == nil && uint64(len(tx.Data())) > vars.MaxInitCodeSize {
		return sender, hash, gas, core.ErrMaxInitCodeSizeExceeded
	}
	if err = applyTx(config, head, signer, tx); err != nil {
		return sender, hash, gas, err
	}
	return sender, tx.Hash(), gas, nil
}

// applyTx runs the transaction through the state transition of a node, from
// a sender that has the nonce of the transaction and the largest possible
// balance, so that only the failures that do not depend on the state remain:
// a value or a cost of gas that does not fit 256 bits, and the intrinsic gas.
func applyTx(config ctypes.ChainConfigurator, head *types.Header, signer types.Signer, tx *types.Transaction) error {
	msg, err := core.TransactionToMessage(tx, signer, head.BaseFee)
	if err != nil {
		return err
	}
	db := state.NewDatabase(rawdb.NewMemoryDatabase())
	statedb, err := state.New(types.EmptyRootHash, db, nil)
	if err != nil {
		return err
	}
	statedb.SetNonce(msg.From, tx.Nonce())
	statedb.SetBalance(msg.From, new(uint256.Int).SetAllOne())

	coinbase := common.Address{}
	evm := vm.NewEVM(core.NewEVMBlockContext(head, nil, &coinbase), core.NewEVMTxContext(msg), statedb, config, vm.Config{})
	_, err = core.ApplyMessage(evm, msg, new(core.GasPool).AddGas(head.GasLimit))
	return err
}

// Run checks the transaction against the expected result of every network
// of the test. The configuration of network N is Forks[prefix+N].
func (tt *specTransactionTest) Run(prefix string) error {
	if len(tt.Result) == 0 {
		return errors.New("no result in the test")
	}
	for network, expected := range tt.Result {
		sender, hash, gas, err := validateTx(tt.Txbytes, prefix+network)
		if errors.As(err, new(UnsupportedForkError)) {
			return err
		}
		if expected.Exception != nil {
			if err == nil {
				return fmt.Errorf("%s: expected %s, got a valid transaction", network, *expected.Exception)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: unexpected error: %v", network, err)
		}
		if expected.Sender == nil || expected.Hash == nil {
			return fmt.Errorf("%s: the result has neither an exception nor a sender and hash", network)
		}
		if want := common.Address(*expected.Sender); sender != want {
			return fmt.Errorf("%s: sender mismatch: have %x, want %x", network, sender, want)
		}
		if want := common.Hash(*expected.Hash); hash != want {
			return fmt.Errorf("%s: hash mismatch: have %x, want %x", network, hash, want)
		}
		if want := uint64(expected.IntrinsicGas); gas != want {
			return fmt.Errorf("%s: intrinsic gas mismatch: have %d, want %d", network, gas, want)
		}
	}
	return nil
}
