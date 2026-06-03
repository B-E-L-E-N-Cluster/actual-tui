package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// newTestClient builds a Client with known credentials and a fake runner.
// Uses white-box access to the unexported run field (package client tests).
func newTestClient(t *testing.T, runner Runner) *Client {
	t.Helper()
	c, err := New("https://actual.example.com", "sync-id-123", "tok-secret", "actual-fake")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c.run = runner
	return c
}

// assertAuthEnv checks that the expected ACTUAL_* vars are present in env.
func assertAuthEnv(t *testing.T, env []string) {
	t.Helper()
	want := map[string]string{
		"ACTUAL_SERVER_URL":    "https://actual.example.com",
		"ACTUAL_SYNC_ID":       "sync-id-123",
		"ACTUAL_SESSION_TOKEN": "tok-secret",
	}
	got := make(map[string]string, len(env))
	for _, kv := range env {
		idx := strings.IndexByte(kv, '=')
		if idx < 0 {
			continue
		}
		got[kv[:idx]] = kv[idx+1:]
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("env %s = %q, want %q", k, got[k], v)
		}
	}
}

// assertArgs checks that the args slice equals the expected slice exactly.
func assertArgs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("args length: got %d (%v), want %d (%v)", len(got), got, len(want), want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("args[%d]: got %q, want %q", i, got[i], want[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

func TestAccounts_ParsesJSON(t *testing.T) {
	const cannedJSON = `[
		{"id":"acc-1","name":"Checking","offbudget":false,"closed":false,"balance":150000},
		{"id":"acc-2","name":"Savings","offbudget":true,"closed":false,"balance":300000}
	]`

	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		assertArgs(t, args, []string{"accounts", "list"})
		return []byte(cannedJSON), nil
	}

	c := newTestClient(t, runner)
	accounts, err := c.Accounts(context.Background())
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if len(accounts) != 2 {
		t.Fatalf("got %d accounts, want 2", len(accounts))
	}
	if accounts[0].ID != "acc-1" || accounts[0].Name != "Checking" || accounts[0].Balance != 150000 {
		t.Errorf("accounts[0] = %+v", accounts[0])
	}
	if accounts[1].OffBudget != true {
		t.Errorf("accounts[1].OffBudget should be true")
	}
}

func TestAccounts_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("connection refused")
	}
	c := newTestClient(t, runner)
	_, err := c.Accounts(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("error %q does not contain 'connection refused'", err.Error())
	}
}

// ---------------------------------------------------------------------------
// Transactions
// ---------------------------------------------------------------------------

func TestTransactions_ParsesJSON(t *testing.T) {
	const cannedJSON = `[
		{"id":"tx-1","account":"acc-1","date":"2024-01-15","amount":-5000,"payee":"p-1","payee_name":"Supermarket","category":"cat-1","notes":"groceries","cleared":true},
		{"id":"tx-2","account":"acc-1","date":"2024-01-20","amount":200000}
	]`

	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		assertArgs(t, args, []string{"transactions", "list", "--account", "acc-1", "--start", "1970-01-01", "--end", "2999-12-31"})
		return []byte(cannedJSON), nil
	}

	c := newTestClient(t, runner)
	txs, err := c.Transactions(context.Background(), "acc-1")
	if err != nil {
		t.Fatalf("Transactions: %v", err)
	}
	if len(txs) != 2 {
		t.Fatalf("got %d transactions, want 2", len(txs))
	}
	// payee_name is not surfaced in the struct (it's resolved via the payee map in the TUI).
	// Assert on payee ID and amount instead.
	if txs[0].ID != "tx-1" || txs[0].Amount != -5000 || txs[0].Payee != "p-1" {
		t.Errorf("txs[0] = %+v", txs[0])
	}
	if !txs[0].Cleared {
		t.Errorf("txs[0].Cleared should be true")
	}
}

