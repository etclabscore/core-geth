// Copyright 2015 The go-ethereum Authors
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

package tests

import (
	"testing"

	"github.com/ethereum/go-ethereum/params"
)

func TestTransaction(t *testing.T) {
	t.Parallel()

	txt := new(testMatcher)
	// We don't allow more than uint64 in gas amount
	// This is a pseudo-consensus vulnerability, but not in practice
	// because of the gas limit
	txt.skipLoad("^ttGasLimit/TransactionWithGasLimitxPriceOverflow.json")
	// We _do_ allow more than uint64 in gas price, as opposed to the tests
	// This is also not a concern, as long as tx.Cost() uses big.Int for
	// calculating the final cost
	txt.skipLoad("^ttGasPrice/TransactionWithGasPriceOverflow.json")

	// The maximum value of nonce is 2^64 - 1
	txt.skipLoad("^ttNonce/TransactionWithHighNonce64Minus1.json")

	// The value is larger than uint64, which according to the test is invalid.
	// Geth accepts it, which is not a consensus issue since we use big.Int's
	// internally to calculate the cost
	txt.skipLoad("^ttValue/TransactionWithHighValueOverflow.json")
	txt.walk(t, transactionTestDir, func(t *testing.T, name string, test *TransactionTest) {
		cfg := params.MainnetChainConfig
		if err := txt.checkFailure(t, test.Run(cfg)); err != nil {
			t.Error(err)
		}
	})
}

// TestExecutionSpecTransaction runs the transaction tests of the execution spec
// fixtures and, in the subtest ECES, those of the Ethereum Classic execution
// specs. Their format (a result per network, with an exception or the sender,
// hash and intrinsic gas) is read by specTransactionTest.
func TestExecutionSpecTransaction(t *testing.T) {
	tt := new(testMatcher)
	tt.skipFork(unsupportedForks)

	tt.walk(t, executionSpecTxTestDir, func(t *testing.T, name string, test *specTransactionTest) {
		for network := range test.Result {
			if tt.forkSkipped(network) {
				t.Skipf("fork %s is not implemented", network)
			}
		}
		if err := tt.checkFailure(t, test.Run("")); err != nil {
			t.Error(err)
		}
	})
	t.Run("ECES", func(t *testing.T) {
		tt.walk(t, ecesTxTestDir, func(t *testing.T, name string, test *specTransactionTest) {
			// The ECES networks are registered in Forks with a prefix.
			if err := tt.checkFailure(t, test.Run(ETCForkPrefix)); err != nil {
				t.Error(err)
			}
		})
	})
}
