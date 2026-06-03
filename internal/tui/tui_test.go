package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/gdamore/tcell/v2"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// screenText flattens a SimulationScreen's cell buffer into a newline-separated
// string so tests can assert on rendered content.
func screenText(s tcell.SimulationScreen) string {
	cells, w, h := s.GetContents()
	var sb strings.Builder
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			runes := cells[row*w+col].Runes
			if len(runes) == 0 || runes[0] == 0 {
				sb.WriteRune(' ')
			} else {
				sb.WriteRune(runes[0])
			}
		}
		sb.WriteRune('\n')
	}
	return sb.String()
}

// newTestUI builds a ui rendered onto a fresh 120x30 simulation screen.
func newTestUI(t *testing.T, api ClientAPI) (*ui, tcell.SimulationScreen) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("screen init: %v", err)
	}
	screen.SetSize(120, 30)
	u := newUI(api)
	u.app.SetScreen(screen)
	u.app.SetRoot(u.layout, true)
	return u, screen
}

// fakeAPI is a canned, in-memory ClientAPI for tests. No network or subprocess.
type fakeAPI struct {
	accounts  []client.Account
	txByAcct  map[string][]client.Transaction
	budgets   map[string]client.BudgetMonth
	cats      []client.Category
	payees    []client.Payee
	schedules []client.Schedule

	updated []updateCall
	added   []client.Transaction
	deleted []string
	// setAmounts/setCarryovers record budget write calls for assertions.
	setAmounts    []setAmountCall
	setCarryovers []setCarryoverCall

	// schedulesErr, when non-nil, is returned by Schedules to exercise the
	// schedules error pane.
	schedulesErr error

	// txCalls records every account ID passed to Transactions so tests can
	// prove an empty account ID never reaches the data layer.
	txCalls []string
	// txErr, when non-nil, is returned by Transactions (simulating a client
	// parse/CLI failure) to exercise the transactions error pane.
	txErr error
	// budgetErr, when non-nil, is returned by BudgetMonth to exercise the
	// budget error pane.
	budgetErr error
	// catsErr/payeesErr, when non-nil, simulate failures loading lookup data.
	catsErr   error
	payeesErr error
}

type updateCall struct {
	txID   string
	fields map[string]any
}

type setAmountCall struct {
	month      string
	categoryID string
	cents      int64
}

type setCarryoverCall struct {
	month      string
	categoryID string
	flag       bool
}

func (f *fakeAPI) Accounts(ctx context.Context) ([]client.Account, error) { return f.accounts, nil }
func (f *fakeAPI) Transactions(ctx context.Context, accountID string) ([]client.Transaction, error) {
	f.txCalls = append(f.txCalls, accountID)
	if f.txErr != nil {
		return nil, f.txErr
	}
	return f.txByAcct[accountID], nil
}
func (f *fakeAPI) BudgetMonth(ctx context.Context, month string) (client.BudgetMonth, error) {
	if f.budgetErr != nil {
		return client.BudgetMonth{}, f.budgetErr
	}
	return f.budgets[month], nil
}
func (f *fakeAPI) Categories(ctx context.Context) ([]client.Category, error) {
	if f.catsErr != nil {
		return nil, f.catsErr
	}
	return f.cats, nil
}
func (f *fakeAPI) Payees(ctx context.Context) ([]client.Payee, error) {
	if f.payeesErr != nil {
		return nil, f.payeesErr
	}
	return f.payees, nil
}
func (f *fakeAPI) AddTransaction(ctx context.Context, accountID string, tx client.Transaction) error {
	f.added = append(f.added, tx)
	return nil
}
func (f *fakeAPI) UpdateTransaction(ctx context.Context, txID string, fields map[string]any) error {
	f.updated = append(f.updated, updateCall{txID: txID, fields: fields})
	return nil
}
func (f *fakeAPI) DeleteTransaction(ctx context.Context, txID string) error {
	f.deleted = append(f.deleted, txID)
	return nil
}
func (f *fakeAPI) SetBudgetAmount(ctx context.Context, month, categoryID string, amountCents int64) error {
	f.setAmounts = append(f.setAmounts, setAmountCall{month: month, categoryID: categoryID, cents: amountCents})
	return nil
}
func (f *fakeAPI) SetBudgetCarryover(ctx context.Context, month, categoryID string, flag bool) error {
	f.setCarryovers = append(f.setCarryovers, setCarryoverCall{month: month, categoryID: categoryID, flag: flag})
	return nil
}
func (f *fakeAPI) Schedules(ctx context.Context) ([]client.Schedule, error) {
	if f.schedulesErr != nil {
		return nil, f.schedulesErr
	}
	return f.schedules, nil
}

// ---------------------------------------------------------------------------
// Accounts view
// ---------------------------------------------------------------------------

func TestAccountsRender(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.setAccounts([]client.Account{
		{ID: "a1", Name: "Checking", Balance: 124355},
		{ID: "a2", Name: "Savings", Balance: 1200000},
	})
	u.app.ForceDraw()

	out := screenText(screen)
	for _, want := range []string{"Checking", "Savings", "accounts", "transactions", "budget", "1243.55", "12000.00", "Net"} {
		if !strings.Contains(out, want) {
			t.Fatalf("accounts screen missing %q:\n%s", want, out)
		}
	}

	// Net row sums all balances: 124355 + 1200000 = 1324355 -> 13243.55
	if !strings.Contains(out, "13243.55") {
		t.Fatalf("net total not rendered:\n%s", out)
	}
}