func TestTransactions_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("exit status 1")
	}
	c := newTestClient(t, runner)
	_, err := c.Transactions(context.Background(), "acc-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// BudgetMonth
// ---------------------------------------------------------------------------

func TestBudgetMonth_ParsesJSON(t *testing.T) {
	const cannedJSON = `{
		"month": "2024-01",
		"categoryGroups": [
			{
				"id": "grp-1",
				"name": "Housing",
				"categories": [
					{"id":"cat-1","name":"Rent","budgeted":100000,"spent":-100000,"balance":0},
					{"id":"cat-2","name":"Utilities","budgeted":20000,"spent":-15000,"balance":5000}
				]
			},
			{
				"id": "grp-2",
				"name": "Food",
				"categories": [
					{"id":"cat-3","name":"Groceries","budgeted":30000,"spent":-28000,"balance":2000}
				]
			}
		]
	}`

	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		assertArgs(t, args, []string{"budgets", "month", "2024-01"})
		return []byte(cannedJSON), nil
	}

	c := newTestClient(t, runner)
	bm, err := c.BudgetMonth(context.Background(), "2024-01")
	if err != nil {
		t.Fatalf("BudgetMonth: %v", err)
	}
	if bm.Month != "2024-01" {
		t.Errorf("Month = %q, want 2024-01", bm.Month)
	}
	if len(bm.CategoryGroups) != 2 {
		t.Fatalf("got %d category groups, want 2", len(bm.CategoryGroups))
	}
	grp := bm.CategoryGroups[0]
	if grp.ID != "grp-1" || grp.Name != "Housing" {
		t.Errorf("CategoryGroups[0] = %+v", grp)
	}
	if len(grp.Categories) != 2 {
		t.Fatalf("got %d categories in group 0, want 2", len(grp.Categories))
	}
	cat := grp.Categories[0]
	if cat.Name != "Rent" || cat.Budgeted != 100000 || cat.Spent != -100000 || cat.Balance != 0 {
		t.Errorf("Categories[0] = %+v", cat)
	}
}

func TestBudgetMonth_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("budget not found")
	}
	c := newTestClient(t, runner)
	_, err := c.BudgetMonth(context.Background(), "2024-01")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

func TestCategories_ParsesJSON(t *testing.T) {
	const cannedJSON = `[
		{"id":"cat-1","name":"Rent","group_id":"grp-1","is_income":false},
		{"id":"cat-income","name":"Salary","group_id":"grp-income","is_income":true}
	]`

	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		assertArgs(t, args, []string{"categories", "list"})
		return []byte(cannedJSON), nil
	}

	c := newTestClient(t, runner)
	cats, err := c.Categories(context.Background())
	if err != nil {
		t.Fatalf("Categories: %v", err)
	}
	if len(cats) != 2 {
		t.Fatalf("got %d categories, want 2", len(cats))
	}
	if cats[1].IsIncome != true || cats[1].Name != "Salary" {
		t.Errorf("cats[1] = %+v", cats[1])
	}
}

// ---------------------------------------------------------------------------
// Payees
// ---------------------------------------------------------------------------

func TestPayees_ParsesJSON(t *testing.T) {
	const cannedJSON = `[
		{"id":"p-1","name":"Supermarket"},
		{"id":"p-2","name":"Electric Company"}
	]`

	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		assertArgs(t, args, []string{"payees", "list"})
		return []byte(cannedJSON), nil
	}

	c := newTestClient(t, runner)
	payees, err := c.Payees(context.Background())
	if err != nil {
		t.Fatalf("Payees: %v", err)
	}
	if len(payees) != 2 {
		t.Fatalf("got %d payees, want 2", len(payees))
	}
	if payees[0].ID != "p-1" || payees[0].Name != "Supermarket" {
		t.Errorf("payees[0] = %+v", payees[0])
	}
}

// ---------------------------------------------------------------------------
// AddTransaction
// ---------------------------------------------------------------------------

