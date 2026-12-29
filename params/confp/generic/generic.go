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

package generic

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/ethereum/go-ethereum/params/types/coregeth"
	"github.com/ethereum/go-ethereum/params/types/ctypes"
	"github.com/ethereum/go-ethereum/params/types/goethereum"
	"github.com/tidwall/gjson"
)

// GenericCC is a generic-y struct type used to expose some meta-logic methods
// shared by all ChainConfigurator implementations but not existing in that interface.
// These logics differentiate from the logics present in the ChainConfigurator interface
// itself because they are chain-aware, or fit nuanced, or adhoc, use cases and should
// not be demanded of EVM-based ecosystem logic as a whole. Debatable. NOTE.
type GenericCC struct {
	ctypes.ChainConfigurator
}

func AsGenericCC(c ctypes.ChainConfigurator) GenericCC {
	return GenericCC{c}
}

func (c GenericCC) DAOSupport() bool {
	if gc, ok := c.ChainConfigurator.(*goethereum.ChainConfig); ok {
		return gc.DAOForkSupport
	}
	if mg, ok := c.ChainConfigurator.(*coregeth.CoreGethChainConfig); ok {
		return mg.GetEthashEIP779Transition() != nil
	}
	panic(fmt.Sprintf("uimplemented DAO logic, config: %v", c.ChainConfigurator))
}

// etcGenesisSchemaSuffice are the keys that mark a genesis file in the Ethereum
// Classic genesis format: the fork keys of its config.
var etcGenesisSchemaSuffice = func() []string {
	keys := make([]string, len(coregeth.ETCGenesisForkKeys))
	for i, k := range coregeth.ETCGenesisForkKeys {
		keys[i] = "config." + k
	}
	return keys
}()

// Following vars define sufficient JSON schema keys for configurator type inference.
var (
	// Fields known (and unique, if possible) to etclabscore/core-geth.
	coregethSchemaSuffice = []string{
		"networkId", "config.networkId",
		"requireBlockHashes", "config.requireBlockHashes",
		"eip2FBlock", "config.eip2FBlock",
		"supportedProtocolVersions", "config.supportedProtocolVersions",
		"mldsaPrecompileBlock", "config.mldsaPrecompileBlock",
	}
	// Fields unknown for etclabscore/core-geth.
	coregethSchemaMustNot = []string{
		"EIP1108FBlock", "config.EIP1108FBlock",
		"eip158Block", "config.eip158Block",
		"daoForkSupport", "config.daoForkSupport",
	}

	// Fields known to ethereum/go-ethereum.
	goethereumSchemaSuffice = []string{
		"difficulty",
		"byzantiumBlock", "config.byzantiumBlock",
		"chainId", "config.chainId",
		"homesteadBlock", "config.homesteadBlock",
	}
	// Fields unknown to ethereum/go-ethereum.
	goethereumSchemaMustNot = []string{
		"engine",
		"genesis.seal",
		"networkId", "config.networkId",
		"mldsaPrecompileBlock", "config.mldsaPrecompileBlock",
	}
)

// goethereumOnlySchemaKeys identifies fields that would be silently discarded
// if an Ethereum-form configuration were inferred as Core-Geth from ML-DSA alone.
func goethereumOnlySchemaKeys() []string {
	known := make(map[string]bool)
	core := reflect.TypeOf(coregeth.CoreGethChainConfig{})
	for i := 0; i < core.NumField(); i++ {
		name := strings.SplitN(core.Field(i).Tag.Get("json"), ",", 2)[0]
		if name != "" && name != "-" {
			known[name] = true
		}
	}
	var keys []string
	geth := reflect.TypeOf(goethereum.ChainConfig{})
	for i := 0; i < geth.NumField(); i++ {
		name := strings.SplitN(geth.Field(i).Tag.Get("json"), ",", 2)[0]
		if name != "" && name != "-" && !known[name] {
			keys = append(keys, name, "config."+name)
		}
	}
	return keys
}

var mldsaIncompatibleSchemaKeys = goethereumOnlySchemaKeys()

func UnmarshalChainConfigurator(input []byte) (ctypes.ChainConfigurator, error) {
	// An explicit ML-DSA field selects Core-Geth's fork schema. Reject known
	// Ethereum-only fields rather than dropping other consensus rules. Inputs
	// without ML-DSA retain the existing inference behavior.
	hasMLDSA, err := asMapHasAnyKey(input, []string{"mldsaPrecompileBlock", "config.mldsaPrecompileBlock"})
	if err != nil {
		return nil, err
	}
	if hasMLDSA {
		incompatible, err := asMapHasAnyKey(input, mldsaIncompatibleSchemaKeys)
		if err != nil {
			return nil, err
		}
		if incompatible {
			return nil, errors.New("ML-DSA configuration mixes incompatible fork schemas")
		}
	}
	var cases = []struct {
		cnf        ctypes.ChainConfigurator
		sufficient []string
		negates    []string
	}{
		// The Ethereum Classic genesis format shares chainId and networkId
		// with the other schemas, so it is detected first. Its config is
		// read by CoreGethChainConfig.UnmarshalJSON.
		{&coregeth.CoreGethChainConfig{}, etcGenesisSchemaSuffice, nil},
		{&coregeth.CoreGethChainConfig{}, coregethSchemaSuffice, coregethSchemaMustNot},
		{&goethereum.ChainConfig{}, goethereumSchemaSuffice, goethereumSchemaMustNot},
	}
	for _, c := range cases {
		ok, err := asMapHasAnyKey(input, c.sufficient)
		if err != nil {
			return nil, err
		}
		negated := false
		if len(c.negates) > 0 {
			negated, err = asMapHasAnyKey(input, c.negates)
			if err != nil {
				return nil, err
			}
		}
		if !negated && ok {
			if err := json.Unmarshal(input, c.cnf); err != nil {
				return nil, err
			}
			return c.cnf, nil
		}
	}
	return nil, errors.New("invalid configurator schema")
}

func asMapHasAnyKey(input []byte, keys []string) (bool, error) {
	results := gjson.GetManyBytes(input, keys...)
	for _, g := range results {
		if g.Exists() {
			return true, nil
		}
	}
	return false, nil
}
