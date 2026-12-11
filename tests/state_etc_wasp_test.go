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
	"math/big"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
)

// etcWaspChainID1 is the fork name of ETC_Wasp with chain ID 1, the chain
// the fixture transactions are signed for.
const etcWaspChainID1 = "ETC_Wasp_ChainID1"

// TestETCWaspCancunState runs the Cancun EIP-1153 and EIP-5656 state tests
// with the Cancun post states checked against ETC_Wasp. The execution spec
// tests are included when they are present.
func TestETCWaspCancunState(t *testing.T) {
	base, ok := Forks["ETC_Wasp"].(*coregeth.CoreGethChainConfig)
	if !ok {
		t.Fatalf("ETC_Wasp config has type %T", Forks["ETC_Wasp"])
	}
	config := *base
	config.ChainID = big.NewInt(1)
	Forks[etcWaspChainID1] = &config
	t.Cleanup(func() { delete(Forks, etcWaspChainID1) })

	dirs := []string{
		filepath.Join(stateTestDir, "Cancun", "stEIP1153-transientStorage"),
		filepath.Join(stateTestDir, "Cancun", "stEIP5656-MCOPY"),
	}
	for _, name := range []string{"eip1153_tstore", "eip5656_mcopy"} {
		if dir := filepath.Join(executionSpecStateTestDir, "cancun", name); common.FileExist(dir) {
			dirs = append(dirs, dir)
		}
	}
	st := new(testMatcher)
	for _, dir := range dirs {
		st.walk(t, dir, func(t *testing.T, name string, test *StateTest) {
			posts := test.json.Post["Cancun"]
			if len(posts) == 0 {
				t.Fatal("no Cancun post states")
			}
			test.json.Post = map[string][]stPostState{etcWaspChainID1: posts}
			execStateTest(t, st, test)
		})
	}
}