func TestAddTransaction_BuildsCorrectArgs(t *testing.T) {
	tx := Transaction{
		Date:   "2024-01-15",
		Amount: -5000,
		Payee:  "p-1",
		Notes:  "lunch",
	}

	var capturedArgs []string
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		capturedArgs = args
		return []byte(""), nil
	}

	c := newTestClient(t, runner)
	if err := c.AddTransaction(context.Background(), "acc-1", tx); err != nil {
		t.Fatalf("AddTransaction: %v", err)
	}

	// Expected: transactions add --account acc-1 --data <json>  (6 args)
	if len(capturedArgs) != 6 {
		t.Fatalf("expected 6 args, got %d: %v", len(capturedArgs), capturedArgs)
	}
	assertArgs(t, capturedArgs[:5], []string{"transactions", "add", "--account", "acc-1", "--data"})

	// The 6th arg is the JSON array payload.
	var payload []Transaction
	if err := json.Unmarshal([]byte(capturedArgs[5]), &payload); err != nil {
		t.Fatalf("payload is not valid JSON array: %v — got %q", err, capturedArgs[5])
	}
	if len(payload) != 1 {
		t.Fatalf("payload length: got %d, want 1", len(payload))
	}
	// Account must be set to the accountID passed to AddTransaction.
	if payload[0].Account != "acc-1" {
		t.Errorf("payload[0].Account = %q, want acc-1", payload[0].Account)
	}
	if payload[0].Amount != -5000 {
		t.Errorf("payload[0].Amount = %d, want -5000", payload[0].Amount)
	}
}

func TestAddTransaction_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("write failed")
	}
	c := newTestClient(t, runner)
	err := c.AddTransaction(context.Background(), "acc-1", Transaction{Date: "2024-01-01", Amount: 100})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// UpdateTransaction
// ---------------------------------------------------------------------------

func TestUpdateTransaction_BuildsCorrectArgs(t *testing.T) {
	fields := map[string]any{"category": "cat-food", "notes": "dinner"}

	var capturedArgs []string
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		capturedArgs = args
		return []byte(""), nil
	}

	c := newTestClient(t, runner)
	if err := c.UpdateTransaction(context.Background(), "tx-99", fields); err != nil {
		t.Fatalf("UpdateTransaction: %v", err)
	}

	// Expected: transactions update tx-99 --data <json>  (5 args)
	if len(capturedArgs) != 5 {
		t.Fatalf("expected 5 args, got %d: %v", len(capturedArgs), capturedArgs)
	}
	assertArgs(t, capturedArgs[:4], []string{"transactions", "update", "tx-99", "--data"})

	var payload map[string]string
	if err := json.Unmarshal([]byte(capturedArgs[4]), &payload); err != nil {
		t.Fatalf("payload not valid JSON: %v — %q", err, capturedArgs[4])
	}
	if payload["category"] != "cat-food" {
		t.Errorf("payload[category] = %q, want cat-food", payload["category"])
	}
	if payload["notes"] != "dinner" {
		t.Errorf("payload[notes] = %q, want dinner", payload["notes"])
	}
}

// TestUpdateTransaction_BoolSerializesAsJSONBool is the whole reason the field
// map became map[string]any: a Go bool must serialize as a JSON bool
// ({"cleared":true}), not a quoted string ({"cleared":"true"}). The CLI's
// reconcile/cleared flag depends on this.
func TestUpdateTransaction_BoolSerializesAsJSONBool(t *testing.T) {
	var capturedArgs []string
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		capturedArgs = args
		return []byte(""), nil
	}

	c := newTestClient(t, runner)
	if err := c.UpdateTransaction(context.Background(), "tx-7", map[string]any{"cleared": true}); err != nil {
		t.Fatalf("UpdateTransaction: %v", err)
	}
	if len(capturedArgs) != 5 {
		t.Fatalf("expected 5 args, got %d: %v", len(capturedArgs), capturedArgs)
	}
	dataJSON := capturedArgs[4]
	// The raw JSON must contain an unquoted boolean.
	if !strings.Contains(dataJSON, `"cleared":true`) {
		t.Errorf("expected JSON to contain \"cleared\":true (unquoted bool), got %q", dataJSON)
	}
	if strings.Contains(dataJSON, `"cleared":"true"`) {
		t.Errorf("cleared serialized as a quoted string, not a JSON bool: %q", dataJSON)
	}
	// And it must unmarshal back to a Go bool, not a string.
	var payload map[string]any
	if err := json.Unmarshal([]byte(dataJSON), &payload); err != nil {
		t.Fatalf("payload not valid JSON: %v — %q", err, dataJSON)
	}
	if b, ok := payload["cleared"].(bool); !ok || b != true {
		t.Errorf("payload[cleared] = %#v, want Go bool true", payload["cleared"])
	}
}

