# actual-tui

`actual-tui` is a full-screen, k9s-style TUI and session manager for [Actual Budget](https://actualbudget.com). It handles authentication directly — supporting OpenID/Google (no password required) or password login — against any self-hosted Actual Budget server. Data operations (accounts, transactions, budget views) are delegated to the official [`@actual-app/cli`](https://github.com/actualbudget/actual) (`actual` command).

## Prerequisites

- **Go 1.25+** — required to build or install from source.
- **Node.js + the official Actual CLI** — install once:
  ```sh
  npm install -g @actual-app/cli
  ```
  The `actual` command must be on your PATH, or set `ACTUAL_CLI_PATH` to its full path.

## Install

### Quick install (recommended)

```sh
curl -fsSL https://raw.githubusercontent.com/B-E-L-E-N-Cluster/actual-tui/main/install.sh | sh
```

Downloads the prebuilt binary for your OS/arch from the latest [release](https://github.com/B-E-L-E-N-Cluster/actual-tui/releases), installs it onto your PATH, and reminds you if the official `@actual-app/cli` is missing. **No Go toolchain required.** Pin a version with `ACTUAL_TUI_VERSION=vX.Y.Z`.

### Via `go install`

```sh
go install github.com/B-E-L-E-N-Cluster/actual-tui/cmd/actual-tui@latest
```

### Build from source

```sh
git clone https://github.com/B-E-L-E-N-Cluster/actual-tui.git
cd actual-tui
make build          # produces ./actual-tui
# or
make install        # go install to $GOPATH/bin
```

## Quickstart

1. **Log in** to your Actual Budget server:
   ```sh
   actual-tui login --server https://your-actual-server
   ```
   If the server has OpenID/Google enabled, a browser window opens automatically. Otherwise you are prompted for a password.

   To specify a budget at login time, pass `--budget <syncId>` or set `ACTUAL_SYNC_ID`:
   ```sh
   actual-tui login --server https://your-actual-server --budget abc-123-def
   ```

2. **Launch the TUI:**
   ```sh
   actual-tui
   ```

3. **Check your session:**
   ```sh
   actual-tui whoami
   actual-tui logout
   ```

## TUI key bindings

| Key | Action |
|-----|--------|
| `a` | Accounts view |
| `t` | Transactions view |
| `b` | Budget view |
| `/` | Search |
| `c` | Categorize selected item |
| `n` | New (account / transaction) |
| `[` | Previous month |
| `]` | Next month |
| `?` | Help |
| `q` | Quit |

## Configuration and environment variables

These environment variables mirror the official `@actual-app/cli` naming:

| Variable | Description |
|----------|-------------|
| `ACTUAL_SERVER_URL` | Default server URL (avoids `--server` flag on every command) |
| `ACTUAL_SYNC_ID` | Default budget sync ID |
| `ACTUAL_E2E_PASSWORD` | End-to-end encryption password for the budget file |
| `ACTUAL_CLI_PATH` | Full path to the `actual` CLI binary (if not on PATH) |

Example `.env` (or shell export):
```sh
export ACTUAL_SERVER_URL=https://budget.example.com
export ACTUAL_SYNC_ID=abc-123-def
```

## Troubleshooting

**"official CLI not found" / `actual` command not found**

Install the official CLI:
```sh
npm install -g @actual-app/cli
```
Or set the explicit path:
```sh
export ACTUAL_CLI_PATH=/path/to/node_modules/.bin/actual
```

**OpenID browser window does not open**

Copy the URL printed to the terminal and open it manually.

## Version

```sh
actual-tui --version
# or
actual-tui version
```
