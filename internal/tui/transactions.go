package tui

import (
	"context"
	"strings"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// setTransactions stores the full transaction list for the current account and
// renders it (unfiltered). Stored separately from rendering so applyTxSearch
// can re-render a filtered subset without re-fetching.
func (u *ui) setTransactions(txs []client.Transaction) {
	u.allTx = txs
	u.renderTx(txs)
}

// resolvePayee returns the human-readable payee name for the given ID.
// It falls back to the raw ID when the ID is unmapped, and returns an empty
// string for an empty ID. Safe to call when payeeByID is nil (before the map
// has been populated).
func (u *ui) resolvePayee(id string) string {
	if id == "" {
		return ""
	}
	if u.payeeByID != nil {
		if name, ok := u.payeeByID[id]; ok {
			return name
		}
	}
	return id
}

// resolveCat returns the human-readable category name for the given ID.
// Fallback semantics mirror resolvePayee.
func (u *ui) resolveCat(id string) string {
	if id == "" {
		return ""
	}
	if u.catByID != nil {
		if name, ok := u.catByID[id]; ok {
			return name
		}
	}
	return id
}

// renderTx draws the given transactions into the table: header row plus one row
// per transaction (Date / Payee / Amount / Category). The tx ID is stored as the
// row's reference so categorize can find it. Payee and Category IDs are resolved
// to human-readable names via the ui's lookup maps.
func (u *ui) renderTx(txs []client.Transaction) {
	t := u.transactions
	t.Clear()

	t.SetCell(0, 0, headerCell("DATE"))
	t.SetCell(0, 1, headerCell("PAYEE"))
	t.SetCell(0, 2, headerCell("AMOUNT").SetAlign(tview.AlignRight))
	t.SetCell(0, 3, headerCell("CATEGORY"))

	for i, tx := range txs {
		t.SetCell(i+1, 0, tview.NewTableCell(tx.Date).SetReference(tx))
		t.SetCell(i+1, 1, tview.NewTableCell(u.resolvePayee(tx.Payee)))
		t.SetCell(i+1, 2, tview.NewTableCell(money(tx.Amount)).SetAlign(tview.AlignRight))
		t.SetCell(i+1, 3, tview.NewTableCell(u.resolveCat(tx.Category)))
	}
	if len(txs) > 0 {
		t.Select(1, 0)
	}
}

// renderTxMessage clears the transactions table and shows a single informational
// line in place of rows. Used for empty/no-account states so the pane is never
// blank or stale.
func (u *ui) renderTxMessage(msg string) {
	t := u.transactions
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell(msg).
		SetSelectable(false).
		SetTextColor(tcell.ColorYellow))
}

// renderTxError shows an error line in the transactions pane (rather than
// crashing or leaving stale data) when loading transactions fails.
func (u *ui) renderTxError(err error) {
	t := u.transactions
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell("Error loading transactions: "+err.Error()).
		SetSelectable(false).
		SetTextColor(tcell.ColorRed))
}

// setTxLoading shows a transient "loading" line in the transactions pane while a
// fetch is in flight, so the user gets feedback instead of a frozen/blank table.
func (u *ui) setTxLoading(accountName string) {
	msg := "Loading transactions…"
	if accountName != "" {
		msg = "Loading transactions for " + accountName + "…"
	}
	u.renderTxMessage(msg)
}

// filterTx returns the transactions whose resolved payee name or notes contain q
// (case-insensitive). An empty query returns all transactions. The payee ID is
// resolved via u.resolvePayee so the search matches the displayed name, not the
// raw UUID.
func (u *ui) filterTx(txs []client.Transaction, q string) []client.Transaction {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return txs
	}
	var out []client.Transaction
	for _, tx := range txs {
		hay := strings.ToLower(u.resolvePayee(tx.Payee) + " " + tx.Notes)
		if strings.Contains(hay, q) {
			out = append(out, tx)
		}
	}
	return out
}

// applyTxSearch re-renders the transactions table to only those rows matching q.
func (u *ui) applyTxSearch(q string) {
	u.renderTx(u.filterTx(u.allTx, q))
}

// focusSearch reveals the search input in the command bar and focuses it. On
// Enter the filter is applied; on Escape the search is cancelled and cleared.
func (u *ui) focusSearch() {
	u.search.SetText("")
	u.search.SetDoneFunc(func(key tcell.Key) {
		q := u.search.GetText()
		u.hideSearch()
		if key == tcell.KeyEnter {
			u.applyTxSearch(q)
		} else {
			u.applyTxSearch("")
		}
	})
	// Swap the status bar for the search field.
	u.layout.RemoveItem(u.status)
	u.layout.AddItem(u.search, 1, 0, false)
	u.app.SetFocus(u.search)
}

