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
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/rlp"
)

// Decoding a block must fail on malformed RLP. Block.DecodeRLP reads the
// list size before decoding the fields, so an error from the decoding of
// the fields must not be dropped.
func TestBlockDecodeRLPMalformed(t *testing.T) {
	for _, tt := range []struct {
		name string
		enc  string
	}{
		{"empty list", "c0"},
		{"list with an empty header", "c1c0"},
		{"list with a header and no body", "c2c0c0"},
		{"truncated list", "f90200c0"},
		{"not a list", "80"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var b Block
			if err := rlp.DecodeBytes(common.FromHex(tt.enc), &b); err == nil {
				t.Fatalf("decoded malformed block %s without error", tt.enc)
			}
		})
	}
}
