package crypto

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

// The private key 0x00*32 has the point at infinity as public key. Recovery only
// succeeds if the infinity case is handled explicitly. Vectors: r = x(G),
// s = e (normalized), which satisfies s*R == e*G for every message hash e.
var infHash = Keccak256([]byte("infinity recovery vector"))

func infinityTestSig() []byte {
	sig := make([]byte, 65)
	r, _ := hex.DecodeString("79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	copy(sig[:32], r)
	n := S256().Params().N
	s := new(big.Int).SetBytes(infHash)
	s.Mod(s, n)
	if s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		s.Sub(n, s)
		sig[64] = 1
	}
	sb := s.Bytes()
	copy(sig[64-len(sb):64], sb)
	return sig
}

func infinityAddr() common.Address {
	return common.BytesToAddress(Keccak256(make([]byte, 64))[12:])
}

func TestEcrecoverInfinity(t *testing.T) {
	pub, err := Ecrecover(infHash, infinityTestSig())
	if err != nil {
		t.Fatalf("Ecrecover: %v", err)
	}
	if len(pub) != 65 {
		t.Fatalf("pubkey length %d", len(pub))
	}
	got := common.BytesToAddress(Keccak256(pub[1:])[12:])
	if got != infinityAddr() {
		t.Fatalf("address mismatch: got %s want %s", got.Hex(), infinityAddr().Hex())
	}
	if !bytes.Equal(pub[1:], make([]byte, 64)) {
		t.Fatalf("pubkey is not the encoded point at infinity")
	}
}

func TestSigToPubInfinity(t *testing.T) {
	pk, err := SigToPub(infHash, infinityTestSig())
	if err != nil {
		t.Fatalf("SigToPub: %v", err)
	}
	if got := PubkeyToAddress(*pk); got != infinityAddr() {
		t.Fatalf("address mismatch: got %s want %s", got.Hex(), infinityAddr().Hex())
	}
}
