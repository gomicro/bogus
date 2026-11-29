# Agent Instructions

<Overview>
Bogus is a Go library for testing HTTP clients against configurable local
servers and inspecting their recorded requests.
</Overview>

<TechStack>

- Use latest Go; see `go.mod` for the module directive and CI for its toolchain.
- Tests use `testify/assert`; CI runs `golangci-lint`.

</TechStack>

<BuildValidate>

```sh
go fmt ./...
```

```sh
go vet ./...
```

```sh
go build ./...
```

```sh
go test ./...
```

```sh
go test -race ./...
```

```sh
golangci-lint run ./...
```

</BuildValidate>

<RepositoryLayout>

- `bogus.go`: server lifecycle, path routing, and request records.
- `paths/`: endpoint matching and response configuration.
- `*_test.go`: package tests and API examples.
- `forge.yaml`: local development tasks.
- `.github/workflows/`: lint and test workflow.

</RepositoryLayout>

<ArchitectureNotes>

- `New` starts an HTTP `httptest.Server`; `Close` releases it.
- The server records requests before routing; failed body reads return 400 without a record.
- Unknown paths return 404; all attempted requests count as hits.
- A path requires an explicitly configured method and matching query parameters;
  unmatched requests return 403.
- Server and path state are synchronized; setters and `HitRecords` copy mutable data.
- Callers must not mutate setter inputs during the setter call.

</ArchitectureNotes>

<KeyConventions>

- Close each server created in tests.
- Use independent parallel tests; do not share a server across parallel tests.
- Preserve request recording and per-path response behavior when changing routing.
- Configure allowed methods explicitly when adding a path.
- Use `Path.Hits()` instead of accessing the former hit-count field.
- Do not copy a `Bogus` or `Path` after first use.
- Regenerate dependencies with Go tooling; do not edit `vendor/` directly.

</KeyConventions>

<Maintenance>
Keep this file accurate and useful as the repository evolves. When changes or
conversations establish confirmed, durable repository-wide facts or conventions,
update this file and remove stale guidance. Follow the agreed change scope and
approval workflow.
</Maintenance>