func TestUpdateTransaction_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("update failed")
	}
	c := newTestClient(t, runner)
	err := c.UpdateTransaction(context.Background(), "tx-1", map[string]any{"category": "cat-1"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// DeleteTransaction
// ---------------------------------------------------------------------------

func TestDeleteTransaction_BuildsCorrectArgs(t *testing.T) {
	var capturedArgs []string
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		capturedArgs = args
		return []byte(""), nil
	}
	c := newTestClient(t, runner)
	if err := c.DeleteTransaction(context.Background(), "tx-42"); err != nil {
		t.Fatalf("DeleteTransaction: %v", err)
	}
	assertArgs(t, capturedArgs, []string{"transactions", "delete", "tx-42"})
}

func TestDeleteTransaction_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("delete failed")
	}
	c := newTestClient(t, runner)
	if err := c.DeleteTransaction(context.Background(), "tx-1"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// SetBudgetAmount
// ---------------------------------------------------------------------------

func TestSetBudgetAmount_BuildsCorrectArgs(t *testing.T) {
	var capturedArgs []string
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		capturedArgs = args
		return []byte(""), nil
	}
	c := newTestClient(t, runner)
	// 250.00 € -> 25000 cents.
	if err := c.SetBudgetAmount(context.Background(), "2024-03", "cat-1", 25000); err != nil {
		t.Fatalf("SetBudgetAmount: %v", err)
	}
	assertArgs(t, capturedArgs, []string{"budgets", "set-amount", "--month", "2024-03", "--category", "cat-1", "--amount", "25000"})
}

func TestSetBudgetAmount_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("set-amount failed")
	}
	c := newTestClient(t, runner)
	if err := c.SetBudgetAmount(context.Background(), "2024-03", "cat-1", 100); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// SetBudgetCarryover
// ---------------------------------------------------------------------------

func TestSetBudgetCarryover_BuildsCorrectArgs(t *testing.T) {
	cases := []struct {
		flag bool
		want string
	}{
		{true, "true"},
		{false, "false"},
	}
	for _, tc := range cases {
		var capturedArgs []string
		runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
			assertAuthEnv(t, env)
			capturedArgs = args
			return []byte(""), nil
		}
		c := newTestClient(t, runner)
		if err := c.SetBudgetCarryover(context.Background(), "2024-03", "cat-9", tc.flag); err != nil {
			t.Fatalf("SetBudgetCarryover(%v): %v", tc.flag, err)
		}
		assertArgs(t, capturedArgs, []string{"budgets", "set-carryover", "--month", "2024-03", "--category", "cat-9", "--flag", tc.want})
	}
}

func TestSetBudgetCarryover_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("set-carryover failed")
	}
	c := newTestClient(t, runner)
	if err := c.SetBudgetCarryover(context.Background(), "2024-03", "cat-1", true); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Schedules (read-only; may be empty)
// ---------------------------------------------------------------------------

