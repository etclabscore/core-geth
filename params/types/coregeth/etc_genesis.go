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

package coregeth

import (
	"encoding/json"
	"math"
	"math/big"

	"github.com/ethereum/go-ethereum/params/types/ctypes"
)

// The Ethereum Classic genesis file format
// (https://github.com/etc-clients#ethereum-classic-genesis-file-format) is the
// genesis file of EIP-7949 with the forks of Ethereum Classic in its config. A
// key names a fork, and core-geth sets the EIPs and ECIPs of that fork at the
// block of the key. As in EIP-7949, keys that the format does not define are
// ignored.

// ETCGenesisForkKeys are the config keys that mark the Ethereum Classic genesis
// format: its fork keys, except homesteadBlock, which is also a key of the
// go-ethereum format.
var ETCGenesisForkKeys = []string{
	"gasRepriceBlock",
	"dieHardBlock",
	"gothamBlock",
	"defuseDifficultyBombBlock",
	"atlantisBlock",
	"aghartaBlock",
	"phoenixBlock",
	"thanosBlock",
	"magnetoBlock",
	"mystiqueBlock",
	"spiralBlock",
	"waspBlock",
}

// etcGenesisDefaultEraRounds is the ECIP-1017 era length when the config does
// not set ecip1017EraRounds.
const etcGenesisDefaultEraRounds = 5_000_000

// etcGenesisConfig holds the keys of the config of the Ethereum Classic genesis
// format. A key that is absent is nil.
type etcGenesisConfig struct {
	ChainID           *big.Int `json:"chainId"`
	NetworkID         *uint64  `json:"networkId"`
	ECIP1017EraRounds *uint64  `json:"ecip1017EraRounds"`

	Homestead  *uint64 `json:"homesteadBlock"`
	GasReprice *uint64 `json:"gasRepriceBlock"`
	DieHard    *uint64 `json:"dieHardBlock"`
	Gotham     *uint64 `json:"gothamBlock"`
	DefuseBomb *uint64 `json:"defuseDifficultyBombBlock"`
	Atlantis   *uint64 `json:"atlantisBlock"`
	Agharta    *uint64 `json:"aghartaBlock"`
	Phoenix    *uint64 `json:"phoenixBlock"`
	Thanos     *uint64 `json:"thanosBlock"`
	Magneto    *uint64 `json:"magnetoBlock"`
	Mystique   *uint64 `json:"mystiqueBlock"`
	Spiral     *uint64 `json:"spiralBlock"`
	Wasp       *uint64 `json:"waspBlock"`
}

// UnmarshalJSON reads a config in the core-geth schema or, when it has any of
// ETCGenesisForkKeys, in the Ethereum Classic genesis format.
func (c *CoreGethChainConfig) UnmarshalJSON(input []byte) error {
	var keys map[string]json.RawMessage
	if json.Unmarshal(input, &keys) == nil {
		for _, k := range ETCGenesisForkKeys {
			if _, ok := keys[k]; ok {
				var conf etcGenesisConfig
				if err := json.Unmarshal(input, &conf); err != nil {
					return err
				}
				*c = *conf.translate()
				return nil
			}
		}
	}
	type plain CoreGethChainConfig
	return json.Unmarshal(input, (*plain)(c))
}

// translate sets the EIPs and ECIPs of each fork at the block of its key, in
// the groups of the Classic and Mordor configs. A fork whose key is absent
// never activates. MESS and the block hashes required from peers are not part
// of the format, and are not set.
func (conf *etcGenesisConfig) translate() *CoreGethChainConfig {
	c := &CoreGethChainConfig{
		ChainID: conf.ChainID,
		Ethash:  new(ctypes.EthashConfig),
	}
	switch {
	case conf.NetworkID != nil:
		c.NetworkID = *conf.NetworkID
	case conf.ChainID != nil:
		c.NetworkID = conf.ChainID.Uint64()
	}
	set := func(n *uint64, fields ...**big.Int) {
		if n == nil {
			return
		}
		for _, f := range fields {
			*f = new(big.Int).SetUint64(*n)
		}
	}
	set(conf.Homestead, &c.EIP2FBlock, &c.EIP7FBlock)
	set(conf.GasReprice, &c.EIP150Block)
	set(conf.DieHard, &c.EIP155Block, &c.EIP160FBlock)
	set(conf.Gotham, &c.ECIP1017FBlock)
	set(conf.DefuseBomb, &c.DisposalBlock)
	set(conf.Atlantis,
		&c.EIP161FBlock, &c.EIP170FBlock,
		&c.EIP100FBlock, &c.EIP140FBlock, &c.EIP198FBlock, &c.EIP211FBlock,
		&c.EIP212FBlock, &c.EIP213FBlock, &c.EIP214FBlock, &c.EIP658FBlock)
	set(conf.Agharta, &c.EIP145FBlock, &c.EIP1014FBlock, &c.EIP1052FBlock)
	set(conf.Phoenix,
		&c.EIP152FBlock, &c.EIP1108FBlock, &c.EIP1344FBlock,
		&c.EIP1884FBlock, &c.EIP2028FBlock, &c.EIP2200FBlock)
	set(conf.Thanos, &c.ECIP1099FBlock)
	set(conf.Magneto, &c.EIP2565FBlock, &c.EIP2718FBlock, &c.EIP2929FBlock, &c.EIP2930FBlock)
	set(conf.Mystique, &c.EIP3529FBlock, &c.EIP3541FBlock)
	set(conf.Spiral, &c.EIP3651FBlock, &c.EIP3855FBlock, &c.EIP3860FBlock, &c.EIP6049FBlock)
	set(conf.Wasp, &c.EIP1153FBlock, &c.EIP1559FBlock, &c.EIP5656FBlock, &c.EIP6780FBlock, &c.EIP7702FBlock)

	// The EIP-1559 fee parameters of Wasp, as in the Classic and Mordor
	// configs. They take effect only from the EIP-1559 transition.
	one, zero := uint64(1), uint64(0)
	c.EIP1559ElasticityMultiplier = &one
	c.EIP1559InitialBaseFee = &zero

	// ECIP-1017 eras apply from Gotham.
	if conf.Gotham != nil {
		rounds := uint64(etcGenesisDefaultEraRounds)
		if conf.ECIP1017EraRounds != nil {
			rounds = *conf.ECIP1017EraRounds
		}
		c.ECIP1017EraRounds = new(big.Int).SetUint64(rounds)
	}

	// ECIP-1010: the bomb pauses from Die Hard to the block before Gotham.
	// Without Gotham the pause does not end: it lasts up to the largest block
	// number, which core-geth does not count as a fork. With Gotham at Die
	// Hard there is no pause, as in the Mordor config.
	if conf.DieHard != nil {
		dieHard := *conf.DieHard
		switch {
		case conf.Gotham == nil:
			c.ECIP1010PauseBlock = new(big.Int).SetUint64(dieHard)
			c.ECIP1010Length = new(big.Int).SetUint64(math.MaxUint64 - dieHard)
		case *conf.Gotham > dieHard:
			c.ECIP1010PauseBlock = new(big.Int).SetUint64(dieHard)
			c.ECIP1010Length = new(big.Int).SetUint64(*conf.Gotham - dieHard)
		}
	}
	return c
}
