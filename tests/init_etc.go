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
	"fmt"
	"math/big"
	"reflect"
	"strings"

	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
)

// ETCForkPrefix prefixes the names under which the Ethereum Classic test
// configurations are registered in Forks. The Ethereum Classic execution
// spec fixtures name their networks Frontier, Homestead, GasReprice, ...,
// and FrontierToHomesteadAt5, ...; Forks also holds Ethereum configurations
// named Frontier and Homestead, so the Ethereum Classic ones are registered
// as ETC_Frontier, ETC_Homestead, ETC_FrontierToHomesteadAt5, and so on.
const ETCForkPrefix = "ETC_"

// etcFork is a fork of Ethereum Classic mainnet, with the transition of
// params.ClassicChainConfig that activates it.
type etcFork struct {
	name       string
	activation func(c *coregeth.CoreGethChainConfig) *uint64
}

// etcForks lists the forks of Ethereum Classic mainnet in activation order.
// Their activation blocks are read from params.ClassicChainConfig.
var etcForks = []etcFork{
	{"Frontier", func(c *coregeth.CoreGethChainConfig) *uint64 { return new(uint64) }},
	{"Homestead", (*coregeth.CoreGethChainConfig).GetEIP7Transition},
	{"GasReprice", (*coregeth.CoreGethChainConfig).GetEIP150Transition},
	{"DieHard", (*coregeth.CoreGethChainConfig).GetEIP160Transition},
	{"Gotham", (*coregeth.CoreGethChainConfig).GetEthashECIP1017Transition},
	{"DefuseDifficultyBomb", (*coregeth.CoreGethChainConfig).GetEthashECIP1041Transition},
	{"Atlantis", (*coregeth.CoreGethChainConfig).GetEIP161abcTransition},
	{"Agharta", (*coregeth.CoreGethChainConfig).GetEIP145Transition},
	{"Phoenix", (*coregeth.CoreGethChainConfig).GetEIP2200Transition},
	{"Thanos", (*coregeth.CoreGethChainConfig).GetEthashECIP1099Transition},
	{"Magneto", (*coregeth.CoreGethChainConfig).GetEIP2929Transition},
	{"Mystique", (*coregeth.CoreGethChainConfig).GetEIP3529Transition},
	{"Spiral", (*coregeth.CoreGethChainConfig).GetEIP3855Transition},
}

// etcUnscheduledFork is a fork of Ethereum Classic that has no activation
// block on mainnet yet. schedule activates it at block n of a config.
type etcUnscheduledFork struct {
	name     string
	schedule func(c *coregeth.CoreGethChainConfig, n uint64)
}

// etcUnscheduledForks lists the forks of Ethereum Classic without an
// activation block on mainnet, in activation order, after those of etcForks.
var etcUnscheduledForks = []etcUnscheduledFork{
	{"Wasp", scheduleWasp},
}

// scheduleWasp activates Wasp at block n: EIP-1153, EIP-1559 without EIP-3198,
// with an elasticity multiplier of 1 and an initial base fee of 0, EIP-5656,
// EIP-6780 and EIP-7702.
func scheduleWasp(c *coregeth.CoreGethChainConfig, n uint64) {
	one, zero := uint64(1), uint64(0)
	c.EIP1153FBlock = new(big.Int).SetUint64(n)
	c.EIP1559FBlock = new(big.Int).SetUint64(n)
	c.EIP1559ElasticityMultiplier = &one
	c.EIP1559InitialBaseFee = &zero
	c.EIP5656FBlock = new(big.Int).SetUint64(n)
	c.EIP6780FBlock = new(big.Int).SetUint64(n)
	c.EIP7702FBlock = new(big.Int).SetUint64(n)
}

// etcScheduledClassic returns a copy of params.ClassicChainConfig with the
// forks of etcUnscheduledForks activated one block apart after the last fork
// of etcForks, and their activation blocks.
func etcScheduledClassic() (*coregeth.CoreGethChainConfig, []uint64) {
	c := *params.ClassicChainConfig
	at := *etcForks[len(etcForks)-1].activation(&c)
	blocks := make([]uint64, len(etcUnscheduledForks))
	for i, f := range etcUnscheduledForks {
		at++
		f.schedule(&c, at)
		blocks[i] = at
	}
	return &c, blocks
}

