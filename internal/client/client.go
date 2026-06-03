package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// ErrNoAccountID is returned by Transactions when called with an empty account
// ID. It is a sentinel so callers (and tests) can detect this specific failure
// without string matching, and so the empty argument never reaches the CLI.
var ErrNoAccountID = errors.New("no account selected")

// Runner is a function that invokes the CLI binary with the given env additions
// and arguments, returning stdout on success or an error (including stderr) on
// non-zero exit. It is exposed so tests can inject a fake runner without
// executing any real process.
type Runner func(ctx context.Context, env []string, args ...string) ([]byte, error)

// Client wraps the official @actual-app/cli binary, providing typed methods for
// each Actual Budget data domain. Credentials are passed exclusively through the
// child-process environment — they are never present in command arguments or logs.
type Client struct {
	serverURL    string
	syncID       string
	sessionToken string
	bin          string
	run          Runner
}

// New constructs a Client. The CLI binary is resolved in this order:
//  1. explicit binPath argument (non-empty string)
//  2. ACTUAL_CLI_PATH environment variable
//  3. "actual" looked up on the system PATH
//
// The runner defaults to a real exec-based implementation; override it with
// WithRunner for testing.
func New(serverURL, syncID, sessionToken, binPath string) (*Client, error) {
	bin, err := resolveBin(binPath)
	if err != nil {
		return nil, err
	}
	c := &Client{
		serverURL:    serverURL,
		syncID:       syncID,
		sessionToken: sessionToken,
		bin:          bin,
	}
	c.run = c.realRunner()
	return c, nil
}

// ResolveBin locates the official `actual` CLI binary (explicit path → ACTUAL_CLI_PATH
// → PATH), returning an actionable error if it can't be found. Exposed so other
// packages (e.g. the `exec` command) resolve the CLI the same way the client does.
func ResolveBin(explicit string) (string, error) { return resolveBin(explicit) }

// resolveBin locates the CLI binary.
func resolveBin(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if v := os.Getenv("ACTUAL_CLI_PATH"); v != "" {
		return v, nil
	}
	// Look up "actual" on PATH.
	p, err := exec.LookPath("actual")
	if err != nil {
		// Surface an actionable error rather than deferring to a cryptic
		// "exec: actual: executable file not found in $PATH" at run time.
		return "", fmt.Errorf("the official Actual CLI (`actual`) was not found on your PATH: install it with `npm i -g @actual-app/cli`, or set ACTUAL_CLI_PATH to its location")
	}
	return p, nil
}

// authEnv returns the environment additions that pass credentials to the CLI.
// The session token is intentionally only in the child-process environment —
// never in log output, command arguments, or error messages.
func (c *Client) authEnv() []string {
	return []string{
		"ACTUAL_SERVER_URL=" + c.serverURL,
		"ACTUAL_SYNC_ID=" + c.syncID,
		"ACTUAL_SESSION_TOKEN=" + c.sessionToken,
	}
}

// realRunner returns a Runner that executes the binary via exec.CommandContext,
// captures stdout, and returns a combined error containing stderr on failure.
func (c *Client) realRunner() Runner {
	bin := c.bin
	return func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		// Merge the caller-supplied env additions with the current process env.
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.Output()
		if err != nil {
			// Build a diagnostic that includes the exact command run so failures
			// are reproducible. The arguments NEVER contain the session token —
			// credentials are passed only via cmd.Env (which is never printed),
			// proven by TestSessionTokenNotInArgs. The full stderr is surfaced
			// (not truncated) so CLI-side errors are visible.
			invocation := "actual " + strings.Join(args, " ")
			// exec.ExitError carries Stderr; include the complete text.
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				stderr := strings.TrimSpace(string(ee.Stderr))
				if stderr == "" {
					stderr = "(no stderr output)"
				}
				return nil, fmt.Errorf("actual cli [%s]: %w; stderr: %s", invocation, err, stderr)
			}
			return nil, fmt.Errorf("actual cli [%s]: %w", invocation, err)
		}
		return out, nil
	}
}