func TestSchedules_ParsesJSON(t *testing.T) {
	const cannedJSON = `[
		{"id":"sch-1","name":"Rent","account":"acc-1","payee":"p-1","amount":-100000,"next_date":"2024-04-01","completed":false}
	]`
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		assertAuthEnv(t, env)
		assertArgs(t, args, []string{"schedules", "list"})
		return []byte(cannedJSON), nil
	}
	c := newTestClient(t, runner)
	scheds, err := c.Schedules(context.Background())
	if err != nil {
		t.Fatalf("Schedules: %v", err)
	}
	if len(scheds) != 1 {
		t.Fatalf("got %d schedules, want 1", len(scheds))
	}
	if scheds[0].Name != "Rent" || scheds[0].Amount != -100000 || scheds[0].NextDate != "2024-04-01" {
		t.Errorf("scheds[0] = %+v", scheds[0])
	}
}

func TestSchedules_EmptyArray(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return []byte(`[]`), nil
	}
	c := newTestClient(t, runner)
	scheds, err := c.Schedules(context.Background())
	if err != nil {
		t.Fatalf("Schedules on empty: %v", err)
	}
	if len(scheds) != 0 {
		t.Fatalf("expected 0 schedules, got %d", len(scheds))
	}
}

func TestSchedules_RunnerError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return nil, errors.New("schedules failed")
	}
	c := newTestClient(t, runner)
	if _, err := c.Schedules(context.Background()); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Security: session token never in args
// ---------------------------------------------------------------------------

func TestSessionTokenNotInArgs(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		for _, a := range args {
			if strings.Contains(a, "tok-secret") {
				t.Errorf("session token found in CLI args: %v", args)
			}
		}
		return []byte(`[]`), nil
	}
	c := newTestClient(t, runner)
	_, _ = c.Accounts(context.Background())
}

// ---------------------------------------------------------------------------
// Empty account ID never reaches the CLI (the confirmed bug, client boundary)
// ---------------------------------------------------------------------------

// TestTransactions_EmptyAccountID is the airtight proof that an empty account
// ID never reaches the runner: the runner fails the test if it is ever invoked.
func TestTransactions_EmptyAccountID(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		t.Fatalf("runner was invoked with an empty account ID: args=%v", args)
		return nil, nil
	}
	c := newTestClient(t, runner)

	for _, id := range []string{"", "   ", "\t"} {
		_, err := c.Transactions(context.Background(), id)
		if err == nil {
			t.Fatalf("Transactions(%q) returned nil error, want ErrNoAccountID", id)
		}
		if !errors.Is(err, ErrNoAccountID) {
			t.Errorf("Transactions(%q) error = %v, want ErrNoAccountID", id, err)
		}
	}
}

func TestAddTransaction_EmptyAccountID(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		t.Fatalf("runner invoked with empty account ID: args=%v", args)
		return nil, nil
	}
	c := newTestClient(t, runner)
	err := c.AddTransaction(context.Background(), "", Transaction{Date: "2024-01-01", Amount: 100})
	if !errors.Is(err, ErrNoAccountID) {
		t.Fatalf("AddTransaction(\"\") error = %v, want ErrNoAccountID", err)
	}
}

// ---------------------------------------------------------------------------
// resolveBin: friendly CLI-not-found error
// ---------------------------------------------------------------------------

func TestResolveBin_NotFound(t *testing.T) {
	// Empty PATH and no ACTUAL_CLI_PATH forces the lookup to fail.
	t.Setenv("PATH", "")
	t.Setenv("ACTUAL_CLI_PATH", "")
	_, err := resolveBin("")
	if err == nil {
		t.Fatal("expected an error when actual is not on PATH, got nil")
	}
	for _, want := range []string{"@actual-app/cli", "ACTUAL_CLI_PATH", "npm i -g"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing actionable hint %q", err.Error(), want)
		}
	}
}

// ---------------------------------------------------------------------------
// Defensive parsing (task 3): wrong-shape JSON returns an error, never panics;
// missing/renamed fields tolerate to zero values without error.
// ---------------------------------------------------------------------------