// etcTransitionBlock is the block at which the transition networks of the
// fixtures activate the second fork.
const etcTransitionBlock = 5

// etcTestConfigs derives a test configuration from params.ClassicChainConfig
// for every fork of Ethereum Classic, and for every transition between two
// consecutive forks at block 5. They are keyed by fixture network name. The
// forks of etcUnscheduledForks are scheduled after the last fork of etcForks
// (see etcScheduledClassic).
func etcTestConfigs() map[string]ctypes.ChainConfigurator {
	classic, blocks := etcScheduledClassic()
	configs := make(map[string]ctypes.ChainConfigurator)
	var (
		prev     uint64
		prevName string
	)
	add := func(i int, name string, at uint64) {
		configs[name] = rebaseClassic(classic, at, at)
		if i > 0 {
			configs[prevName+"To"+name+"At5"] = rebaseClassic(classic, prev, at)
		}
		prev, prevName = at, name
	}
	for i, f := range etcForks {
		at := f.activation(params.ClassicChainConfig)
		if at == nil {
			panic(fmt.Sprintf("fork %s has no activation in the Classic config", f.name))
		}
		add(i, f.name, *at)
	}
	for i, f := range etcUnscheduledForks {
		add(len(etcForks)+i, f.name, blocks[i])
	}
	return configs
}

// rebaseClassic copies the Classic config classic and moves its activation
// blocks: those at or below `from` move to block 0, those above `from` and at
// or below `to` move to block 5, and later ones are removed. With from == to
// the result is the fork activated at block `from`, from genesis on.
//
// It panics if classic has a time-based activation, which it does not rebase.
//
// ECBP-1100 (MESS) is a fork-choice rule, not part of the execution
// specification, and is removed. The block hashes the Classic config requires
// are those of mainnet, and are removed too.
func rebaseClassic(classic *coregeth.CoreGethChainConfig, from, to uint64) *coregeth.CoreGethChainConfig {
	c := *classic
	c.Ethash = new(ctypes.EthashConfig)
	c.RequireBlockHashes = nil
	v := reflect.ValueOf(&c).Elem()
	bigType := reflect.TypeOf((*big.Int)(nil))
	timeType := reflect.TypeOf((*uint64)(nil))
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		// Only block activations are rebased. A time activation would be
		// skipped silently, so refuse it.
		if f.Type == timeType && strings.HasSuffix(f.Name, "Time") && !v.Field(i).IsNil() {
			panic(fmt.Sprintf("rebaseClassic: the Classic config sets the time activation %s, which it does not rebase", f.Name))
		}
		if f.Type != bigType || !strings.HasSuffix(f.Name, "Block") {
			continue
		}
		field := v.Field(i)
		if field.IsNil() {
			continue
		}
		h := field.Interface().(*big.Int).Uint64()
		switch {
		case strings.HasPrefix(f.Name, "ECBP1100"):
			field.Set(reflect.Zero(bigType))
		case h <= from:
			field.Set(reflect.ValueOf(new(big.Int)))
		case h <= to:
			field.Set(reflect.ValueOf(big.NewInt(etcTransitionBlock)))
		default:
			field.Set(reflect.Zero(bigType))
		}
	}
	return &c
}

// registerETCForks adds the Ethereum Classic test configurations to Forks.
func registerETCForks() {
	for name, config := range etcTestConfigs() {
		Forks[ETCForkPrefix+name] = config
	}
}

// etcMainnetConfig is the configuration of Ethereum Classic mainnet. The
// difficulty tests of the ECES fixtures run with it: their block numbers are
// mainnet block numbers, as the difficulty bomb, its pause and its removal
// depend on them.
var etcMainnetConfig ctypes.ChainConfigurator = params.ClassicChainConfig