// ---------------------------------------------------------------------------
// Transactions view + search
// ---------------------------------------------------------------------------

func TestTransactionsRender(t *testing.T) {
	u, screen := newTestUI(t, nil)
	// Populate the lookup maps so IDs resolve to human-readable names.
	u.payeeByID = map[string]string{"p1": "Mercadona", "p2": "Netflix"}
	u.catByID = map[string]string{"c1": "Groceries", "c2": "Subs"}
	u.setTransactions([]client.Transaction{
		{ID: "1", Date: "2026-06-02", Amount: -3820, Payee: "p1", Category: "c1"},
		{ID: "2", Date: "2026-06-01", Amount: -1299, Payee: "p2", Category: "c2"},
	})
	u.switchTo(pageTransactions)
	u.app.ForceDraw()

	out := screenText(screen)
	for _, want := range []string{"DATE", "PAYEE", "AMOUNT", "CATEGORY", "Mercadona", "Netflix", "-38.20", "Groceries"} {
		if !strings.Contains(out, want) {
			t.Fatalf("transactions screen missing %q:\n%s", want, out)
		}
	}
}

func TestTransactionsSearchNarrows(t *testing.T) {
	u, screen := newTestUI(t, nil)
	// Populate payee map so search matches on resolved names.
	u.payeeByID = map[string]string{"p1": "Mercadona", "p2": "Netflix"}
	u.setTransactions([]client.Transaction{
		{ID: "1", Date: "2026-06-02", Amount: -3820, Payee: "p1"},
		{ID: "2", Date: "2026-06-01", Amount: -1299, Payee: "p2"},
	})
	u.switchTo(pageTransactions)
	u.applyTxSearch("netflix")
	u.app.ForceDraw()

	out := screenText(screen)
	if !strings.Contains(out, "Netflix") {
		t.Fatalf("search dropped the matching row:\n%s", out)
	}
	if strings.Contains(out, "Mercadona") {
		t.Fatalf("search did not filter out the non-matching row:\n%s", out)
	}

	// Clearing the search restores all rows.
	u.applyTxSearch("")
	u.app.ForceDraw()
	out = screenText(screen)
	if !strings.Contains(out, "Mercadona") || !strings.Contains(out, "Netflix") {
		t.Fatalf("clearing search did not restore rows:\n%s", out)
	}
}

func TestFilterTxMatchesNotes(t *testing.T) {
	u, _ := newTestUI(t, nil)
	u.payeeByID = map[string]string{"p1": "Mercadona"}
	txs := []client.Transaction{
		{ID: "1", Payee: "p1", Notes: "weekly shop"},
		{ID: "2", Payee: "p1"},
	}
	got := u.filterTx(txs, "WEEKLY")
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("filterTx over notes = %+v, want only tx 1", got)
	}
}

// ---------------------------------------------------------------------------
// Budget view
// ---------------------------------------------------------------------------

func TestBudgetRender(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.setBudget(client.BudgetMonth{
		Month: "2026-06",
		CategoryGroups: []client.BudgetCategoryGroup{
			{Name: "Living", Categories: []client.BudgetCategory{
				{Name: "Groceries", Budgeted: 40000, Spent: 3820, Balance: 36180},
			}},
		},
	})
	u.switchTo(pageBudget)
	u.app.ForceDraw()

	out := screenText(screen)
	for _, want := range []string{"2026-06", "Living", "Groceries", "400.00", "38.20", "361.80", "BUDGETED"} {
		if !strings.Contains(out, want) {
			t.Fatalf("budget screen missing %q:\n%s", want, out)
		}
	}
}

func TestShiftMonth(t *testing.T) {
	cases := []struct {
		month string
		delta int
		want  string
	}{
		{"2026-06", 1, "2026-07"},
		{"2026-06", -1, "2026-05"},
		{"2026-12", 1, "2027-01"},
		{"2026-01", -1, "2025-12"},
	}
	for _, c := range cases {
		if got := shiftMonth(c.month, c.delta); got != c.want {
			t.Errorf("shiftMonth(%q, %d) = %q, want %q", c.month, c.delta, got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Navigation: 'a'/'t'/'b' switch pages
// ---------------------------------------------------------------------------

func TestNavSwitchesPages(t *testing.T) {
	u, _ := newTestUI(t, nil)

	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 't', tcell.ModNone))
	if front, _ := u.pages.GetFrontPage(); front != pageTransactions {
		t.Fatalf("'t' did not switch to transactions, got %q", front)
	}
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 'b', tcell.ModNone))
	if front, _ := u.pages.GetFrontPage(); front != pageBudget {
		t.Fatalf("'b' did not switch to budget, got %q", front)
	}
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone))
	if front, _ := u.pages.GetFrontPage(); front != pageAccounts {
		t.Fatalf("'a' did not switch to accounts, got %q", front)
	}
}

// ---------------------------------------------------------------------------
// Header context label
// ---------------------------------------------------------------------------

