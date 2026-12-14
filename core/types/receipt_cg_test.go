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

package types

import (
	"bytes"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
)

// Receipts of the Ethereum Classic blocks before Atlantis (EIP-658) carry
// the intermediate state root instead of a status code. Both the consensus
// and the storage encodings must keep it.
func TestReceiptPostStateRLP(t *testing.T) {
	root := common.HexToHash("0x5a5b").Bytes()
	receipt := &Receipt{PostState: root, CumulativeGasUsed: 21000, Logs: []*Log{}}

	enc, err := rlp.EncodeToBytes(receipt)
	if err != nil {
		t.Fatal(err)
	}
	var dec Receipt
	if err := rlp.DecodeBytes(enc, &dec); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec.PostState, root) {
		t.Errorf("consensus encoding: post state %x, want %x", dec.PostState, root)
	}

	enc, err = rlp.EncodeToBytes((*ReceiptForStorage)(receipt))
	if err != nil {
		t.Fatal(err)
	}
	var stored ReceiptForStorage
	if err := rlp.DecodeBytes(enc, &stored); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored.PostState, root) {
		t.Errorf("storage encoding: post state %x, want %x", stored.PostState, root)
	}
}