// ---------------------------------------------------------------------------
// Read methods
// ---------------------------------------------------------------------------

// Accounts returns all non-closed accounts.
// CLI: actual accounts list
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	out, err := c.run(ctx, c.authEnv(), "accounts", "list")
	if err != nil {
		return nil, fmt.Errorf("client.Accounts: %w", err)
	}
	var accounts []Account
	if err := json.Unmarshal(out, &accounts); err != nil {
		return nil, fmt.Errorf("client.Accounts: parse JSON: %w", err)
	}
	return accounts, nil
}

// The official `actual transactions list` REQUIRES both --start AND --end (they
// are not optional, despite what --help suggests). These far/near-bound dates
// effectively mean "all transactions". Date-range filtering is a future UI feature.
const (
	allTransactionsStart = "1970-01-01"
	allTransactionsEnd   = "2999-12-31"
)

// Transactions returns all transactions for the given account ID.
// CLI: actual transactions list --account <accountID> --start <date>
func (c *Client) Transactions(ctx context.Context, accountID string) ([]Transaction, error) {
	// Never invoke the CLI with an empty --account: the official CLI exits
	// non-zero, producing an undiagnosable failure. Fail fast with a sentinel
	// the UI can recognise and turn into a friendly message instead.
	if strings.TrimSpace(accountID) == "" {
		return nil, fmt.Errorf("client.Transactions: %w", ErrNoAccountID)
	}
	out, err := c.run(ctx, c.authEnv(), "transactions", "list", "--account", accountID, "--start", allTransactionsStart, "--end", allTransactionsEnd)
	if err != nil {
		return nil, fmt.Errorf("client.Transactions: %w", err)
	}
	var txs []Transaction
	if err := json.Unmarshal(out, &txs); err != nil {
		return nil, fmt.Errorf("client.Transactions: parse JSON: %w", err)
	}
	return txs, nil
}

// BudgetMonth returns budget data for the given YYYY-MM month.
// CLI: actual budgets month <month>
func (c *Client) BudgetMonth(ctx context.Context, month string) (BudgetMonth, error) {
	out, err := c.run(ctx, c.authEnv(), "budgets", "month", month)
	if err != nil {
		return BudgetMonth{}, fmt.Errorf("client.BudgetMonth: %w", err)
	}
	var bm BudgetMonth
	if err := json.Unmarshal(out, &bm); err != nil {
		return BudgetMonth{}, fmt.Errorf("client.BudgetMonth: parse JSON: %w", err)
	}
	return bm, nil
}

// Categories returns all spending categories.
// CLI: actual categories list
func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	out, err := c.run(ctx, c.authEnv(), "categories", "list")
	if err != nil {
		return nil, fmt.Errorf("client.Categories: %w", err)
	}
	var cats []Category
	if err := json.Unmarshal(out, &cats); err != nil {
		return nil, fmt.Errorf("client.Categories: parse JSON: %w", err)
	}
	return cats, nil
}

// Payees returns all payees.
// CLI: actual payees list
func (c *Client) Payees(ctx context.Context) ([]Payee, error) {
	out, err := c.run(ctx, c.authEnv(), "payees", "list")
	if err != nil {
		return nil, fmt.Errorf("client.Payees: %w", err)
	}
	var payees []Payee
	if err := json.Unmarshal(out, &payees); err != nil {
		return nil, fmt.Errorf("client.Payees: parse JSON: %w", err)
	}
	return payees, nil
}

// ---------------------------------------------------------------------------
// Write methods
// ---------------------------------------------------------------------------

