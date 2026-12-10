package vm

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// These files are shared byte-for-byte with the Fukuii Elysium draft. Source
// contexts/results and the fixed-empty-context precompile expectations are
// separate: a signature valid for another context must fail this precompile.
func TestPrecompiledMLDSA65Verify_SharedConformance(t *testing.T) {
	for _, fixture := range []struct {
		file  string
		count int
	}{
		{"mldsa65_wycheproof_full.json", 210},
		{"mldsa65_nist_sigver.json", 15},
	} {
		data, err := os.ReadFile("testdata/precompiles/" + fixture.file)
		if err != nil {
			t.Fatal(err)
		}
		var suite struct {
			Tests []struct {
				Name, PublicKey, Signature, Message, Context, Result string
				ExpectedForEmptyContext                              bool
			} `json:"tests"`
		}
		if err := json.Unmarshal(data, &suite); err != nil {
			t.Fatal(err)
		}
		if len(suite.Tests) != fixture.count {
			t.Fatalf("%s: want %d cases, got %d", fixture.file, fixture.count, len(suite.Tests))
		}
		for _, test := range suite.Tests {
			t.Run(test.Name, func(t *testing.T) {
				decode := func(value string) []byte {
					t.Helper()
					decoded, err := hex.DecodeString(value)
					if err != nil {
						t.Fatal(err)
					}
					return decoded
				}
				pkBytes, sig := decode(test.PublicKey), decode(test.Signature)
				message, context := decode(test.Message), decode(test.Context)
				var pk mldsa65.PublicKey
				// CIRCL's primitive accepts trailing signature bytes. The standard
				// vector profile requires canonical component lengths; the EVM
				// precompile below independently enforces fixed offsets instead.
				nativeValid := len(sig) == mldsa65.SignatureSize && pk.UnmarshalBinary(pkBytes) == nil && mldsa65.Verify(&pk, message, context, sig)
				if nativeValid != (test.Result == "valid") {
					t.Fatalf("native verification differs from source result %q", test.Result)
				}
				input := append(append(append([]byte{}, pkBytes...), sig...), message...)
				p := &mldsa65VerifyPrecompile{}
				got, _, err := RunPrecompiledContract(p, input, p.RequiredGas(input))
				if err != nil {
					t.Fatal(err)
				}
				want := make([]byte, 32)
				if test.ExpectedForEmptyContext {
					want[31] = 1
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("fixed-empty-context precompile: got %x, want %x", got, want)
				}
			})
		}
	}
}