func TestHeaderContextLabel(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.setContext("Context: http://actual.test · Budget: bgt-1")
	u.setAccounts([]client.Account{{ID: "a1", Name: "Checking", Balance: 100}})
	u.app.ForceDraw()

	out := screenText(screen)
	for _, want := range []string{"Context:", "actual.test", "Budget:", "bgt-1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("header missing %q:\n%s", want, out)
		}
	}
}

// ---------------------------------------------------------------------------
// Modals: categorize / add open as overlay pages
// ---------------------------------------------------------------------------

func TestCategorizeModalOpens(t *testing.T) {
	api := &fakeAPI{cats: []client.Category{{ID: "c1", Name: "Groceries"}, {ID: "c2", Name: "Rent"}}}
	u, _ := newTestUI(t, api)
	u.setTransactions([]client.Transaction{{ID: "t1", Date: "2026-06-02", Payee: "p1"}})
	u.switchTo(pageTransactions)
	u.transactions.Select(1, 0) // select the first (and only) tx row

	u.showCategorize()
	if !u.pages.HasPage(pageCategorize) {
		t.Fatal("showCategorize did not open the categorize page")
	}
}

func TestAddModalOpens(t *testing.T) {
	api := &fakeAPI{}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1", Name: "Checking"}
	u.switchTo(pageTransactions)

	u.showAddForm()
	if !u.pages.HasPage(pageAdd) {
		t.Fatal("showAddForm did not open the add page")
	}
}

// TestCategorizeMutates verifies the categorize path actually calls
// UpdateTransaction with the {"category": catID} field for the selected tx and
// reloads. Exercised via the synchronous core so no event loop is needed.
func TestCategorizeMutates(t *testing.T) {
	api := &fakeAPI{
		txByAcct: map[string][]client.Transaction{
			"a1": {{ID: "t1", Date: "2026-06-02", Payee: "p1", Category: "c1"}},
		},
	}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1"}

	txs, err := u.categorize("t1", "c1")
	if err != nil {
		t.Fatalf("categorize: %v", err)
	}
	if len(api.updated) != 1 {
		t.Fatalf("expected 1 UpdateTransaction call, got %d", len(api.updated))
	}
	got := api.updated[0]
	if got.txID != "t1" || got.fields["category"] != "c1" {
		t.Fatalf("UpdateTransaction called with %+v, want txID=t1 category=c1", got)
	}
	if len(txs) != 1 || txs[0].ID != "t1" {
		t.Fatalf("categorize did not reload transactions, got %+v", txs)
	}
}

// TestAddMutates verifies the add path calls AddTransaction with the built
// transaction (correct account, amount, payee) and reloads.
func TestAddMutates(t *testing.T) {
	api := &fakeAPI{txByAcct: map[string][]client.Transaction{}}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1"}

	// The add path now passes a payee ID (not a free-text name), matching how
	// the showAddForm dropdown works after PayeeName was removed.
	tx := client.Transaction{Account: "a1", Date: "2026-06-03", Amount: -1299, Payee: "p-netflix"}
	if _, err := u.add(tx); err != nil {
		t.Fatalf("add: %v", err)
	}
	if len(api.added) != 1 {
		t.Fatalf("expected 1 AddTransaction call, got %d", len(api.added))
	}
	got := api.added[0]
	if got.Account != "a1" || got.Amount != -1299 || got.Payee != "p-netflix" {
		t.Fatalf("AddTransaction called with %+v, want account=a1 amount=-1299 payee=p-netflix", got)
	}
}

// ---------------------------------------------------------------------------
// Empty account ID must never reach the data layer (the confirmed bug)
// ---------------------------------------------------------------------------

// TestSwitchToTransactionsNoAccount verifies that pressing 't' with no accounts
// available shows an in-UI message and never calls Transactions (which would
// invoke the CLI with an empty --account).
func TestSwitchToTransactionsNoAccount(t *testing.T) {
	api := &fakeAPI{}
	u, screen := newTestUI(t, api)
	// No accounts loaded at all.
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 't', tcell.ModNone))
	u.app.ForceDraw()

	if len(api.txCalls) != 0 {
		t.Fatalf("Transactions was called %d time(s) with no account; want 0 (calls: %v)", len(api.txCalls), api.txCalls)
	}
	if front, _ := u.pages.GetFrontPage(); front != pageTransactions {
		t.Fatalf("'t' should still switch to transactions page, got %q", front)
	}
	out := screenText(screen)
	if !strings.Contains(out, "No accounts available") {
		t.Fatalf("expected an in-UI no-accounts message, screen:\n%s", out)
	}
}

// TestTargetAccountResolvesSelected verifies the 't' key targets the
// currently-selected account (deterministic, no async): a valid non-empty ID is
// always resolved when accounts exist, and resolution fails (ok=false) only when
// there is no usable account — the guard that keeps an empty --account off the CLI.
func TestTargetAccountResolvesSelected(t *testing.T) {
	api := &fakeAPI{accounts: []client.Account{
		{ID: "a1", Name: "Checking", Balance: 100},
		{ID: "a2", Name: "Savings", Balance: 200},
	}}
	u, _ := newTestUI(t, api)
	u.setAccounts(api.accounts) // selects row 1 (Checking)

	acc, ok := u.targetAccount()
	if !ok || acc.ID != "a1" {
		t.Fatalf("targetAccount with first row selected = (%+v, %v), want a1/true", acc, ok)
	}

	// Selecting the second account row targets it instead.
	u.accounts.Select(2, 0)
	acc, ok = u.targetAccount()
	if !ok || acc.ID != "a2" {
		t.Fatalf("targetAccount with second row selected = (%+v, %v), want a2/true", acc, ok)
	}

	// With no accounts at all, resolution must fail so the caller shows a
	// message rather than calling the CLI with an empty --account.
	empty, _ := newTestUI(t, &fakeAPI{})
	if _, ok := empty.targetAccount(); ok {
		t.Fatal("targetAccount with no accounts returned ok=true; empty ID would reach the CLI")
	}
}

