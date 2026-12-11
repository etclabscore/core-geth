// Copyright 2019 The multi-geth Authors
// This file is part of the multi-geth library.
//
// The multi-geth library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The multi-geth library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the multi-geth library. If not, see <http://www.gnu.org/licenses/>.

package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/confp"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/genesisT"
	"github.com/go-test/deep"
	"github.com/iancoleman/strcase"
)

// TestETCTestConfigs checks the Ethereum Classic test configurations through
// the configurator API: every transition of params.ClassicChainConfig, with
// the forks of etcUnscheduledForks scheduled, is at block 0, at block 5 or
// absent, as the network name says.
func TestETCTestConfigs(t *testing.T) {
	if os.Getenv(CG_CHAINCONFIG_CONSENSUS_EQ_CLIQUE) != "" {
		t.Skip("the Ethash transitions are not defined for Clique")
	}
	forks := len(etcForks) + len(etcUnscheduledForks)
	if got, want := len(etcTestConfigs()), 2*forks-1; got != want {
		t.Fatalf("have %d configurations, want %d", got, want)
	}
	classic, blocks := etcScheduledClassic()
	classicFns, names := confp.Transitions(classic)
	check := func(network string, from, to uint64) {
		config, ok := Forks[ETCForkPrefix+network]
		if !ok {
			t.Fatalf("no configuration for %s", network)
		}
		if id := config.GetChainID(); id == nil || id.Uint64() != 61 {
			t.Errorf("%s: chain id %v, want 61", network, id)
		}
		fns, _ := confp.Transitions(config)
		for i, name := range names {
			// ECBP-1100 is a fork-choice rule. The ECIP-1010 continuation
			// is the pause plus a length, which is kept as a duration.
			if strings.Contains(name, "ECBP1100") || name == "GetEthashECIP1010ContinueTransition" {
				continue
			}
			var want *uint64
			if c := classicFns[i](); c != nil {
				switch {
				case *c <= from:
					want = new(uint64)
				case *c <= to:
					v := uint64(etcTransitionBlock)
					want = &v
				}
			}
			have := fns[i]()
			if (have == nil) != (want == nil) || (have != nil && *have != *want) {
				t.Errorf("%s: %s is %s, want %s", network, name, fmtU64(have), fmtU64(want))
			}
		}
	}
	var (
		prev     uint64
		prevName string
	)
	next := func(i int, name string, at uint64) {
		check(name, at, at)
		if i > 0 {
			check(prevName+"To"+name+"At5", prev, at)
		}
		prev, prevName = at, name
	}
	for i, f := range etcForks {
		next(i, f.name, *f.activation(params.ClassicChainConfig))
	}
	for i, f := range etcUnscheduledForks {
		next(len(etcForks)+i, f.name, blocks[i])
	}
}

func fmtU64(n *uint64) string {
	if n == nil {
		return "nil"
	}
	return fmt.Sprintf("%d", *n)
}