// hideSearch restores the status bar and returns focus to the transactions table.
func (u *ui) hideSearch() {
	u.layout.RemoveItem(u.search)
	u.layout.AddItem(u.status, 1, 0, false)
	u.app.SetFocus(u.transactions)
}

// selectedTx returns the transaction referenced by the currently selected row,
// if any.
func (u *ui) selectedTx() (client.Transaction, bool) {
	row, _ := u.transactions.GetSelection()
	cell := u.transactions.GetCell(row, 0)
	if cell == nil {
		return client.Transaction{}, false
	}
	tx, ok := cell.GetReference().(client.Transaction)
	return tx, ok
}

// showCategorize opens a centered list of categories. Selecting one calls
// UpdateTransaction({"category": catID}) for the selected transaction, then
// reloads the account's transactions.
func (u *ui) showCategorize() {
	if u.api == nil {
		return
	}
	tx, ok := u.selectedTx()
	if !ok {
		return
	}
	cats, err := u.api.Categories(context.Background())
	if err != nil {
		u.flash("load categories: " + err.Error())
		return
	}

	list := tview.NewList().ShowSecondaryText(false)
	list.SetBorder(true).SetTitle(" Categorize ")
	for _, c := range cats {
		catID := c.ID
		list.AddItem(c.Name, "", 0, func() {
			u.closeModals()
			u.doCategorize(tx.ID, catID)
		})
	}
	u.pages.AddPage(pageCategorize, centered(list, 40, 20), true, true)
	u.app.SetFocus(list)
}

// categorize updates the transaction's category then returns the reloaded
// transactions for the current account. It performs no UI work, so tests can
// exercise the mutation path synchronously.
func (u *ui) categorize(txID, catID string) ([]client.Transaction, error) {
	if err := u.api.UpdateTransaction(context.Background(), txID, map[string]any{"category": catID}); err != nil {
		return nil, err
	}
	return u.api.Transactions(context.Background(), u.curAccount.ID)
}

// doCategorize performs the update then reloads transactions for the current
// account, off the UI goroutine, applying the result via QueueUpdateDraw.
func (u *ui) doCategorize(txID, catID string) {
	go func() {
		txs, err := u.categorize(txID, catID)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.flash("categorize: " + err.Error())
				return
			}
			u.setTransactions(txs)
		})
	}()
}

// showAddForm opens a centered form to create a new transaction in the current
// account. The amount is entered as a decimal and converted to minor units.
// Both Category and Payee are presented as dropdowns of existing entries — the
// underlying CLI expects IDs for both, and payee_name is not returned by the
// API so we can't round-trip a free-text payee name reliably.
func (u *ui) showAddForm() {
	if u.api == nil {
		return
	}
	if u.curAccount.ID == "" {
		u.flash("open an account first (press 'a', then enter)")
		return
	}

	// Load categories so the user picks one (storing its ID) rather than typing
	// a free-text name — the underlying CLI expects a category ID, not a name.
	cats, err := u.api.Categories(context.Background())
	if err != nil {
		u.flash("load categories: " + err.Error())
		return
	}
	catLabels := make([]string, 0, len(cats)+1)
	catLabels = append(catLabels, "(none)")
	for _, c := range cats {
		catLabels = append(catLabels, c.Name)
	}

	// Load payees for the dropdown. A failure means the form opens without
	// payee selection rather than refusing to open at all.
	payees, _ := u.api.Payees(context.Background())
	payeeLabels := make([]string, 0, len(payees)+1)
	payeeLabels = append(payeeLabels, "(none)")
	for _, p := range payees {
		payeeLabels = append(payeeLabels, p.Name)
	}

	form := tview.NewForm()
	form.SetBorder(true).SetTitle(" New transaction ")

	amount := ""
	payeeID := ""
	categoryID := ""
	date := defaultDate()
	notes := ""

	form.AddInputField("Amount", "", 20, nil, func(t string) { amount = t })
	form.AddDropDown("Payee", payeeLabels, 0, func(_ string, index int) {
		if index <= 0 { // "(none)"
			payeeID = ""
			return
		}
		payeeID = payees[index-1].ID
	})
	form.AddDropDown("Category", catLabels, 0, func(_ string, index int) {
		if index <= 0 { // "(none)"
			categoryID = ""
			return
		}
		categoryID = cats[index-1].ID
	})
	form.AddInputField("Date", date, 20, nil, func(t string) { date = t })
	form.AddInputField("Notes", "", 40, nil, func(t string) { notes = t })

	form.AddButton("Add", func() {
		minor, err := parseMoney(amount)
		if err != nil {
			u.flash("amount: " + err.Error())
			return
		}
		tx := client.Transaction{
			Account:  u.curAccount.ID,
			Date:     date,
			Amount:   minor,
			Payee:    payeeID,
			Category: categoryID,
			Notes:    notes,
		}
		u.closeModals()
		u.doAdd(tx)
	})
	form.AddButton("Cancel", func() { u.closeModals() })

	u.pages.AddPage(pageAdd, centered(form, 60, 14), true, true)
	u.app.SetFocus(form)
}