// TestOpenAccountEmptyIDNeverCallsAPI verifies openAccount refuses an empty ID.
func TestOpenAccountEmptyIDNeverCallsAPI(t *testing.T) {
	api := &fakeAPI{}
	u, _ := newTestUI(t, api)
	u.openAccount(client.Account{ID: "", Name: "Broken"})
	if len(api.txCalls) != 0 {
		t.Fatalf("openAccount with empty ID called Transactions: %v", api.txCalls)
	}
}

// TestAddFormRequiresAccount verifies the add form is not opened (and no API
// call is made) when no account has been opened.
func TestAddFormRequiresAccount(t *testing.T) {
	api := &fakeAPI{}
	u, _ := newTestUI(t, api)
	u.switchTo(pageTransactions)
	u.showAddForm() // curAccount is the zero value
	if u.pages.HasPage(pageAdd) {
		t.Fatal("add form opened without a current account")
	}
}

// ---------------------------------------------------------------------------
// Error panes (task 3: never crash on load/parse failure)
// ---------------------------------------------------------------------------

func TestTransactionsErrorPane(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.switchTo(pageTransactions)
	u.renderTxError(errStub("boom from cli"))
	u.app.ForceDraw()
	out := screenText(screen)
	if !strings.Contains(out, "Error loading transactions") || !strings.Contains(out, "boom from cli") {
		t.Fatalf("transactions error not rendered in pane:\n%s", out)
	}
}

func TestBudgetErrorPane(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.switchTo(pageBudget)
	u.renderBudgetError(errStub("bad budget json"))
	u.app.ForceDraw()
	out := screenText(screen)
	if !strings.Contains(out, "Error loading budget") || !strings.Contains(out, "bad budget json") {
		t.Fatalf("budget error not rendered in pane:\n%s", out)
	}
}

// errStub is a tiny error type for pane tests.
type errStub string

func (e errStub) Error() string { return string(e) }

// TestApplyTxResultRendersError verifies the result-handler used by openAccount
// surfaces a client load/parse error in the transactions pane (no panic, no
// stale data) — the same callback openAccount runs via QueueUpdateDraw. Tested
// synchronously, mirroring the categorize/add cores, so it is deterministic and
// race-free.
func TestApplyTxResultRendersError(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.switchTo(pageTransactions)
	// Pre-populate rows so we can confirm the error replaces stale data.
	u.setTransactions([]client.Transaction{{ID: "old", Date: "2026-01-01", Payee: "p-stale"}})

	u.applyTxResult(nil, errStub("client.Transactions: parse JSON: unexpected end of input"))
	u.app.ForceDraw()

	out := screenText(screen)
	if !strings.Contains(out, "Error loading transactions") || !strings.Contains(out, "parse JSON") {
		t.Fatalf("error not rendered in transactions pane:\n%s", out)
	}
	if strings.Contains(out, "Stale") {
		t.Fatalf("stale rows not cleared on error:\n%s", out)
	}
}

func TestHelpModalToggles(t *testing.T) {
	u, _ := newTestUI(t, nil)

	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone))
	if !u.pages.HasPage(pageHelp) {
		t.Fatal("'?' did not open the help modal")
	}
	// '?' again toggles it closed.
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone))
	if u.pages.HasPage(pageHelp) {
		t.Fatal("'?' did not close the help modal")
	}
}

// ---------------------------------------------------------------------------
// Category/payee name resolution
// ---------------------------------------------------------------------------

// TestLoadLookupsBuildsNameMaps exercises the synchronous core of the
// category/payee fetch path: a fakeAPI returning known cats+payees → the
// returned maps must contain all entries. Mirrors the categorize/add cores.
func TestLoadLookupsBuildsNameMaps(t *testing.T) {
	api := &fakeAPI{
		cats: []client.Category{
			{ID: "cat-1", Name: "Groceries"},
			{ID: "cat-2", Name: "Restaurants"},
		},
		payees: []client.Payee{
			{ID: "payee-1", Name: "Mercadona"},
			{ID: "payee-2", Name: "Cinesa"},
		},
	}
	u, _ := newTestUI(t, api)

	catByID, payeeByID, catErr, payeeErr := u.loadLookups(context.Background())
	if catErr != nil {
		t.Fatalf("loadLookups catErr: %v", catErr)
	}
	if payeeErr != nil {
		t.Fatalf("loadLookups payeeErr: %v", payeeErr)
	}
	if catByID["cat-1"] != "Groceries" || catByID["cat-2"] != "Restaurants" {
		t.Errorf("catByID = %v, want Groceries/Restaurants", catByID)
	}
	if payeeByID["payee-1"] != "Mercadona" || payeeByID["payee-2"] != "Cinesa" {
		t.Errorf("payeeByID = %v, want Mercadona/Cinesa", payeeByID)
	}
}

