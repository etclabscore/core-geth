# Testing

## Lint

- `make lint` runs the module-standard linter config. Under the hood, this uses `golangci-lint` and its configuration at `/.golangci.yml`.

## Run tests

The `Makefile` at the root of the project includes many commands that can be useful for testing.

!!! note "`make` is not required"
    Please keep in mind that while you _can_ use `make` to run tests, you don't have to.
    You can also use plain old `go test` (and `go build`) as you would in any Go project.


- `make test` runs all package tests which are, for the most part, _shared with go-ethereum_.
- `make test-coregeth` runs a suite of tests that are specific to CoreGeth.


## Consensus fixtures

The integration tests of the `tests` package run two batteries of fixtures.

- [ethereum/tests](https://github.com/ethereum/tests) (the `tests/testdata` submodule, with its `LegacyTests`)
  and the fixtures of [ethereum/execution-specs](https://github.com/ethereum/execution-specs) (`tests/spec-tests`):
  `TestState`, `TestLegacyState`, `TestBlockchain`, `TestTransaction`, `TestDifficulty`, `TestRLP` and `TestExecutionSpec*`.
- The fixtures of the [Ethereum Classic execution specifications](https://github.com/classix-dev/ethereum-classic-execution-specs)
  (ECES), `tests/eces-tests`: state, blockchain and transaction tests for every Ethereum Classic fork from Frontier
  to Spiral and for the transition between each pair of consecutive forks, and difficulty tests for the blocks of
  each fork on Ethereum Classic mainnet. They run in the subtest `ECES` of `TestExecutionSpecState`,
  `TestExecutionSpecBlocktests`, `TestExecutionSpecTransaction` and `TestDifficulty`.

Both fixture releases are pinned in `build/checksums.txt` (`spec-tests` and `eces-tests`, each with its URL and
SHA-256). `go run build/ci.go fixtures` downloads, verifies and extracts them into `tests/spec-tests` and
`tests/eces-tests` without running any test; `go run build/ci.go test` does the same before it runs the tests. The
download goes to `build/cache` (`-cachedir`); a file there with the right name and checksum is used without network
access: `build/cache/fixtures.tar.gz` for the spec-tests fixtures and `build/cache/eces-tests/fixtures.tar.gz` for the
ECES ones.

`make fixtures` runs that command, and `make test-eces`, `make test-evmc` and the `make test-coregeth-*` targets that
run `./tests` depend on it, so they always run with the pinned fixtures. Plain `go test ./tests` does not download
anything: without the fixtures, their subtests are skipped.

`make test-eces` runs only the ECES fixtures. To run them from a local tarball instead of the pinned release, extract
it into an empty `tests/eces-tests`, so that `tests/eces-tests/fixtures/state_tests` exists, and run `go test`
directly (`make test-eces` would extract the pinned release over it):

    rm -rf tests/eces-tests && mkdir -p tests/eces-tests && tar -xzf <tarball> -C tests/eces-tests
    go test -count=1 -run '^(TestExecutionSpecState|TestExecutionSpecBlocktests|TestExecutionSpecTransaction|TestDifficulty)$/^ECES$' ./tests

The configurations of the ECES networks are derived from `params.ClassicChainConfig` (`tests/init_etc.go`) and
registered in `tests.Forks` as `ETC_<network>`.

## Flaky (spuriously erroring) tests

Especially when run in CI environments, some tests can be expected to fail more-or-less randomly.


