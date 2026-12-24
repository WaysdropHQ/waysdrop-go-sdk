# The contract the `courier` package is made from

`courier/` is a copy of the Courier API contract of `waysdrop-api-spec`: the OpenAPI file, the webhook schemas and the webhook examples. `courier/SOURCE.json` says which commit.

- `courier/generated_*.go` are made from it. Never edit them by hand.
- `contract/generate` has a test that fails when they are out of date.
- `courier/conformance_test.go` calls every method and checks what arrives against the contract.

When the contract changes, one command copies it from a checkout and writes the Go files again:

```bash
go run ./contract/generate -spec ../waysdrop-api-spec -ref origin/v2
go run ./contract/generate   # only write the Go files again
```

`-ref` is the commit or branch of that checkout to read (default `HEAD`). The files are read from git, so the checkout's own files are not touched. Then run the tests. A new operation gets its method by itself; a schema shape the generator does not know is an error.

`internal/contract` reads the YAML and checks values against its schemas, so no extra module is needed.