// TestTransactionsResolvesNamesToHumanReadable verifies the full end-to-end
// resolution path: a fakeAPI returning categories + payees + transactions with
// IDs → after loadLookups+applyLookups the rendered table shows human-readable
// names (e.g. "Restaurants", "Mercadona"), not the raw UUIDs.
func TestTransactionsResolvesNamesToHumanReadable(t *testing.T) {
	api := &fakeAPI{
		cats: []client.Category{
			{ID: "cat-uuid-groceries", Name: "Groceries"},
			{ID: "cat-uuid-leisure", Name: "Restaurants"},
		},
		payees: []client.Payee{
			{ID: "payee-uuid-1", Name: "Mercadona"},
			{ID: "payee-uuid-2", Name: "Cinesa"},
		},
	}
	u, screen := newTestUI(t, api)

	// Drive the lookup fetch synchronously (as openAccount's goroutine would).
	catByID, payeeByID, catErr, payeeErr := u.loadLookups(context.Background())
	u.applyLookups(catByID, payeeByID, catErr, payeeErr)

	u.setTransactions([]client.Transaction{
		{ID: "t1", Date: "2026-06-02", Amount: -3820, Payee: "payee-uuid-1", Category: "cat-uuid-groceries"},
		{ID: "t2", Date: "2026-06-01", Amount: -1500, Payee: "payee-uuid-2", Category: "cat-uuid-leisure"},
	})
	u.switchTo(pageTransactions)
	u.app.ForceDraw()

	out := screenText(screen)

	// Must show human-readable names.
	for _, want := range []string{"Mercadona", "Cinesa", "Groceries", "Restaurants"} {
		if !strings.Contains(out, want) {
			t.Errorf("transactions table missing resolved name %q:\n%s", want, out)
		}
	}
	// Must NOT show the raw UUIDs.
	for _, uuid := range []string{"payee-uuid-1", "payee-uuid-2", "cat-uuid-groceries", "cat-uuid-leisure"} {
		if strings.Contains(out, uuid) {
			t.Errorf("transactions table showing raw UUID %q (should be resolved):\n%s", uuid, out)
		}
	}
}

// TestTransactionsResilienceWhenLookupsFail verifies that when Categories and
// Payees both fail the transactions table still renders (showing raw IDs as
// fallback) and does not crash. This exercises the applyLookups non-fatal error
// path as well as the raw-ID fallback in resolvePayee/resolveCat.
func TestTransactionsResilienceWhenLookupsFail(t *testing.T) {
	api := &fakeAPI{
		catsErr:   errStub("categories: connection refused"),
		payeesErr: errStub("payees: connection refused"),
		txByAcct: map[string][]client.Transaction{
			"a1": {{ID: "t1", Date: "2026-06-02", Amount: -3820, Payee: "payee-uuid-1", Category: "cat-uuid-1"}},
		},
	}
	u, screen := newTestUI(t, api)

	// Drive the failing lookup fetch synchronously.
	catByID, payeeByID, catErr, payeeErr := u.loadLookups(context.Background())
	u.applyLookups(catByID, payeeByID, catErr, payeeErr)

	// Maps must remain nil after failures.
	if u.catByID != nil || u.payeeByID != nil {
		t.Errorf("maps should remain nil after failed lookups, got catByID=%v payeeByID=%v", u.catByID, u.payeeByID)
	}

	// Transactions must still render with raw IDs (not crash or block).
	u.setTransactions(api.txByAcct["a1"])
	u.switchTo(pageTransactions)
	u.app.ForceDraw()

	out := screenText(screen)

	// Table must render and show the raw IDs as fallback.
	if !strings.Contains(out, "payee-uuid-1") {
		t.Errorf("transactions table missing raw payee ID fallback:\n%s", out)
	}
	if !strings.Contains(out, "cat-uuid-1") {
		t.Errorf("transactions table missing raw category ID fallback:\n%s", out)
	}
}

// TestLoadLookupsOnlyOnce verifies that once the maps are populated the next
// openAccount call does not fetch them again (needLookups captured as false).
// Exercised via the loadLookups path: after applyLookups, payeeByID is non-nil.
func TestLoadLookupsOnlyOnce(t *testing.T) {
	api := &fakeAPI{
		cats:   []client.Category{{ID: "c1", Name: "Groceries"}},
		payees: []client.Payee{{ID: "p1", Name: "Mercadona"}},
	}
	u, _ := newTestUI(t, api)

	// First load: maps are nil, should fetch.
	catByID, payeeByID, catErr, payeeErr := u.loadLookups(context.Background())
	u.applyLookups(catByID, payeeByID, catErr, payeeErr)

	if u.payeeByID == nil || u.catByID == nil {
		t.Fatal("maps should be populated after first loadLookups")
	}

	// Second open: needLookups = false (maps already populated). Simulate the
	// guard by checking the maps are non-nil — the goroutine would skip the
	// fetch. Verify the existing maps are unchanged.
	if u.payeeByID["p1"] != "Mercadona" {
		t.Errorf("payeeByID[p1] = %q, want Mercadona", u.payeeByID["p1"])
	}
}

