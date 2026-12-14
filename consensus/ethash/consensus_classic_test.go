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

package ethash

import (
	"fmt"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/params/types/coregeth"
)

// Difficulty of Ethereum Classic: the bomb pause (ECIP-1010), the bomb
// removal (ECIP-1041), and the adjustment of EIP-2 (Homestead) and EIP-100
// (Atlantis), with its floor of -99. These rules only differ from each other
// at mainnet block numbers, which the execution spec fixtures (whose chains
// start at block 0) do not reach. The expected values are those of the
// ECIP-1010 table and of the Ethereum Classic execution specification.

// classicParentDifficulty is large enough for the minimum difficulty not to apply.
var classicParentDifficulty = new(big.Int).Exp(big.NewInt(10), big.NewInt(15), nil)

// classicStep is the unit of the difficulty adjustment: parent_difficulty // 2048.
var classicStep = new(big.Int).Div(classicParentDifficulty, big.NewInt(2048))

// classicWith returns a copy of the Classic mainnet config changed by edit.
func classicWith(edit func(c *coregeth.CoreGethChainConfig)) *coregeth.CoreGethChainConfig {
	c := *params.ClassicChainConfig
	if edit != nil {
		edit(&c)
	}
	return &c
}

// classicDifficultyChange returns the difficulty of block `number`, `seconds`
// after its parent, minus the difficulty of the parent.
func classicDifficultyChange(config *coregeth.CoreGethChainConfig, number, seconds uint64, parentHasOmmers bool) *big.Int {
	parent := &types.Header{
		Number:     new(big.Int).SetUint64(number - 1),
		Time:       1_000_000,
		Difficulty: classicParentDifficulty,
		UncleHash:  types.EmptyUncleHash,
	}
	if parentHasOmmers {
		parent.UncleHash = common.HexToHash("0x01")
	}
	d := CalcDifficulty(config, parent.Time+seconds, parent)
	return d.Sub(d, classicParentDifficulty)
}

// classicBomb returns what the bomb adds to the difficulty of block `number`.
// The block is 10 seconds after its parent, which has no ommers, so the
// adjustment is zero before and after Atlantis.
func classicBomb(config *coregeth.CoreGethChainConfig, number uint64) *big.Int {
	return classicDifficultyChange(config, number, 10, false)
}

func pow2(n int64) *big.Int { return new(big.Int).Lsh(big.NewInt(1), uint(n)) }