// add creates the transaction then returns the reloaded transactions for the
// current account. It performs no UI work, so tests can exercise the mutation
// path synchronously.
func (u *ui) add(tx client.Transaction) ([]client.Transaction, error) {
	if err := u.api.AddTransaction(context.Background(), u.curAccount.ID, tx); err != nil {
		return nil, err
	}
	return u.api.Transactions(context.Background(), u.curAccount.ID)
}

// doAdd creates the transaction then reloads the current account's transactions,
// off the UI goroutine, applying the result via QueueUpdateDraw.
func (u *ui) doAdd(tx client.Transaction) {
	go func() {
		txs, err := u.add(tx)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.flash("add transaction: " + err.Error())
				return
			}
			u.setTransactions(txs)
		})
	}()
}

// toggleCleared flips the cleared/reconciled flag of the currently-selected
// transaction and refreshes the list. It is the 'space' key handler.
func (u *ui) toggleCleared() {
	if u.api == nil {
		return
	}
	tx, ok := u.selectedTx()
	if !ok {
		return
	}
	u.doSetCleared(tx.ID, !tx.Cleared)
}

// setCleared pushes the new cleared flag via UpdateTransaction (as a JSON bool)
// then returns the reloaded transactions for the current account. Pure of UI
// work so tests can exercise it synchronously.
func (u *ui) setCleared(txID string, cleared bool) ([]client.Transaction, error) {
	if err := u.api.UpdateTransaction(context.Background(), txID, map[string]any{"cleared": cleared}); err != nil {
		return nil, err
	}
	return u.api.Transactions(context.Background(), u.curAccount.ID)
}

// doSetCleared runs setCleared off the UI goroutine and applies the result.
func (u *ui) doSetCleared(txID string, cleared bool) {
	go func() {
		txs, err := u.setCleared(txID, cleared)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.flash("toggle cleared: " + err.Error())
				return
			}
			u.setTransactions(txs)
		})
	}()
}

// confirmDeleteTx opens a confirmation modal for deleting the selected
// transaction. The destructive DeleteTransaction call only runs if the user
// chooses "Delete"; "Cancel" (and Escape) dismiss without any API call.
func (u *ui) confirmDeleteTx() {
	if u.api == nil {
		return
	}
	tx, ok := u.selectedTx()
	if !ok {
		return
	}
	label := tx.Date
	if name := u.resolvePayee(tx.Payee); name != "" {
		label += " " + name
	}
	label += "  " + money(tx.Amount)

	modal := tview.NewModal().
		SetText("Delete this transaction?\n\n" + label).
		AddButtons([]string{"Cancel", "Delete"}).
		SetDoneFunc(func(_ int, buttonLabel string) {
			u.closeModals()
			if buttonLabel == "Delete" {
				u.doDelete(tx.ID)
			}
		})
	u.pages.AddPage(pageConfirm, modal, true, true)
	u.app.SetFocus(modal)
}

// del deletes the transaction then returns the reloaded transactions for the
// current account. Pure of UI work so tests can exercise it synchronously.
func (u *ui) del(txID string) ([]client.Transaction, error) {
	if err := u.api.DeleteTransaction(context.Background(), txID); err != nil {
		return nil, err
	}
	return u.api.Transactions(context.Background(), u.curAccount.ID)
}

// doDelete runs del off the UI goroutine and applies the result.
func (u *ui) doDelete(txID string) {
	go func() {
		txs, err := u.del(txID)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.flash("delete transaction: " + err.Error())
				return
			}
			u.setTransactions(txs)
		})
	}()
}
