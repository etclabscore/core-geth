# Elysium ML-DSA-65 shared conformance fixtures

These fixtures are shared byte-for-byte with the Core-Geth draft PR #708. The
precompile profile is pure ML-DSA-65, a fixed empty context, a 1952-byte public key,
a 3309-byte signature, and an arbitrary-length message (including empty).

## Wycheproof

`mldsa65_wycheproof_full.json` contains all 210 cases from
[C2SP/wycheproof@c0cfeee0654850a5f407628a00381e6e685227cd](https://github.com/C2SP/wycheproof/blob/c0cfeee0654850a5f407628a00381e6e685227cd/testvectors_v1/mldsa_65_verify_test.json).
The original file SHA-256 is
`1ca235f61928421a173a171780beb00264ae9155dc33c52a11e1766cc7979034`.
The shared extracted file SHA-256 is `f33ff89ff03d3517f2330b0d23aae565bedab895a89e54ebea9bb9d723f5f6a8`.

Public keys, signatures, messages, contexts, source results, case IDs, comments
and flags are unchanged; group public keys are repeated per case. Of 210 cases,
203 have an empty context (77 valid, 126 invalid). Cases 3 and 4 are valid under
non-empty contexts of 7 and 255 bytes; cases 5 and 153–156 have invalid 256-byte
contexts. `expectedForEmptyContext` is a separate, explicit precompile-profile
expectation: cases 3 and 4 become context-mismatch negatives. The original `result`
continues to describe the original source context.

Each client tests the source contexts through its native library with canonical
component-length checks, then tests the fixed-offset precompile independently.
This distinction matters: raw Bouncy Castle accepts some wrong-length public-key
encodings, and CIRCL 1.6.1 accepts a trailing signature byte (cases 7 and 157).
The precompile always slices key bytes 0–1951 and signature bytes 1952–5260; all
remaining bytes are the message. Neither an extra component byte nor a source
context can be silently passed through to the precompile's verifier.

Wycheproof is distributed under the Apache License 2.0; source and authorship
remain attributed to C2SP/Wycheproof and the per-case source metadata.

## NIST ACVP

`mldsa65_nist_acvp.json` is an unchanged copy of the two cases already published
in Core-Geth PR #708, SHA-256 `15ca8f7c710ce1f986ed13761a4f8f1461b9583829b278b9a80df0e85d6a3b47`.
It includes the empty-context valid sigGen case 44 and invalid sigVer case 39.

`mldsa65_nist_sigver.json` contains all 15 ML-DSA-65 external-interface, pure
sigVer cases from NIST ACVP-Server at
[`975de31eb83d87039ec88934fdc47d8c312b892d`](https://github.com/usnistgov/ACVP-Server/tree/975de31eb83d87039ec88934fdc47d8c312b892d/gen-val/json-files/ML-DSA-sigVer-FIPS204).
Source prompt SHA-256:
`e2cba4589389756fa0bea1a7e6837138bf0a81f9d14234c9ee8f6d33caa1654e`.
Source expected-results SHA-256:
`e1d84ef1b2f35196278ab0b0ed6a46ec62cc03d2dfa92c564199e1999bfb8ea6`.
Shared extracted file SHA-256: `df6cb7a60e2970973f77032980c62af5e8f329693f64841279b9326dfd5adae4`.

Contexts and source results are preserved. Only case 39 has an empty context,
and it is invalid; the remaining cases additionally exercise rejection under
the precompile's empty-context profile. These are not all NIST parameter sets,
prehash profiles or internal interfaces. Those profiles cannot be claimed as
precompile conformance for an ABI that does not expose them.

Passing these cases establishes the tested cross-client accept/reject agreement.
It does not finalize EIP-8355's address or gas, schedule a public fork, or replace
independent cryptographic review and gas benchmarking.