func TestClassicDifficultyBomb(t *testing.T) {
	var (
		mainnet = params.ClassicChainConfig
		// Homestead and Gas Reprice rules at every height: no pause, no removal.
		noPause = classicWith(func(c *coregeth.CoreGethChainConfig) {
			c.EIP2FBlock, c.EIP7FBlock = new(big.Int), new(big.Int)
			c.ECIP1010PauseBlock = nil
			c.ECIP1010Length = nil
			c.DisposalBlock = nil
		})
		// Die Hard and Gotham rules after block 5,900,000: pause, no removal.
		noRemoval = classicWith(func(c *coregeth.CoreGethChainConfig) {
			c.DisposalBlock = nil
		})
		// Defuse Difficulty Bomb rules from block 0.
		removedAtGenesis = classicWith(func(c *coregeth.CoreGethChainConfig) {
			c.EIP2FBlock, c.EIP7FBlock = new(big.Int), new(big.Int)
			c.DisposalBlock = new(big.Int)
		})
	)
	for _, tc := range []struct {
		name   string
		config *coregeth.CoreGethChainConfig
		number uint64
		want   *big.Int
	}{
		// Before the pause, the bomb is 2^(number // 100,000 - 2) (ECIP-1010).
		{"before pause", noPause, 1, big.NewInt(0)},
		{"before pause", noPause, 100_000, big.NewInt(0)},
		{"before pause", noPause, 200_000, pow2(0)},
		{"before pause", noPause, 300_000, pow2(1)},
		{"before pause", noPause, 2_000_000, pow2(18)},
		{"before pause", noPause, 2_500_000, pow2(23)},
		{"before pause", noPause, 3_000_000, pow2(28)},
		{"before pause", noPause, 4_000_000, pow2(38)},
		{"mainnet before pause", mainnet, 2_500_000, pow2(23)},
		{"mainnet before pause", mainnet, 2_999_999, pow2(27)},

		// ECIP-1010: from block 3,000,000 to 5,000,000 the bomb stays at its
		// value of block 3,000,000; afterwards it is delayed by 2,000,000
		// blocks (20 periods).
		{"pause", mainnet, 3_000_000, pow2(28)},
		{"pause", mainnet, 4_000_000, pow2(28)},
		{"pause", mainnet, 4_999_999, pow2(28)},
		{"continuation", mainnet, 5_000_000, pow2(28)},
		{"continuation", mainnet, 5_100_000, pow2(29)},
		{"continuation", mainnet, 5_200_000, pow2(30)},
		{"continuation", mainnet, 5_899_999, pow2(36)},
		{"continuation", noRemoval, 6_000_000, pow2(38)},
		{"continuation", noRemoval, 20_000_000, pow2(178)},

		// ECIP-1041: from block 5,900,000 there is no bomb.
		{"removed", mainnet, 5_900_000, big.NewInt(0)},
		{"removed", mainnet, 6_000_000, big.NewInt(0)},
		{"removed", mainnet, 20_000_000, big.NewInt(0)},
		{"removed", removedAtGenesis, 1, big.NewInt(0)},
		{"removed", removedAtGenesis, 200_000, big.NewInt(0)},
		{"removed", removedAtGenesis, 3_000_000, big.NewInt(0)},
		{"removed", removedAtGenesis, 5_000_000, big.NewInt(0)},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.name, tc.number), func(t *testing.T) {
			if have := classicBomb(tc.config, tc.number); have.Cmp(tc.want) != 0 {
				t.Errorf("bomb of block %d: have %v, want %v", tc.number, have, tc.want)
			}
		})
	}
}

// TestClassicDifficultyMinimumBeforeBomb pins the order of the client: the
// minimum difficulty applies to the adjusted difficulty, and the bomb is added
// after it.
func TestClassicDifficultyMinimumBeforeBomb(t *testing.T) {
	parent := &types.Header{
		Number:     big.NewInt(2_999_999),
		Time:       1_000_000,
		Difficulty: big.NewInt(131072),
		UncleHash:  common.HexToHash("0x01"),
	}
	got := CalcDifficulty(params.ClassicChainConfig, parent.Time+909, parent)
	if want := big.NewInt(268_566_528); got.Cmp(want) != 0 {
		t.Errorf("difficulty of block 3,000,000: have %v, want %v", got, want)
	}
}

func TestClassicDifficultyAdjustment(t *testing.T) {
	// EIP-2 from block 0: the bomb is zero at block 1.
	homestead := classicWith(func(c *coregeth.CoreGethChainConfig) {
		c.EIP2FBlock = new(big.Int)
		c.EIP7FBlock = new(big.Int)
	})
	for _, tc := range []struct {
		name    string
		config  *coregeth.CoreGethChainConfig
		number  uint64
		seconds uint64
		ommers  bool
		steps   int64
	}{
		// EIP-2: max(1 - seconds // 10, -99).
		{"EIP-2", homestead, 1, 9, false, 1},
		{"EIP-2", homestead, 1, 10, false, 0},
		{"EIP-2", homestead, 1, 19, false, 0},
		{"EIP-2", homestead, 1, 20, false, -1},
		{"EIP-2", homestead, 1, 1_000, false, -99},
		{"EIP-2 floor", homestead, 1, 1_010, false, -99},
		{"EIP-2 floor", homestead, 1, 100_000, false, -99},
		// EIP-2 is not affected by the parent's ommers.
		{"EIP-2", homestead, 1, 9, true, 1},

		// EIP-100 (Atlantis): max((2 if the parent has ommers else 1) - seconds // 9, -99).
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 8, false, 1},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 9, false, 0},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 17, false, 0},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 18, false, -1},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 8, true, 2},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 9, true, 1},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 17, true, 1},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 18, true, 0},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 26, true, 0},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 27, true, -1},
		{"EIP-100", params.ClassicChainConfig, 20_000_000, 900, false, -99},
		{"EIP-100 floor", params.ClassicChainConfig, 20_000_000, 909, false, -99},
		{"EIP-100 floor", params.ClassicChainConfig, 20_000_000, 918, true, -99},
		{"EIP-100 floor", params.ClassicChainConfig, 20_000_000, 100_000, true, -99},
	} {
		t.Run(fmt.Sprintf("%s/%ds/ommers=%v", tc.name, tc.seconds, tc.ommers), func(t *testing.T) {
			want := new(big.Int).Mul(classicStep, big.NewInt(tc.steps))
			have := classicDifficultyChange(tc.config, tc.number, tc.seconds, tc.ommers)
			if have.Cmp(want) != 0 {
				t.Errorf("difficulty change: have %v, want %v (%d steps)", have, want, tc.steps)
			}
		})
	}
}