// TestGenStateCoreGethConfigs generates core-geth-style configurations.
// This isn't a test. It generates configs.
// Skip should be installed so this function will only be run by developers as needed.
func TestGenStateCoreGethConfigs(t *testing.T) {
	t.Skip()
	st := new(testMatcher)

	// FYI: Possibly the slowest and stupidest way to write 14 files: read 42189 test to do it
	// and write each file 1486 times.
	for _, d := range []string{
		stateTestDir,
		legacyStateTestDir,
	} {
		st.walkFullName(t, d, func(t *testing.T, name string, test *StateTest) {
			subtests := test.Subtests(nil)
			for _, subtest := range subtests {
				genesis := test.genesis(Forks[subtest.Fork])

				cgConfig := &coregeth.CoreGethChainConfig{}
				err := confp.Crush(cgConfig, genesis.Config, true)
				if err != nil {
					t.Fatal(err)
				}
				genesis.Config = cgConfig

				b, err := json.MarshalIndent(genesis, "", "    ")
				if err != nil {
					t.Fatal(err)
				}
				filename := filepath.Join(
					coregethSpecsDir,
					strcase.ToSnake(subtest.Fork)+"_test.json",
				)
				err = os.WriteFile(filename, b, os.ModePerm)
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// TestGeneratedConfigsEq tests that the CoreGeth configuration described in
// ../params/coregeth.json.d/berlin_test.json (a configuration which is relevant to
// state tests) is equivalent to the configuration coded at Forks["Berlin"].
// Note that when run with COREGETH_TESTS_CHAINCONFIG_FEATURE_EQUIVALENCE_COREGETH, for example,
// the coded configuration will have been init'd with a CoreGeth-struct value (as opposed
// to the default go-ethereum value).
func TestGeneratedConfigsEq(t *testing.T) {
	specPath := filepath.Join(coregethSpecsDir, "berlin_test.json")
	gen := &genesisT.Genesis{
		Config: &coregeth.CoreGethChainConfig{},
	}
	if err := readJSONFromFile(specPath, gen); err != nil {
		t.Fatal(err)
	}

	coded := Forks["Berlin"]

	// Special case handling for EIP1283.
	if coded.GetEIP1283Transition() == nil && coded.GetEIP1283DisableTransition() == nil {
		e1283 := gen.Config.GetEIP1283Transition()
		d1283 := gen.Config.GetEIP1283DisableTransition()

		if (e1283 == nil && d1283 == nil) ||
			(*e1283 == *d1283) {
			gen.Config.SetEIP1283Transition(nil)
			gen.Config.SetEIP1283DisableTransition(nil)
		}
	}

	if err := confp.Equivalent(gen.Config, coded); err != nil {
		t.Error(err)
	}
}

// TestConvertDefaultsBounce tests that for a few default Forks configuration values (which are used in tests),
// that the convert-marshal-unmarshal cycle (here, a "bounce") results in equivalent chain configurations.
// EIP1234 is used as a canary test since I have seen that fail most lately, and it involved some complicated
// encoding and interdependencies (is Ethash, rel EIP649, map encoding vs. inferrable boolean field).
func TestConvertDefaultsBounce(t *testing.T) {
	for _, forkName := range []string{"Constantinople", "Istanbul", "Berlin", "London", "ArrowGlacier"} {
		t.Run(forkName, func(t *testing.T) {
			forkConfig := Forks[forkName]
			eip1234 := forkConfig.GetEthashEIP1234Transition()

			// Crush the original config (type) into the CoreGeth chain config data type.
			coreGethConfig := &coregeth.CoreGethChainConfig{}
			err := confp.Crush(coreGethConfig, forkConfig, true)
			if err != nil {
				t.Fatal(err)
			}

			// Read the EIP1234 value from the converted version.
			cg1234 := coreGethConfig.GetEthashEIP1234Transition()

			t.Logf("DEBUG1/%s eip=%s cg=%s", forkName, fmtU64(eip1234), fmtU64(cg1234))

			// Assert that the converted chain configuration data type is equivalent to the original.
			err = confp.Equivalent(forkConfig, coreGethConfig)
			if err != nil {
				t.Fatal(err)
			}

			b, _ := json.MarshalIndent(coreGethConfig, "", "    ")
			t.Log(string(b))

			coreGethConfig2 := &coregeth.CoreGethChainConfig{}
			err = json.Unmarshal(b, coreGethConfig2)
			if err != nil {
				t.Fatal(err)
			}

			cg2_1234 := coreGethConfig2.GetEthashEIP1234Transition()

			t.Logf("DEBUG2/%s eip=%s cg=%s cg2=%s", forkName, fmtU64(eip1234), fmtU64(cg1234), fmtU64(cg2_1234))

			err = confp.Equivalent(forkConfig, coreGethConfig2)
			if err != nil {
				jb, err := json.MarshalIndent(coreGethConfig2, "", "    ")
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("%s", string(jb))

				for _, d := range deep.Equal(coreGethConfig, coreGethConfig2) {
					t.Logf("diff: %s", d)
				}

				t.Fatal(forkName, err)
			}
		})
	}
}

// walkFullName invokes its runTest argument for all subtests in the given directory.
// Unlike tm.walk, it does not trim the directory prefix, so a subtest is named
// after the full path of its file.
//
// runTest should be a function of type func(t *testing.T, name string, x <TestType>),
// where TestType is the type of the test contained in test files.
func (tm *testMatcher) walkFullName(t *testing.T, dir string, runTest interface{}) {
	// Walk the directory.
	dirinfo, err := os.Stat(dir)
	if os.IsNotExist(err) || !dirinfo.IsDir() {
		fmt.Fprintf(os.Stderr, "can't find test files in %s, did you clone the tests submodule?\n", dir)
		t.Skip("missing test files")
	}
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		name := filepath.ToSlash(path) // <-- The difference.
		if info.IsDir() {
			if _, skipload := tm.findSkip(name + "/"); skipload {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) == ".json" {
			t.Run(name, func(t *testing.T) { tm.runTestFile(t, path, name, runTest) })
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
