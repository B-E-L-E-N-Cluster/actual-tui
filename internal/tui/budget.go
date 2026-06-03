package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// setBudget stores the active month and renders the budget table: a title row
// with the month, a header row, then per-group/per-category rows showing
// Budgeted / Spent / Balance. Rendering is synchronous for testability.
func (u *ui) setBudget(bm client.BudgetMonth) {
	u.month = bm.Month
	t := u.budget
	t.Clear()

	title := tview.NewTableCell(fmt.Sprintf("Budget — %s", bm.Month)).
		SetSelectable(false).
		SetAttributes(tcell.AttrBold).
		SetTextColor(tcell.ColorAqua)
	t.SetCell(0, 0, title)

	t.SetCell(1, 0, headerCell("CATEGORY"))
	t.SetCell(1, 1, headerCell("BUDGETED").SetAlign(tview.AlignRight))
	t.SetCell(1, 2, headerCell("SPENT").SetAlign(tview.AlignRight))
	t.SetCell(1, 3, headerCell("BALANCE").SetAlign(tview.AlignRight))

	row := 2
	for _, g := range bm.CategoryGroups {
		t.SetCell(row, 0, tview.NewTableCell(g.Name).
			SetSelectable(false).
			SetTextColor(tcell.ColorYellow).
			SetAttributes(tcell.AttrBold))
		row++
		for _, c := range g.Categories {
			// The whole BudgetCategory is stored as the row reference so the 'e'
			// (edit) and 'x' (carryover) handlers can recover its ID and current
			// budgeted amount. Group/title/header rows are non-selectable, so the
			// selection only ever lands on a category row carrying a reference.
			name := "  " + c.Name
			if u.carryover[c.ID] {
				name += " ↻" // rollover indicator
			}
			t.SetCell(row, 0, tview.NewTableCell(name).SetReference(c))
			t.SetCell(row, 1, tview.NewTableCell(money(c.Budgeted)).SetAlign(tview.AlignRight))
			t.SetCell(row, 2, tview.NewTableCell(money(c.Spent)).SetAlign(tview.AlignRight))
			t.SetCell(row, 3, tview.NewTableCell(money(c.Balance)).SetAlign(tview.AlignRight))
			row++
		}
	}
	t.SetFixed(2, 0)
}

// renderBudgetError shows an error line in the budget pane (rather than leaving
// stale data) when loading/parsing budget data fails.
func (u *ui) renderBudgetError(err error) {
	t := u.budget
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell("Error loading budget: "+err.Error()).
		SetSelectable(false).
		SetTextColor(tcell.ColorRed))
}

// changeMonth shifts the active month by delta months and reloads via the API.
// With a nil api (tests) it only adjusts the stored month string.
func (u *ui) changeMonth(delta int) {
	u.month = shiftMonth(u.month, delta)
	if u.api == nil {
		return
	}
	month := u.month
	go func() {
		bm, err := u.api.BudgetMonth(context.Background(), month)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.renderBudgetError(err)
				u.flash("load budget: " + err.Error())
				return
			}
			u.setBudget(bm)
		})
	}()
}

// selectedBudgetCategory returns the BudgetCategory referenced by the currently
// selected budget row, if any. Non-category rows (the title, header, and group
// rows) carry no reference, so this only ever returns a real category.
func (u *ui) selectedBudgetCategory() (client.BudgetCategory, bool) {
	row, _ := u.budget.GetSelection()
	cell := u.budget.GetCell(row, 0)
	if cell == nil {
		return client.BudgetCategory{}, false
	}
	c, ok := cell.GetReference().(client.BudgetCategory)
	return c, ok
}

// showBudgetEdit opens a centered form to edit the budgeted amount (in euros)
// for the selected category. The decimal input is converted to integer cents and
// pushed via SetBudgetAmount, then the month is reloaded. The 'e' key handler.
func (u *ui) showBudgetEdit() {
	if u.api == nil {
		return
	}
	cat, ok := u.selectedBudgetCategory()
	if !ok {
		u.flash("select a category first")
		return
	}

	form := tview.NewForm()
	form.SetBorder(true).SetTitle(fmt.Sprintf(" Budget: %s ", cat.Name))

	// Prefill the field with the current budgeted amount (cents → euros).
	amount := money(cat.Budgeted)
	form.AddInputField("Amount (€)", amount, 20, nil, func(t string) { amount = t })
	form.AddButton("Save", func() {
		cents, err := parseMoney(amount)
		if err != nil {
			u.flash("amount: " + err.Error())
			return
		}
		u.closeModals()
		u.doSetBudgetAmount(cat.ID, cents)
	})
	form.AddButton("Cancel", func() { u.closeModals() })

	u.pages.AddPage(pageBudgetEdit, centered(form, 50, 8), true, true)
	u.app.SetFocus(form)
}

// setBudgetAmount pushes the new budgeted amount (in cents) for the month's
// category, then returns the reloaded budget month. Pure of UI work so tests can
// exercise it synchronously.
func (u *ui) setBudgetAmount(categoryID string, cents int64) (client.BudgetMonth, error) {
	if err := u.api.SetBudgetAmount(context.Background(), u.month, categoryID, cents); err != nil {
		return client.BudgetMonth{}, err
	}
	return u.api.BudgetMonth(context.Background(), u.month)
}

// doSetBudgetAmount runs setBudgetAmount off the UI goroutine and applies the
// reloaded month.
func (u *ui) doSetBudgetAmount(categoryID string, cents int64) {
	go func() {
		bm, err := u.setBudgetAmount(categoryID, cents)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.flash("set budget: " + err.Error())
				return
			}
			u.setBudget(bm)
		})
	}()
}

// toggleCarryover flips the locally-tracked carryover flag for the selected
// category and pushes it to the server. The budget-month data does not report
// the current carryover state, so the flag is tracked in u.carryover and the new
// value is its negation. The 'x' key handler.
func (u *ui) toggleCarryover() {
	if u.api == nil {
		return
	}
	cat, ok := u.selectedBudgetCategory()
	if !ok {
		u.flash("select a category first")
		return
	}
	next := !u.carryover[cat.ID]
	u.doSetCarryover(cat.ID, next)
}

// setCarryover pushes the carryover flag for the month's category and, on
// success, records it locally, then returns the reloaded budget month. Pure of
// UI work so tests can exercise it synchronously.
func (u *ui) setCarryover(categoryID string, flag bool) (client.BudgetMonth, error) {
	if err := u.api.SetBudgetCarryover(context.Background(), u.month, categoryID, flag); err != nil {
		return client.BudgetMonth{}, err
	}
	u.carryover[categoryID] = flag
	return u.api.BudgetMonth(context.Background(), u.month)
}

// doSetCarryover runs setCarryover off the UI goroutine and applies the reloaded
// month (which re-renders the rollover indicator).
func (u *ui) doSetCarryover(categoryID string, flag bool) {
	go func() {
		bm, err := u.setCarryover(categoryID, flag)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.flash("set carryover: " + err.Error())
				return
			}
			u.setBudget(bm)
		})
	}()
}

// defaultMonth returns the current calendar month as YYYY-MM.
func defaultMonth() string {
	return time.Now().Format("2006-01")
}

// defaultDate returns today as YYYY-MM-DD.
func defaultDate() string {
	return time.Now().Format("2006-01-02")
}

// shiftMonth adds delta months to a YYYY-MM string, returning the new YYYY-MM.
// If the input does not parse, it falls back to the current month.
func shiftMonth(month string, delta int) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		t = time.Now()
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}
