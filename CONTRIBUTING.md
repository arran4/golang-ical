# Contributing

## Design philosophy

Respect the existing implementation and its consumers before changing APIs or defaults. Improve RFC compliance without silently breaking established behaviour; prefer additive, composable options when a change could affect existing applications.

Keep strings, slices and maps as the authoritative calendar representation. Typed helpers should interpret on demand without mutating stored content. Preserve unknown content and meaningful round trips; do not promise byte-for-byte equivalence where folding, parameter order or equivalent escapes can change.

Prefer simple, idiomatic Go and reuse existing helpers, switches, fallback handlers and option mechanisms. Investigate related issues, pull requests and downstream usage before introducing new APIs or changing defaults. Explain compatibility trade-offs and irreversible transformations in the PR, and test parsing and serialization together.

See [AGENTS.md](AGENTS.md) for detailed implementation guidance, including requirements for agent-assisted contributions.

## Linting & Formatting

Format with `gofmt` and lint using [golangci-lint](https://github.com/golangci/golangci-lint?tab=readme-ov-file#install-golangci-lint):

```shell
$ gofmt -l .
$ go vet ./...
$ golangci-lint run
```

## Tests

Place tests alongside the implementation (`calendar.go` / `calendar_test.go`, for example). Use separate files when a distinct external test package, fuzzing, benchmarks, or a similarly concrete reason warrants it. Put reusable complete calendar fixtures in `testdata/` and use the existing embedded test data where appropriate; keep small focused inputs inline. Preserve regression coverage when reorganizing tests.

Make sure all tests (including `-race`) and example builds pass without regressions:

```shell
$ go test -race ./...
$ go build ./examples/... ./cmd/...
```
