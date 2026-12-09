// Copyright 2023 The go-ethereum Authors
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

package apitypes

import (
	"bytes"
	"encoding/json"
	"math/big"
	"reflect"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/holiman/uint256"
)

func TestIsPrimitive(t *testing.T) {
	t.Parallel()
	// Expected positives
	for i, tc := range []string{
		"int24", "int24[]", "uint88", "uint88[]", "uint", "uint[]", "int256", "int256[]",
		"uint96", "uint96[]", "int96", "int96[]", "bytes17[]", "bytes17",
	} {
		if !isPrimitiveTypeValid(tc) {
			t.Errorf("test %d: expected '%v' to be a valid primitive", i, tc)
		}
	}
	// Expected negatives
	for i, tc := range []string{
		"int257", "int257[]", "uint88 ", "uint88 []", "uint257", "uint-1[]",
		"uint0", "uint0[]", "int95", "int95[]", "uint1", "uint1[]", "bytes33[]", "bytess",
	} {
		if isPrimitiveTypeValid(tc) {
			t.Errorf("test %d: expected '%v' to not be a valid primitive", i, tc)
		}
	}
}

func TestSetCodeTxArgs(t *testing.T) {
	to := common.HexToAddress("0x1000000000000000000000000000000000000001")
	from := common.NewMixedcaseAddress(common.HexToAddress("0x9000000000000000000000000000000000000009"))
	mixedTo := common.NewMixedcaseAddress(to)
	input := hexutil.Bytes{0x01, 0x02}
	chainID := hexutil.Big(*big.NewInt(5))
	maxFee := hexutil.Big(*big.NewInt(30))
	maxTip := hexutil.Big(*big.NewInt(3))
	value := hexutil.Big(*big.NewInt(7))
	accessList := types.AccessList{{
		Address:     common.HexToAddress("0x2000000000000000000000000000000000000002"),
		StorageKeys: []common.Hash{common.HexToHash("0x01")},
	}}
	auth := types.SetCodeAuthorization{
		ChainID: *uint256.NewInt(5),
		Address: common.HexToAddress("0x3000000000000000000000000000000000000003"),
		Nonce:   9,
		V:       1,
		R:       *uint256.NewInt(10),
		S:       *uint256.NewInt(11),
	}
	args := SendTxArgs{
		From:                 from,
		To:                   &mixedTo,
		Gas:                  21000,
		MaxFeePerGas:         &maxFee,
		MaxPriorityFeePerGas: &maxTip,
		Value:                value,
		Nonce:                4,
		Input:                &input,
		AccessList:           &accessList,
		ChainID:              &chainID,
		AuthorizationList:    []types.SetCodeAuthorization{auth},
	}
	blob, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(blob, []byte(`"authorizationList"`)) {
		t.Fatalf("marshaled args missing authorizationList: %s", blob)
	}
	var decoded SendTxArgs
	if err := json.Unmarshal(blob, &decoded); err != nil {
		t.Fatal(err)
	}
	tx, err := decoded.ToTransaction()
	if err != nil {
		t.Fatal(err)
	}
	if have, want := tx.Type(), uint8(types.SetCodeTxType); have != want {
		t.Fatalf("have tx type %d, want %d", have, want)
	}
	if have := tx.To(); have == nil || *have != to {
		t.Fatalf("have to %v, want %v", have, to)
	}
	if have, want := tx.ChainId(), big.NewInt(5); have.Cmp(want) != 0 {
		t.Fatalf("have chain id %v, want %v", have, want)
	}
	if !bytes.Equal(tx.Data(), input) {
		t.Fatalf("have input %x, want %x", tx.Data(), input)
	}
	if !reflect.DeepEqual(tx.AccessList(), accessList) {
		t.Fatalf("have access list %#v, want %#v", tx.AccessList(), accessList)
	}
	if !reflect.DeepEqual(tx.SetCodeAuthorizations(), []types.SetCodeAuthorization{auth}) {
		t.Fatalf("have auth list %#v, want %#v", tx.SetCodeAuthorizations(), []types.SetCodeAuthorization{auth})
	}
}
