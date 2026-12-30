package crypto

import (
	"math/big"

	"github.com/btcsuite/btcd/btcec/v2"
)

// infinitySig reports whether the signature verifies against the point at infinity.
func infinitySig(hash, sig []byte) bool {
	if len(sig) != SignatureLength || sig[64] > 1 {
		return false
	}
	curve := btcec.S256()
	P := curve.Params().P
	N := curve.Params().N
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:64])
	if r.Sign() == 0 || s.Sign() == 0 || r.Cmp(N) >= 0 || s.Cmp(N) >= 0 || r.Cmp(P) >= 0 {
		return false
	}
	y2 := new(big.Int).Exp(r, big.NewInt(3), P)
	y2.Add(y2, big.NewInt(7))
	y2.Mod(y2, P)
	exp := new(big.Int).Add(P, big.NewInt(1))
	exp.Rsh(exp, 2)
	y := new(big.Int).Exp(y2, exp, P)
	chk := new(big.Int).Mul(y, y)
	chk.Mod(chk, P)
	if chk.Cmp(y2) != 0 {
		return false
	}
	if y.Bit(0) != uint(sig[64]) {
		y.Sub(P, y)
	}
	sx, sy := curve.ScalarMult(r, y, s.Bytes())
	ex, ey := curve.ScalarBaseMult(hash)
	return sx.Cmp(ex) == 0 && sy.Cmp(ey) == 0
}
