package tui

import (
	"context"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// setAccounts stores the account list and renders the accounts table: a header
// row, one row per account (Name + Balance), and a final bold Net row summing
// all balances. Rendering is synchronous so tests can call it directly.
func (u *ui) setAccounts(accts []client.Account) {
	u.accountList = accts
	t := u.accounts
	t.Clear()

	t.SetCell(0, 0, headerCell("ACCOUNT"))
	t.SetCell(0, 1, headerCell("BALANCE").SetAlign(tview.AlignRight))

	var net int64
	for i, a := range accts {
		t.SetCell(i+1, 0, tview.NewTableCell(a.Name).SetReference(a))
		t.SetCell(i+1, 1, tview.NewTableCell(money(a.Balance)).SetAlign(tview.AlignRight))
		net += a.Balance
	}

	netRow := len(accts) + 1
	t.SetCell(netRow, 0, tview.NewTableCell("Net").SetSelectable(false).SetAttributes(tcell.AttrBold))
	t.SetCell(netRow, 1, tview.NewTableCell(money(net)).SetSelectable(false).SetAlign(tview.AlignRight).SetAttributes(tcell.AttrBold))

	// Select the first account row if there is one.
	if len(accts) > 0 {
		t.Select(1, 0)
	}
}

// renderAccountsMessage clears the accounts table and shows a single
// informational line (e.g. a syncing indicator) in place of rows.
func (u *ui) renderAccountsMessage(msg string) {
	t := u.accounts
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell(msg).
		SetSelectable(false).
		SetTextColor(tcell.ColorYellow))
}

// renderAccountsError shows an error line in the accounts pane (rather than
// aborting startup or leaving the pane blank) when loading accounts fails.
func (u *ui) renderAccountsError(err error) {
	t := u.accounts
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell("Error loading accounts: "+err.Error()).
		SetSelectable(false).
		SetTextColor(tcell.ColorRed))
}

// headerCell builds a non-selectable bold header cell.
func headerCell(text string) *tview.TableCell {
	return tview.NewTableCell(text).
		SetSelectable(false).
		SetAttributes(tcell.AttrBold).
		SetTextColor(tcell.ColorYellow)
}

// wireAccountSelection makes Enter on an account row load that account's
// transactions and switch to the transactions view.
func (u *ui) wireAccountSelection() {
	u.accounts.SetSelectedFunc(func(row, col int) {
		cell := u.accounts.GetCell(row, 0)
		acc, ok := cell.GetReference().(client.Account)
		if !ok {
			return
		}
		u.openAccount(acc)
	})
}

// selectedAccount returns the account referenced by the currently selected
// accounts row, if any. The non-selectable header and Net rows carry no
// Account reference, so this only ever returns a real account.
func (u *ui) selectedAccount() (client.Account, bool) {
	row, _ := u.accounts.GetSelection()
	cell := u.accounts.GetCell(row, 0)
	if cell == nil {
		return client.Account{}, false
	}
	acc, ok := cell.GetReference().(client.Account)
	return acc, ok
}

// loadLookups fetches categories and payees from the API and returns populated
// id→name maps (catByID, payeeByID). Either map may be nil if its fetch failed;
// errors are non-fatal and callers must handle both. This is a pure data
// function — no UI side effects — so tests can drive it synchronously.
func (u *ui) loadLookups(ctx context.Context) (catByID, payeeByID map[string]string, catErr, payeeErr error) {
	cats, catErr := u.api.Categories(ctx)
	if catErr == nil {
		m := make(map[string]string, len(cats))
		for _, c := range cats {
			m[c.ID] = c.Name
		}
		catByID = m
	}

	payees, payeeErr := u.api.Payees(ctx)
	if payeeErr == nil {
		m := make(map[string]string, len(payees))
		for _, p := range payees {
			m[p.ID] = p.Name
		}
		payeeByID = m
	}
	return
}

// applyLookups writes the given maps into the ui and flashes non-fatal warnings
// when either fetch failed. Must be called on the UI goroutine (e.g. inside
// QueueUpdateDraw).
func (u *ui) applyLookups(catByID, payeeByID map[string]string, catErr, payeeErr error) {
	if catErr != nil {
		u.flash("load categories: " + catErr.Error())
	} else {
		u.catByID = catByID
	}
	if payeeErr != nil {
		u.flash("load payees: " + payeeErr.Error())
	} else {
		u.payeeByID = payeeByID
	}
}

// openAccount loads the given account's transactions and switches views. It
// refuses to call the API with an empty account ID (which would make the CLI
// exit non-zero), showing an in-UI message instead. When api is nil (tests),
// it only sets the current account and switches views.
func (u *ui) openAccount(acc client.Account) {
	if acc.ID == "" {
		u.flash("no account selected")
		return
	}
	u.curAccount = acc
	if u.api == nil {
		u.switchTo(pageTransactions)
		return
	}
	u.switchTo(pageTransactions)
	u.setTxLoading(acc.Name)

	// Capture the guard on the UI goroutine (before the goroutine launches)
	// to avoid a data race: the goroutine reads the flag off the UI thread
	// while QueueUpdateDraw writes the maps on it.
	needLookups := u.payeeByID == nil || u.catByID == nil

	go func() {
		// Populate id→name lookup maps on first use; reuse on subsequent
		// account opens. Failures here are non-fatal: applyLookups flashes a
		// warning and we still show the transactions with raw IDs.
		if needLookups {
			catByID, payeeByID, catErr, payeeErr := u.loadLookups(context.Background())
			u.app.QueueUpdateDraw(func() {
				u.applyLookups(catByID, payeeByID, catErr, payeeErr)
			})
		}

		txs, err := u.api.Transactions(context.Background(), acc.ID)
		u.app.QueueUpdateDraw(func() { u.applyTxResult(txs, err) })
	}()
}

// applyTxResult applies the result of a transactions load to the UI: on error it
// renders the error in the transactions pane (no panic, no stale data) and
// flashes the status; otherwise it renders the rows. Extracted from openAccount
// so the result-handling can be unit-tested synchronously, without the event
// loop (mirroring the categorize/add synchronous cores).
func (u *ui) applyTxResult(txs []client.Transaction, err error) {
	if err != nil {
		u.renderTxError(err)
		u.flash("load transactions: " + err.Error())
		return
	}
	u.setTransactions(txs)
}

// targetAccount resolves which account the transactions view should show: the
// currently-selected account, falling back to the first account in the list.
// It returns ok=false only when no valid account is available — the caller must
// then show a message rather than call the CLI with an empty --account. Pure
// (no UI side effects) so it can be unit-tested directly.
func (u *ui) targetAccount() (client.Account, bool) {
	if acc, ok := u.selectedAccount(); ok && acc.ID != "" {
		return acc, true
	}
	for _, a := range u.accountList {
		if a.ID != "" {
			return a, true
		}
	}
	return client.Account{}, false
}

// openSelectedAccount opens the transactions for the currently-selected account
// (or the first account if the selection is not on a real account row). If no
// account is available it shows an in-UI message rather than calling the CLI.
// This backs the 't' key so switching to the transactions view always targets a
// valid account and never passes an empty --account to the CLI.
func (u *ui) openSelectedAccount() {
	acc, ok := u.targetAccount()
	if !ok {
		u.switchTo(pageTransactions)
		u.renderTxMessage("No accounts available. Press 'a' and select an account.")
		u.flash("no account selected")
		return
	}
	// If we already have this account's transactions loaded, just show them.
	if acc.ID == u.curAccount.ID && len(u.allTx) > 0 {
		u.switchTo(pageTransactions)
		return
	}
	u.openAccount(acc)
}