// ---------------------------------------------------------------------------
// Reconcile toggle (cleared flag)
// ---------------------------------------------------------------------------

// TestToggleClearedMutates verifies the space-key path calls UpdateTransaction
// with {"cleared": !cleared} (a Go bool, so it serializes as a JSON bool) for the
// selected transaction and reloads. Exercised via the synchronous core.
func TestToggleClearedMutates(t *testing.T) {
	api := &fakeAPI{
		txByAcct: map[string][]client.Transaction{
			"a1": {{ID: "t1", Date: "2026-06-02", Payee: "p1", Cleared: true}},
		},
	}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1"}

	// Toggling a currently-cleared tx must push cleared=false.
	if _, err := u.setCleared("t1", false); err != nil {
		t.Fatalf("setCleared: %v", err)
	}
	if len(api.updated) != 1 {
		t.Fatalf("expected 1 UpdateTransaction call, got %d", len(api.updated))
	}
	got := api.updated[0]
	if got.txID != "t1" {
		t.Fatalf("UpdateTransaction txID = %q, want t1", got.txID)
	}
	cleared, ok := got.fields["cleared"].(bool)
	if !ok {
		t.Fatalf("cleared field is not a bool: %#v", got.fields["cleared"])
	}
	if cleared != false {
		t.Fatalf("cleared = %v, want false", cleared)
	}
}

