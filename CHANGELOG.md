# Changelog

All notable changes to `actual-tui` are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).
Versioning follows [Semantic Versioning](https://semver.org/).

---

## [v0.1.0] — 2026-06-03

Initial release.

### Added

- **Login** (`actual-tui login --server <url>`) — authenticates to any self-hosted Actual Budget server using OpenID/Google (browser loopback flow, no password) or password. Auto-detects the method supported by the server.
- **Session management** — `actual-tui whoami` shows the current server, budget sync ID, and login status. `actual-tui logout` removes the stored token.
- **Secure token storage** — tokens are stored in the OS keyring (macOS Keychain, Linux Secret Service) and fall back to a `0600` file; they are never logged or printed.
- **Full-screen TUI** — bare `actual-tui` launches a k9s-style tview UI with accounts, transactions, and budget views; keyboard navigation with `/` search, month navigation, and `?` help.
- **Official CLI bridge** — data operations delegate to the official `@actual-app/cli` (`actual` command); resolved via `ACTUAL_CLI_PATH` → `actual` on PATH.
- **Version flag** — `actual-tui --version` and `actual-tui version` print the installed module version and Go runtime version.