func TestTransactions_WrongShapeReturnsError(t *testing.T) {
	// CLI returns an object (or an error blob) where an array is expected.
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return []byte(`{"error":"not an array"}`), nil
	}
	c := newTestClient(t, runner)
	_, err := c.Transactions(context.Background(), "acc-1")
	if err == nil {
		t.Fatal("expected a parse error for wrong-shape JSON, got nil")
	}
	if !strings.Contains(err.Error(), "parse JSON") {
		t.Errorf("error %q should mention JSON parsing", err.Error())
	}
}

func TestBudgetMonth_WrongShapeReturnsError(t *testing.T) {
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return []byte(`[1,2,3]`), nil // array where an object is expected
	}
	c := newTestClient(t, runner)
	_, err := c.BudgetMonth(context.Background(), "2024-01")
	if err == nil {
		t.Fatal("expected a parse error for wrong-shape JSON, got nil")
	}
}

func TestTransactions_TolerateMissingAndRenamedFields(t *testing.T) {
	// Fields renamed/absent relative to our best-guess tags must NOT error:
	// they unmarshal to zero values (Go's json behavior), so the UI degrades
	// gracefully instead of crashing.
	const cannedJSON = `[
		{"id":"tx-1","account":"acc-1","date":"2024-01-15","amount":-5000},
		{"id":"tx-2","account":"acc-1","amountCents":-1299,"merchant":"Renamed Co"}
	]`
	runner := func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		return []byte(cannedJSON), nil
	}
	c := newTestClient(t, runner)
	txs, err := c.Transactions(context.Background(), "acc-1")
	if err != nil {
		t.Fatalf("renamed/missing fields should not error, got %v", err)
	}
	if len(txs) != 2 {
		t.Fatalf("got %d txs, want 2", len(txs))
	}
	// Renamed/absent fields → zero values, no crash.
	if txs[1].Amount != 0 || txs[1].Payee != "" || txs[1].Date != "" {
		t.Errorf("expected zero values for unrecognized fields, got %+v", txs[1])
	}
}

// ---------------------------------------------------------------------------
// realRunner error surfaces full stderr + exact args, never the token (task 1)
// ---------------------------------------------------------------------------

// TestRealRunner_ErrorSurfacesStderrAndArgs exercises the real exec-based runner
// against a stub script that prints a multi-line diagnostic to stderr and exits
// non-zero. The resulting error must contain the FULL stderr and the exact
// arguments, but never the session token.
func TestRealRunner_ErrorSurfacesStderrAndArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script stub is POSIX-only")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "actual-stub")
	const body = "#!/bin/sh\n" +
		"echo 'Error: failed to download budget' 1>&2\n" +
		"echo 'caused by: network timeout' 1>&2\n" +
		"exit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}

	c, err := New("https://actual.example.com", "sync-id-123", "tok-secret", script)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Call through Transactions so the args include a (valid) account ID.
	_, err = c.Transactions(context.Background(), "acc-42")
	if err == nil {
		t.Fatal("expected an error from the failing stub, got nil")
	}
	msg := err.Error()

	// Full stderr (both lines) must be present.
	for _, want := range []string{"failed to download budget", "network timeout"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing stderr line %q:\n%s", want, msg)
		}
	}
	// Exact command/args must be present for reproducibility.
	for _, want := range []string{"transactions", "list", "--account", "acc-42"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing arg %q:\n%s", want, msg)
		}
	}
	// The session token must NEVER appear.
	if strings.Contains(msg, "tok-secret") {
		t.Errorf("session token leaked into error message:\n%s", msg)
	}
}

func TestResolveBin_ExplicitAndEnv(t *testing.T) {
	if got, _ := resolveBin("/usr/local/bin/actual"); got != "/usr/local/bin/actual" {
		t.Errorf("explicit path: got %q", got)
	}
	t.Setenv("ACTUAL_CLI_PATH", "/opt/actual")
	if got, _ := resolveBin(""); got != "/opt/actual" {
		t.Errorf("env path: got %q", got)
	}
}
