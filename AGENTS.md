# Niptuck

A developer points at a page element in Chrome. The agent session that claimed the page makes the
tweak through the shared MCP server. See [the design](docs/design.md) and [glossary](GLOSSARY.md).

## Keep development isolated

Never run `make install` from a task or test. It stops the developer's live bridge. Never test
against that bridge or its sessions. For local plugin tests, run `make build` and set
`NIPTUCK_BIN` to the absolute path of `dist/niptuck`, `NIPTUCK_PORT` to a free port other than
47391 and `NIPTUCK_STATE_DIR` to a fresh temporary directory. `make demo` does all of this for an
interactive agent on a fixture app.
See [local setup](README.md#an-isolated-development-bridge).

## Before pushing

- Go: `go test -race ./...`, `go vet ./...`, `gofmt -l .` (expect no output from gofmt).
- JavaScript: `npm ci`, `npm test`, `npm run check:consistency`. Only the release workflow
  changes the shared version.
- Browser: `npm run e2e`. See [E2E setup and conventions](test/e2e/AGENTS.md) for dependencies,
  fixture changes and test helpers.
- Claude Code: `claude plugin validate plugins/niptuck` and `claude plugin validate .`.
  Load a local plugin with `claude --plugin-dir plugins/niptuck` using the isolation settings above.

## Task references

- [Bridge contract](schema/README.md). For timing tests use `bridge.Options.Clock` in Go or
  `sandbox.extra` in CLI tests (test settings in `internal/cli/bridge.go`).
- Codaset is the only tracker: cards such as `NIPT-12`, through the `codaset` CLI. Before you read,
  create, claim or close one, or name one in a commit or pull request, read
  [the tracker commands](docs/agents/issue-tracker.md). Merging a pull request doesn't close its
  card: close each one it names. Statuses and types stand in for
  [triage labels](docs/agents/triage-labels.md).
- [Domain terminology and decisions](docs/agents/domain.md).