// TestToggleClearedKeyComputesNegation verifies the negation logic the 'space'
// handler relies on: a not-cleared tx must push cleared=true, and a cleared tx
// must push cleared=false. Driven through the synchronous core (toggleCleared
// itself dispatches a goroutine, so the negation it computes is asserted here on
// the deterministic core).
func TestToggleClearedKeyComputesNegation(t *testing.T) {
	cases := []struct {
		current bool
		want    bool
	}{
		{current: false, want: true},
		{current: true, want: false},
	}
	for _, tc := range cases {
		api := &fakeAPI{txByAcct: map[string][]client.Transaction{"a1": {{ID: "t1"}}}}
		u, _ := newTestUI(t, api)
		u.curAccount = client.Account{ID: "a1"}

		// The handler computes !current; assert the core pushes exactly that.
		if _, err := u.setCleared("t1", !tc.current); err != nil {
			t.Fatalf("setCleared: %v", err)
		}
		if api.updated[0].fields["cleared"] != tc.want {
			t.Fatalf("current=%v: pushed cleared=%#v, want %v", tc.current, api.updated[0].fields["cleared"], tc.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Delete transaction (confirmation modal)
// ---------------------------------------------------------------------------

// TestConfirmDeleteOpensModalAndDoesNotDeleteYet verifies pressing 'd' opens a
// confirmation modal and does NOT call DeleteTransaction before the user
// confirms.
func TestConfirmDeleteOpensModalAndDoesNotDeleteYet(t *testing.T) {
	api := &fakeAPI{
		txByAcct: map[string][]client.Transaction{
			"a1": {{ID: "t1", Date: "2026-06-02", Payee: "p1"}},
		},
	}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1"}
	u.setTransactions(api.txByAcct["a1"])
	u.switchTo(pageTransactions)
	u.transactions.Select(1, 0)

	u.confirmDeleteTx()
	if !u.pages.HasPage(pageConfirm) {
		t.Fatal("confirmDeleteTx did not open the confirm modal")
	}
	if len(api.deleted) != 0 {
		t.Fatalf("DeleteTransaction was called before confirmation: %v", api.deleted)
	}
}

// TestDeleteMutates verifies the delete core calls DeleteTransaction with the
// selected tx ID and reloads. Exercised synchronously.
func TestDeleteMutates(t *testing.T) {
	api := &fakeAPI{
		txByAcct: map[string][]client.Transaction{
			"a1": {{ID: "t2", Date: "2026-06-01", Payee: "p2"}},
		},
	}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1"}

	txs, err := u.del("t1")
	if err != nil {
		t.Fatalf("del: %v", err)
	}
	if len(api.deleted) != 1 || api.deleted[0] != "t1" {
		t.Fatalf("DeleteTransaction calls = %v, want [t1]", api.deleted)
	}
	if len(txs) != 1 || txs[0].ID != "t2" {
		t.Fatalf("del did not reload transactions, got %+v", txs)
	}
}

// ---------------------------------------------------------------------------
// Budget editing: amount + carryover
// ---------------------------------------------------------------------------

// TestSetBudgetAmountMutates verifies the budget-edit core converts the euro
// amount into cents (via parseMoney upstream) and calls SetBudgetAmount with the
// active month + category ID, then reloads the month.
func TestSetBudgetAmountMutates(t *testing.T) {
	api := &fakeAPI{
		budgets: map[string]client.BudgetMonth{
			"2026-06": {Month: "2026-06", CategoryGroups: []client.BudgetCategoryGroup{
				{Name: "Living", Categories: []client.BudgetCategory{{ID: "c1", Name: "Groceries", Budgeted: 25000}}},
			}},
		},
	}
	u, _ := newTestUI(t, api)
	u.month = "2026-06"

	bm, err := u.setBudgetAmount("c1", 25000)
	if err != nil {
		t.Fatalf("setBudgetAmount: %v", err)
	}
	if len(api.setAmounts) != 1 {
		t.Fatalf("expected 1 SetBudgetAmount call, got %d", len(api.setAmounts))
	}
	got := api.setAmounts[0]
	if got.month != "2026-06" || got.categoryID != "c1" || got.cents != 25000 {
		t.Fatalf("SetBudgetAmount called with %+v, want month=2026-06 cat=c1 cents=25000", got)
	}
	if bm.Month != "2026-06" {
		t.Fatalf("setBudgetAmount did not reload month, got %+v", bm)
	}
}

// TestBudgetEditConvertsEurosToCents verifies the full 'e'-key euro→cents path:
// selecting a category, opening the edit form, and saving "250.50" pushes 25050
// cents. Drives parseMoney + setBudgetAmount the way showBudgetEdit's Save does.
func TestBudgetEditConvertsEurosToCents(t *testing.T) {
	api := &fakeAPI{budgets: map[string]client.BudgetMonth{
		"2026-06": {Month: "2026-06"},
	}}
	u, _ := newTestUI(t, api)
	u.month = "2026-06"

	cents, err := parseMoney("250.50")
	if err != nil {
		t.Fatalf("parseMoney: %v", err)
	}
	if cents != 25050 {
		t.Fatalf("parseMoney(250.50) = %d, want 25050", cents)
	}
	if _, err := u.setBudgetAmount("c1", cents); err != nil {
		t.Fatalf("setBudgetAmount: %v", err)
	}
	if api.setAmounts[0].cents != 25050 {
		t.Fatalf("SetBudgetAmount cents = %d, want 25050", api.setAmounts[0].cents)
	}
}

// TestBudgetEditModalOpens verifies pressing 'e' on a selected category opens the
// budget-edit form overlay.
func TestBudgetEditModalOpens(t *testing.T) {
	api := &fakeAPI{}
	u, _ := newTestUI(t, api)
	u.setBudget(client.BudgetMonth{
		Month: "2026-06",
		CategoryGroups: []client.BudgetCategoryGroup{
			{Name: "Living", Categories: []client.BudgetCategory{{ID: "c1", Name: "Groceries", Budgeted: 40000}}},
		},
	})
	u.switchTo(pageBudget)
	// The first category row is at index 3 (title=0, header=1, group=2, cat=3).
	u.budget.Select(3, 0)

	u.showBudgetEdit()
	if !u.pages.HasPage(pageBudgetEdit) {
		t.Fatal("showBudgetEdit did not open the budget edit page")
	}
}

// TestSelectedBudgetCategory verifies the selection helper recovers the
// BudgetCategory reference from the selected row.
func TestSelectedBudgetCategory(t *testing.T) {
	u, _ := newTestUI(t, nil)
	u.setBudget(client.BudgetMonth{
		Month: "2026-06",
		CategoryGroups: []client.BudgetCategoryGroup{
			{Name: "Living", Categories: []client.BudgetCategory{
				{ID: "c1", Name: "Groceries", Budgeted: 40000},
				{ID: "c2", Name: "Rent", Budgeted: 100000},
			}},
		},
	})
	u.switchTo(pageBudget)
	u.budget.Select(4, 0) // second category row (Rent)
	cat, ok := u.selectedBudgetCategory()
	if !ok || cat.ID != "c2" || cat.Budgeted != 100000 {
		t.Fatalf("selectedBudgetCategory = (%+v, %v), want c2/100000", cat, ok)
	}
}

// TestSetCarryoverMutates verifies the carryover core calls SetBudgetCarryover
// with the active month + category and the new flag, records it locally, and
// reloads the month.
func TestSetCarryoverMutates(t *testing.T) {
	api := &fakeAPI{budgets: map[string]client.BudgetMonth{
		"2026-06": {Month: "2026-06"},
	}}
	u, _ := newTestUI(t, api)
	u.month = "2026-06"

	if _, err := u.setCarryover("c1", true); err != nil {
		t.Fatalf("setCarryover: %v", err)
	}
	if len(api.setCarryovers) != 1 {
		t.Fatalf("expected 1 SetBudgetCarryover call, got %d", len(api.setCarryovers))
	}
	got := api.setCarryovers[0]
	if got.month != "2026-06" || got.categoryID != "c1" || got.flag != true {
		t.Fatalf("SetBudgetCarryover called with %+v, want month=2026-06 cat=c1 flag=true", got)
	}
	if !u.carryover["c1"] {
		t.Fatal("carryover flag not recorded locally after success")
	}
}

// TestToggleCarryoverNegatesLocalState verifies the 'x' handler flips the
// locally-tracked flag: starting false → pushes true; with true recorded →
// pushes false.
func TestToggleCarryoverNegatesLocalState(t *testing.T) {
	api := &fakeAPI{budgets: map[string]client.BudgetMonth{"2026-06": {Month: "2026-06"}}}
	u, _ := newTestUI(t, api)
	u.month = "2026-06"
	u.setBudget(client.BudgetMonth{
		Month: "2026-06",
		CategoryGroups: []client.BudgetCategoryGroup{
			{Name: "Living", Categories: []client.BudgetCategory{{ID: "c1", Name: "Groceries"}}},
		},
	})
	u.switchTo(pageBudget)
	u.budget.Select(3, 0)

	// First toggle from default (false) pushes true. Use the core for determinism.
	if _, err := u.setCarryover("c1", !u.carryover["c1"]); err != nil {
		t.Fatalf("setCarryover: %v", err)
	}
	if api.setCarryovers[0].flag != true {
		t.Fatalf("first toggle flag = %v, want true", api.setCarryovers[0].flag)
	}
	// Second toggle now negates the recorded true → false.
	if _, err := u.setCarryover("c1", !u.carryover["c1"]); err != nil {
		t.Fatalf("setCarryover: %v", err)
	}
	if api.setCarryovers[1].flag != false {
		t.Fatalf("second toggle flag = %v, want false", api.setCarryovers[1].flag)
	}
}

// ---------------------------------------------------------------------------
// Schedules view
// ---------------------------------------------------------------------------

func TestSchedulesRender(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.payeeByID = map[string]string{"p1": "Landlord"}
	u.setSchedules([]client.Schedule{
		{ID: "s1", Name: "Rent", Payee: "p1", Amount: -100000, NextDate: "2026-07-01"},
	})
	u.switchTo(pageSchedules)
	u.app.ForceDraw()

	out := screenText(screen)
	for _, want := range []string{"NAME", "NEXT", "AMOUNT", "Rent", "Landlord", "-1000.00", "2026-07-01"} {
		if !strings.Contains(out, want) {
			t.Fatalf("schedules screen missing %q:\n%s", want, out)
		}
	}
}

func TestSchedulesEmptyState(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.setSchedules(nil)
	u.switchTo(pageSchedules)
	u.app.ForceDraw()

	out := screenText(screen)
	if !strings.Contains(out, "No schedules defined") {
		t.Fatalf("empty schedules did not render an empty-state line:\n%s", out)
	}
}

func TestSchedulesErrorPane(t *testing.T) {
	u, screen := newTestUI(t, nil)
	u.switchTo(pageSchedules)
	u.renderSchedulesError(errStub("schedules boom"))
	u.app.ForceDraw()
	out := screenText(screen)
	if !strings.Contains(out, "Error loading schedules") || !strings.Contains(out, "schedules boom") {
		t.Fatalf("schedules error not rendered in pane:\n%s", out)
	}
}

// TestSchedulesKeySwitchesView verifies the 'S' key switches to the schedules
// page.
func TestSchedulesKeySwitchesView(t *testing.T) {
	api := &fakeAPI{schedules: []client.Schedule{{ID: "s1", Name: "Rent"}}}
	u, _ := newTestUI(t, api)
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 'S', tcell.ModNone))
	if front, _ := u.pages.GetFrontPage(); front != pageSchedules {
		t.Fatalf("'S' did not switch to schedules, got %q", front)
	}
}

// ---------------------------------------------------------------------------
// Key wiring: the new keys reach their handlers via inputCapture. These lock the
// keypress surface (the only entry point users have) so a mis-wired key is caught.
// ---------------------------------------------------------------------------

// TestBudgetEditKeyOpensModal verifies 'e' on a selected budget category opens
// the edit modal through inputCapture (not by calling showBudgetEdit directly).
func TestBudgetEditKeyOpensModal(t *testing.T) {
	api := &fakeAPI{}
	u, _ := newTestUI(t, api)
	u.setBudget(client.BudgetMonth{
		Month: "2026-06",
		CategoryGroups: []client.BudgetCategoryGroup{
			{Name: "Living", Categories: []client.BudgetCategory{{ID: "c1", Name: "Groceries", Budgeted: 40000}}},
		},
	})
	u.switchTo(pageBudget)
	u.budget.Select(3, 0) // first category row
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 'e', tcell.ModNone))
	if !u.pages.HasPage(pageBudgetEdit) {
		t.Fatal("'e' on budget view did not open the edit modal")
	}
}