// TestClassicDifficultyFrontierHomestead checks the difficulty of the blocks
// before Atlantis: Frontier (the 13 second threshold, before block 1,150,000
// on mainnet), Homestead (EIP-2) and, from block 3,000,000, the bomb pause of
// ECIP-1010. Every case has its own parent difficulty, which varies around the
// multiples of 2048 (the unit of the adjustment) and the minimum difficulty
// (131,072), and its own time delta, which varies around the threshold of 13
// seconds, the multiples of 10 seconds and the floor of -99.
//
// The expected values come from the Ethereum Classic execution specification
// (calculate_block_difficulty of the frontier, homestead, etc_gas_reprice and
// etc_die_hard forks), not from this client: a script called the specification
// with each (height, parent difficulty, delta). The specification raises the
// difficulty to the minimum after adding the bomb, and the client before; the
// two differ only where the minimum applies and the bomb is not zero, which
// does not happen on mainnet, so such cases are only present before block
// 200,000, where the bomb is zero.
func TestClassicDifficultyFrontierHomestead(t *testing.T) {
	const mainnet, homesteadAtGenesis = "mainnet", "homesteadAtGenesis"
	configs := map[string]*coregeth.CoreGethChainConfig{
		mainnet: params.ClassicChainConfig,
		homesteadAtGenesis: classicWith(func(c *coregeth.CoreGethChainConfig) {
			c.EIP2FBlock, c.EIP7FBlock = new(big.Int), new(big.Int)
		}),
	}
	for _, tc := range []struct {
		config                        string
		number, parent, seconds, want uint64
	}{
		{mainnet, 1, 131072, 1, 131136},                                    // frontier
		{mainnet, 1, 131072, 12, 131136},                                   // frontier
		{mainnet, 1, 131072, 13, 131072},                                   // frontier
		{mainnet, 1, 131072, 14, 131072},                                   // frontier
		{mainnet, 1, 133119, 12, 133183},                                   // frontier
		{mainnet, 1, 133120, 12, 133185},                                   // frontier
		{mainnet, 1, 133119, 13, 133055},                                   // frontier
		{mainnet, 1, 133120, 13, 133055},                                   // frontier
		{mainnet, 1, 1000000000000000, 12, 1000488281250000},               // frontier
		{mainnet, 1, 1000000000000000, 13, 999511718750000},                // frontier
		{mainnet, 1, 1000000000000000, 14, 999511718750000},                // frontier
		{mainnet, 1, 1000000000002047, 13, 999511718752047},                // frontier
		{mainnet, 1, 1000000000000000, 1000, 999511718750000},              // frontier
		{mainnet, 99999, 131072, 1, 131136},                                // frontier
		{mainnet, 99999, 131072, 12, 131136},                               // frontier
		{mainnet, 99999, 131072, 13, 131072},                               // frontier
		{mainnet, 99999, 131072, 14, 131072},                               // frontier
		{mainnet, 99999, 133120, 12, 133185},                               // frontier
		{mainnet, 99999, 133120, 13, 133055},                               // frontier
		{mainnet, 99999, 1000000000000000, 12, 1000488281250000},           // frontier
		{mainnet, 99999, 1000000000000000, 13, 999511718750000},            // frontier
		{mainnet, 99999, 1000000000000000, 14, 999511718750000},            // frontier
		{mainnet, 99999, 1000000000000000, 1000, 999511718750000},          // frontier
		{mainnet, 200000, 131072, 1, 131137},                               // frontier
		{mainnet, 200000, 131072, 12, 131137},                              // frontier
		{mainnet, 200000, 133120, 12, 133186},                              // frontier
		{mainnet, 200000, 133120, 13, 133056},                              // frontier
		{mainnet, 200000, 1000000000000000, 12, 1000488281250001},          // frontier
		{mainnet, 200000, 1000000000000000, 13, 999511718750001},           // frontier
		{mainnet, 200000, 1000000000000000, 14, 999511718750001},           // frontier
		{mainnet, 200000, 1000000000000000, 1000, 999511718750001},         // frontier
		{mainnet, 1149999, 131072, 1, 131648},                              // frontier
		{mainnet, 1149999, 131072, 12, 131648},                             // frontier
		{mainnet, 1149999, 133119, 12, 133695},                             // frontier
		{mainnet, 1149999, 133120, 12, 133697},                             // frontier
		{mainnet, 1149999, 133119, 13, 133567},                             // frontier
		{mainnet, 1149999, 133120, 13, 133567},                             // frontier
		{mainnet, 1149999, 1000000000000000, 12, 1000488281250512},         // frontier
		{mainnet, 1149999, 1000000000000000, 13, 999511718750512},          // frontier
		{mainnet, 1149999, 1000000000000000, 14, 999511718750512},          // frontier
		{mainnet, 1149999, 1000000000002047, 13, 999511718752559},          // frontier
		{mainnet, 1149999, 1000000000000000, 1000, 999511718750512},        // frontier
		{mainnet, 1150000, 131072, 1, 131648},                              // homestead
		{mainnet, 1150000, 131072, 9, 131648},                              // homestead
		{mainnet, 1150000, 133119, 9, 133695},                              // homestead
		{mainnet, 1150000, 133120, 9, 133697},                              // homestead
		{mainnet, 1150000, 133119, 20, 133567},                             // homestead
		{mainnet, 1150000, 133120, 20, 133567},                             // homestead
		{mainnet, 1150000, 133000, 20, 133448},                             // homestead
		{mainnet, 1150000, 140000, 989, 133916},                            // homestead
		{mainnet, 1150000, 1000000000000000, 1, 1000488281250512},          // homestead
		{mainnet, 1150000, 1000000000000000, 9, 1000488281250512},          // homestead
		{mainnet, 1150000, 1000000000000000, 10, 1000000000000512},         // homestead
		{mainnet, 1150000, 1000000000000000, 19, 1000000000000512},         // homestead
		{mainnet, 1150000, 1000000000000000, 20, 999511718750512},          // homestead
		{mainnet, 1150000, 1000000000000000, 29, 999511718750512},          // homestead
		{mainnet, 1150000, 1000000000000000, 30, 999023437500512},          // homestead
		{mainnet, 1150000, 1000000000000000, 989, 952636718750512},         // homestead
		{mainnet, 1150000, 1000000000000000, 990, 952148437500512},         // homestead
		{mainnet, 1150000, 1000000000000000, 999, 952148437500512},         // homestead
		{mainnet, 1150000, 1000000000000000, 1000, 951660156250512},        // homestead
		{mainnet, 1150000, 1000000000000000, 1001, 951660156250512},        // homestead
		{mainnet, 1150000, 1000000000000000, 100000, 951660156250512},      // homestead
		{mainnet, 1150000, 1000000000002047, 9, 1000488281252559},          // homestead
		{mainnet, 1150000, 1000000000002047, 20, 999511718752559},          // homestead
		{mainnet, 2999999, 1000000000000000, 9, 1000488415467728},          // gas reprice
		{mainnet, 2999999, 1000000000000000, 10, 1000000134217728},         // gas reprice
		{mainnet, 2999999, 1000000000000000, 1000, 951660290467728},        // gas reprice
		{mainnet, 3000000, 1000000000000000, 9, 1000488549685456},          // die hard
		{mainnet, 3000000, 1000000000000000, 10, 1000000268435456},         // die hard
		{mainnet, 3000000, 1000000000000000, 1000, 951660424685456},        // die hard
		{mainnet, 5000000, 1000000000000000, 9, 1000488549685456},          // die hard
		{mainnet, 5000000, 1000000000000000, 10, 1000000268435456},         // die hard
		{mainnet, 5000000, 1000000000000000, 1000, 951660424685456},        // die hard
		{mainnet, 5100000, 1000000000000000, 9, 1000488818120912},          // die hard
		{mainnet, 5100000, 1000000000000000, 10, 1000000536870912},         // die hard
		{mainnet, 5100000, 1000000000000000, 1000, 951660693120912},        // die hard
		{mainnet, 5899999, 1000000000000000, 9, 1000557000726736},          // die hard
		{mainnet, 5899999, 1000000000000000, 10, 1000068719476736},         // die hard
		{mainnet, 5899999, 1000000000000000, 1000, 951728875726736},        // die hard
		{homesteadAtGenesis, 1, 131072, 1, 131136},                         // homestead
		{homesteadAtGenesis, 1, 131072, 9, 131136},                         // homestead
		{homesteadAtGenesis, 1, 131072, 10, 131072},                        // homestead
		{homesteadAtGenesis, 1, 131072, 20, 131072},                        // homestead
		{homesteadAtGenesis, 1, 133119, 9, 133183},                         // homestead
		{homesteadAtGenesis, 1, 133120, 9, 133185},                         // homestead
		{homesteadAtGenesis, 1, 133119, 20, 133055},                        // homestead
		{homesteadAtGenesis, 1, 133120, 20, 133055},                        // homestead
		{homesteadAtGenesis, 1, 133000, 1000, 131072},                      // homestead
		{homesteadAtGenesis, 1, 133000, 990, 131072},                       // homestead
		{homesteadAtGenesis, 1, 133000, 20, 132936},                        // homestead
		{homesteadAtGenesis, 1, 140000, 989, 133404},                       // homestead
		{homesteadAtGenesis, 1, 1000000000000000, 9, 1000488281250000},     // homestead
		{homesteadAtGenesis, 1, 1000000000000000, 20, 999511718750000},     // homestead
		{homesteadAtGenesis, 1, 1000000000000000, 1000, 951660156250000},   // homestead
		{homesteadAtGenesis, 1, 1000000000002047, 9, 1000488281252047},     // homestead
		{homesteadAtGenesis, 1, 1000000000002047, 20, 999511718752047},     // homestead
		{homesteadAtGenesis, 99999, 131072, 20, 131072},                    // homestead
		{homesteadAtGenesis, 99999, 133000, 1000, 131072},                  // homestead
		{homesteadAtGenesis, 99999, 1000000000000000, 9, 1000488281250000}, // homestead
	} {
		t.Run(fmt.Sprintf("%s/block=%d/parent=%d/%ds", tc.config, tc.number, tc.parent, tc.seconds), func(t *testing.T) {
			parent := &types.Header{
				Number:     new(big.Int).SetUint64(tc.number - 1),
				Time:       1_000_000,
				Difficulty: new(big.Int).SetUint64(tc.parent),
				UncleHash:  types.EmptyUncleHash,
			}
			have := CalcDifficulty(configs[tc.config], parent.Time+tc.seconds, parent)
			if want := new(big.Int).SetUint64(tc.want); have.Cmp(want) != 0 {
				t.Errorf("difficulty: have %v, want %v", have, want)
			}
		})
	}
}
