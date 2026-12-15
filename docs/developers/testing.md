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


## Flaky (spuriously erroring) tests

Especially when run in CI environments, some tests can be expected to fail more-or-less randomly.