// AddTransaction adds a single transaction to the given account.
// The transaction is marshaled as a JSON array (as required by the CLI).
// The account field in the tx is set to accountID before marshaling to keep
// the payload consistent even if the caller left it empty.
// CLI: actual transactions add --account <accountID> --data <json-array>
func (c *Client) AddTransaction(ctx context.Context, accountID string, tx Transaction) error {
	if strings.TrimSpace(accountID) == "" {
		return fmt.Errorf("client.AddTransaction: %w", ErrNoAccountID)
	}
	// Ensure the account field in the payload matches the target account.
	tx.Account = accountID
	data, err := json.Marshal([]Transaction{tx})
	if err != nil {
		return fmt.Errorf("client.AddTransaction: marshal: %w", err)
	}
	_, err = c.run(ctx, c.authEnv(), "transactions", "add", "--account", accountID, "--data", string(data))
	if err != nil {
		return fmt.Errorf("client.AddTransaction: %w", err)
	}
	return nil
}

// UpdateTransaction updates fields on an existing transaction by its ID.
// fields is a map of field names to arbitrary values (e.g. {"category": "<id>"}
// or {"cleared": true}). Values keep their JSON type — a bool serializes as a
// JSON bool, a string as a JSON string — so the CLI receives e.g. {"cleared":true}
// rather than {"cleared":"true"}.
// CLI: actual transactions update <txID> --data <json-object>
func (c *Client) UpdateTransaction(ctx context.Context, txID string, fields map[string]any) error {
	data, err := json.Marshal(fields)
	if err != nil {
		return fmt.Errorf("client.UpdateTransaction: marshal: %w", err)
	}
	_, err = c.run(ctx, c.authEnv(), "transactions", "update", txID, "--data", string(data))
	if err != nil {
		return fmt.Errorf("client.UpdateTransaction: %w", err)
	}
	return nil
}

// DeleteTransaction deletes a transaction by its ID.
// CLI: actual transactions delete <txID>
func (c *Client) DeleteTransaction(ctx context.Context, txID string) error {
	_, err := c.run(ctx, c.authEnv(), "transactions", "delete", txID)
	if err != nil {
		return fmt.Errorf("client.DeleteTransaction: %w", err)
	}
	return nil
}

// SetBudgetAmount sets the budgeted amount (in integer minor units / cents) for
// a category in the given YYYY-MM month.
// CLI: actual budgets set-amount --month <month> --category <id> --amount <cents>
func (c *Client) SetBudgetAmount(ctx context.Context, month, categoryID string, amountCents int64) error {
	_, err := c.run(ctx, c.authEnv(),
		"budgets", "set-amount",
		"--month", month,
		"--category", categoryID,
		"--amount", strconv.FormatInt(amountCents, 10),
	)
	if err != nil {
		return fmt.Errorf("client.SetBudgetAmount: %w", err)
	}
	return nil
}

// SetBudgetCarryover toggles the carryover (rollover) flag for a category in the
// given YYYY-MM month.
// CLI: actual budgets set-carryover --month <month> --category <id> --flag <true|false>
func (c *Client) SetBudgetCarryover(ctx context.Context, month, categoryID string, flag bool) error {
	_, err := c.run(ctx, c.authEnv(),
		"budgets", "set-carryover",
		"--month", month,
		"--category", categoryID,
		"--flag", strconv.FormatBool(flag),
	)
	if err != nil {
		return fmt.Errorf("client.SetBudgetCarryover: %w", err)
	}
	return nil
}

// Schedules returns all schedules. This is read-only; the CLI may return an
// empty array when no schedules are defined.
// CLI: actual schedules list
func (c *Client) Schedules(ctx context.Context) ([]Schedule, error) {
	out, err := c.run(ctx, c.authEnv(), "schedules", "list")
	if err != nil {
		return nil, fmt.Errorf("client.Schedules: %w", err)
	}
	var schedules []Schedule
	if err := json.Unmarshal(out, &schedules); err != nil {
		return nil, fmt.Errorf("client.Schedules: parse JSON: %w", err)
	}
	return schedules, nil
}