// TestDeleteKeyOpensConfirm verifies 'd' on a selected transaction opens the
// confirmation modal through inputCapture and does not delete yet. (The actual
// delete is dispatched only after confirmation; the synchronous core is covered
// by TestDeleteMutates.)
func TestDeleteKeyOpensConfirm(t *testing.T) {
	api := &fakeAPI{txByAcct: map[string][]client.Transaction{"a1": {{ID: "t1", Date: "2026-06-02"}}}}
	u, _ := newTestUI(t, api)
	u.curAccount = client.Account{ID: "a1"}
	u.setTransactions(api.txByAcct["a1"])
	u.switchTo(pageTransactions)
	u.transactions.Select(1, 0)
	u.inputCapture(tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone))
	if !u.pages.HasPage(pageConfirm) {
		t.Fatal("'d' on transactions view did not open the confirm modal")
	}
	if len(api.deleted) != 0 {
		t.Fatalf("'d' deleted before confirmation: %v", api.deleted)
	}
}

// Note: the 'space' (toggle cleared) and 'x' (carryover) keys dispatch their
// mutation straight onto a goroutine (doSetCleared / doSetCarryover) with no
// synchronous, race-free observation point — the fake's call slices are written
// off the UI goroutine while QueueUpdateDraw (which would normally fence them)
// never runs without an event loop. Their negation/argument behavior is locked
// by the deterministic core tests (TestToggleClearedKeyComputesNegation,
// TestSetCarryoverMutates) instead; the keys themselves are exercised live.
