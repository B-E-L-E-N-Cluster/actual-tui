# Contributing to actual-tui

## Development setup

**Prerequisites:** Go 1.25+, Node.js, `@actual-app/cli` installed globally.

```sh
git clone https://github.com/B-E-L-E-N-Cluster/actual-tui.git
cd actual-tui
go build ./...          # verify it compiles
go test ./...           # run all tests
go vet ./...            # run static analysis
```

Or use the Makefile targets:

```sh
make build    # build ./actual-tui binary
make test     # run all tests
make vet      # run go vet
make fmt      # run gofmt
make run      # go run ./cmd/actual-tui (no build step)
```

## Code layout

```
cmd/actual-tui/   — main package (entry point + version flag)
internal/
  auth/           — OpenID and password login flows
  cli/            — Cobra command tree (login, logout, whoami, TUI launcher)
  client/         — Actual server REST client
  config/         — saved context (server URL + budget sync ID)
  token/          — OS keyring / file token store
  tui/            — full-screen tview UI
```

Do not add production logic to `cmd/actual-tui/main.go` — it should remain a thin entry point.

## Versioning and releases

This project follows [Semantic Versioning](https://semver.org/): `vMAJOR.MINOR.PATCH`.

- Bug fixes → PATCH bump.
- Backwards-compatible new features → MINOR bump.
- Breaking changes → MAJOR bump.

### Cutting a release

1. Ensure all changes are committed and the working tree is clean.
2. Update `CHANGELOG.md` with the new version section.
3. Commit: `git commit -m "chore(release): vX.Y.Z"`.
4. Use the Makefile target:
   ```sh
   make release VERSION=vX.Y.Z
   ```
   This tags the commit (`git tag -a vX.Y.Z`) and pushes the tag to origin.
5. The tagged release is then installable via:
   ```sh
   go install github.com/B-E-L-E-N-Cluster/actual-tui/cmd/actual-tui@vX.Y.Z
   ```

Tags must be of the form `vX.Y.Z` (no `rc` or pre-release suffixes for now).
