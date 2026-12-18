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
	"math/rand"
	"testing"

	"github.com/ethereum/go-ethereum/core/rawdb"
)

func TestBlockchain(t *testing.T) {
	bt := new(testMatcher)
	// General state tests are 'exported' as blockchain tests, but we can run them natively.
	// For speedier CI-runs, the line below can be uncommented, so those are skipped.
	// For now, in hardfork-times (Berlin), we run the tests both as StateTests and
	// as blockchain tests, since the latter also covers things like receipt root
	bt.skipLoad(`^GeneralStateTests/`)

	// Skip random failures due to selfish mining test
	bt.skipLoad(`.*bcForgedTest/bcForkUncle\.json`)

	// Test fails due to EOA logic (codeHash empty condition),
	// see state_transition preCheck function.
	bt.skipLoad(`.*ValidBlocks/VMTests/vmSystemOperations/suicide0.json`)

	// Slow tests
	bt.slow(`.*bcExploitTest/DelegateCallSpam.json`)
	bt.slow(`.*bcExploitTest/ShanghaiLove.json`)
	bt.slow(`.*bcExploitTest/SuicideIssue.json`)
	bt.slow(`.*/bcForkStressTest/`)
	bt.slow(`.*/bcGasPricerTest/RPC_API_Test.json`)
	bt.slow(`.*/bcWalletTest/`)

	// Very slow test
	bt.skipLoad(`.*/stTimeConsuming/.*`)
	// test takes a lot for time and goes easily OOM because of sha3 calculation on a huge range,
	// using 4.6 TGas
	bt.skipLoad(`.*randomStatetest94.json.*`)

	// This directory contains no test.
	bt.skipLoad(`.*\.meta/.*`)

	// Broken tests: these expect the collision rules of the Paris fork.
	bt.skipLoad(`RevertInCreateInInit`)
	bt.skipLoad(`InitCollisionParis`)
	bt.skipLoad(`dynamicAccountOverwriteEmpty_Paris`)
	bt.skipLoad(`create2collisionStorageParis`)

	// The fixtures carry forks the client does not implement.
	bt.skipFork(unsupportedForks)

	// The pre-Cancun state and blockchain tests are frozen in LegacyTests/Cancun.
	// go-ethereum does not run them, the client does.
	for _, dir := range []string{blockTestDir, legacyCancunBlockTestDir} {
		bt.walk(t, dir, func(t *testing.T, name string, test *BlockTest) {
			execBlockTest(t, bt, test)
		})
	}
	// LegacyTests/Constantinople also holds blockchain tests generated before
	// Istanbul; they derive from GeneralStateTests, which run natively, so they
	// are not run here.
}

// TestExecutionSpecBlocktests runs the test fixtures from execution-spec-tests
// and, in the subtest ECES, those of the Ethereum Classic execution specs.
func TestExecutionSpecBlocktests(t *testing.T) {
	bt := new(testMatcher)
	bt.skipFork(unsupportedForks)

	bt.walk(t, executionSpecBlockchainTestDir, func(t *testing.T, name string, test *BlockTest) {
		execBlockTest(t, bt, test)
	})
	t.Run("ECES", func(t *testing.T) {
		bt.walk(t, ecesBlockchainTestDir, func(t *testing.T, name string, test *BlockTest) {
			// The ECES networks are registered in Forks with a prefix.
			test.json.Network = ETCForkPrefix + test.json.Network
			execBlockTest(t, bt, test)
		})
	})
}

func execBlockTest(t *testing.T, bt *testMatcher, test *BlockTest) {
	if bt.forkSkipped(test.Network()) {
		t.Skipf("fork %s is not implemented", test.Network())
	}
	// If -short flag is used, we don't execute all four permutations, only one.
	executionMask := 0xf
	if testing.Short() {
		executionMask = (1 << (rand.Int63() & 4))
	}
	if executionMask&0x1 != 0 {
		if err := bt.checkFailure(t, test.Run(false, rawdb.HashScheme, nil, nil)); err != nil {
			t.Errorf("test in hash mode without snapshotter failed: %v", err)
			return
		}
	}
	if executionMask&0x2 != 0 {
		if err := bt.checkFailure(t, test.Run(true, rawdb.HashScheme, nil, nil)); err != nil {
			t.Errorf("test in hash mode with snapshotter failed: %v", err)
			return
		}
	}
	if executionMask&0x4 != 0 {
		if err := bt.checkFailure(t, test.Run(false, rawdb.PathScheme, nil, nil)); err != nil {
			t.Errorf("test in path mode without snapshotter failed: %v", err)
			return
		}
	}
	if executionMask&0x8 != 0 {
		if err := bt.checkFailure(t, test.Run(true, rawdb.PathScheme, nil, nil)); err != nil {
			t.Errorf("test in path mode with snapshotter failed: %v", err)
			return
		}
	}
}
