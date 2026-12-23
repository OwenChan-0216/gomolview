# AGENTS.md

GoMolView is a pure Go molecular, crystal, and polymer viewer. Release builds must use `CGO_ENABLED=0`; do not use WebView, JavaScript, or bundled native libraries. The reusable core must work without MyGo.

## Architecture

- `chem`: domain model and bounded parsers; no viewer, rendering, or UI dependencies.
- `viewer`: UI-independent session, camera, selection, picking, and synchronous rendering.
- `internal/scene`, `internal/raster`: replaceable implementation details, not stable public APIs.
- `mygoview`: MyGo component adapter. `cmd/gomolview` may also use MyGo for window lifecycle.
- Import restrictions, forbidden APIs, formatting, and Go checks are defined in `.golangci.yml` and must stay green.

## Required verification

Run from the repository root with the locked Go toolchain:

```sh
go tool golangci-lint config verify
CGO_ENABLED=1 go tool golangci-lint run ./...
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go build -tags=mygo_nowebview -mod=readonly ./...
CGO_ENABLED=1 go list -f '{{if .CgoFiles}}{{.ImportPath}}{{end}}' ./...
```

The `go list` command must produce no output. It complements depguard because files containing `import "C"` are excluded when CGO is disabled. Audit new third-party dependencies separately for cgo, FFI/dlopen, native libraries, licenses, and maintenance status.

After concurrency changes, also run on a machine with a C compiler:

```sh
CGO_ENABLED=1 go test -race ./...
```

Do not run performance benchmarks with `-race`. Report benchmark hardware, physical pixel dimensions, atom/bond/instance counts, and allocation changes.

## Non-lintable invariants

- Keep source structures immutable when deriving symmetry copies, supercells, or render snapshots. Preserve source-site, base-cell, and occurrence identity, including periodic shifts.
- Distinguish file-provided bonds from inferred bonds; do not present inferred connectivity or bond orders as certain chemistry.
- Treat published snapshots as read-only. Honor `context.Context` cancellation and discard stale results.
- MyGo elements, signals, and `Bitmap.Update` belong to the main thread. Follow the bitmap pixel ownership contract; do not reuse pixels while MyGo still borrows them.

## Change discipline

- Do not weaken `.golangci.yml`, CI, tests, resource limits, or golden-image tolerances to make a task pass.
- Every `//nolint` needs a specific linter and an inline reason; explain the exception in the delivery summary.
- Ask before adding third-party dependencies or changing public API contracts. Keep Scene/IR internal and evolvable.
- Add regression coverage for bug fixes. Never update golden files automatically; review visual diffs explicitly.
- Prefer executable checks over more documentation. Do not create nested AGENTS.md files for rules already enforced by tooling.
