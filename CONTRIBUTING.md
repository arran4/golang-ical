# Contributing

Please review [AGENTS.md](AGENTS.md) for the repository's design philosophy, compatibility guarantees, and representation conventions before making changes.

## Linting & Formatting

Format with `gofmt` and lint using [golangci-lint](https://github.com/golangci/golangci-lint?tab=readme-ov-file#install-golangci-lint):

```shell
$ gofmt -l .
$ go vet ./...
$ golangci-lint run
```

## Tests

Make sure all tests (including `-race`) and example builds pass without regressions:

```shell
$ go test -race ./...
$ go build ./examples/... ./cmd/...
```


