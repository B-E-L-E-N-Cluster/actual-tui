// Package tui implements a full-screen, k9s-style terminal UI for Actual Budget
// using rivo/tview on top of gdamore/tcell. It presents three views — accounts,
// transactions, and budget — over a ClientAPI abstraction so it can be exercised
// headlessly against a fake data source in tests.
package tui

import (
	"context"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// ClientAPI is the subset of the data layer the TUI depends on. *client.Client
// satisfies it. Decoupling from the concrete client lets tests inject canned
// data with no network or subprocess.
type ClientAPI interface {
	Accounts(ctx context.Context) ([]client.Account, error)
	Transactions(ctx context.Context, accountID string) ([]client.Transaction, error)
	BudgetMonth(ctx context.Context, month string) (client.BudgetMonth, error)
	Categories(ctx context.Context) ([]client.Category, error)
	Payees(ctx context.Context) ([]client.Payee, error)
	AddTransaction(ctx context.Context, accountID string, tx client.Transaction) error
	UpdateTransaction(ctx context.Context, txID string, fields map[string]any) error
	DeleteTransaction(ctx context.Context, txID string) error
	SetBudgetAmount(ctx context.Context, month, categoryID string, amountCents int64) error
	SetBudgetCarryover(ctx context.Context, month, categoryID string, flag bool) error
	Schedules(ctx context.Context) ([]client.Schedule, error)
}

// page names for the body Pages primitive.
const (
	pageAccounts     = "accounts"
	pageTransactions = "transactions"
	pageBudget       = "budget"
	pageSchedules    = "schedules"
	pageHelp         = "help"
	pageCategorize   = "categorize"
	pageAdd          = "add"
	pageBudgetEdit   = "budgetEdit"
	pageConfirm      = "confirm"
)

// ui holds all the tview primitives and view state. It is constructed by newUI
// and driven either by Run (real event loop) or directly by tests (which call
// the setX/applyX methods and app.Draw on a SimulationScreen).
type ui struct {
	app    *tview.Application
	api    ClientAPI
	pages  *tview.Pages
	header *tview.TextView
	status *tview.TextView
	search *tview.InputField
	layout *tview.Flex

	accounts     *tview.Table
	transactions *tview.Table
	budget       *tview.Table
	schedules    *tview.Table

	// view state
	contextLabel string // e.g. "Context: <server> · Budget: <syncID>"
	accountList  []client.Account
	curAccount   client.Account
	allTx        []client.Transaction
	month        string

	// carryover holds the locally-tracked carryover (rollover) flag per category
	// ID. The budget-month data does not include the current carryover state, so
	// the 'x' toggle flips this local view and pushes it to the server via
	// SetBudgetCarryover. It is best-effort UI state, not authoritative.
	carryover map[string]bool

	// id→name lookup maps, populated lazily on first account open and reused
	// across all accounts. Built from Categories/Payees API calls; if those
	// fail the maps remain nil and IDs are shown as-is (non-fatal fallback).
	payeeByID map[string]string
	catByID   map[string]string
}

// newUI builds the full primitive tree. api may be nil for tests that populate
// the tables directly via setAccounts/setTransactions/setBudget.
func newUI(api ClientAPI) *ui {
	u := &ui{
		app:    tview.NewApplication(),
		api:    api,
		pages:  tview.NewPages(),
		header: tview.NewTextView().SetDynamicColors(true),
		status: tview.NewTextView().SetDynamicColors(true),
		search: tview.NewInputField(),
		month:  defaultMonth(),

		carryover: make(map[string]bool),
	}

	u.renderHeader()
	u.setStatus(pageAccounts)

	u.search.SetLabel("/").SetFieldWidth(0)

	u.accounts = newTable()
	u.transactions = newTable()
	u.budget = newTable()
	u.schedules = newTable()

	u.pages.AddPage(pageAccounts, u.accounts, true, true)
	u.pages.AddPage(pageTransactions, u.transactions, true, false)
	u.pages.AddPage(pageBudget, u.budget, true, false)
	u.pages.AddPage(pageSchedules, u.schedules, true, false)

	u.layout = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(u.header, 1, 0, false).
		AddItem(u.pages, 0, 1, true).
		AddItem(u.status, 1, 0, false)

	u.wireAccountSelection()
	u.app.SetInputCapture(u.inputCapture)

	return u
}

// newTable returns a Table configured the way every view wants it: no borders,
// selectable rows but not columns, with a fixed (non-scrolling) header row.
func newTable() *tview.Table {
	return tview.NewTable().
		SetBorders(false).
		SetSelectable(true, false).
		SetFixed(1, 0)
}

// setStatus updates the bottom command bar to the key hints for the given page.
func (u *ui) setStatus(page string) {
	switch page {
	case pageTransactions:
		u.status.SetText("[ a:accounts  t:transactions  b:budget  /:search  c:categorize  n:new  space:clear  d:delete  ?:help  q:quit ]")
	case pageBudget:
		u.status.SetText("[ a:accounts  t:transactions  b:budget  [:prev  ]:next  e:edit  x:carryover  S:schedules  ?:help  q:quit ]")
	case pageSchedules:
		u.status.SetText("[ a:accounts  t:transactions  b:budget  S:schedules  ?:help  q:quit ]")
	default:
		u.status.SetText("[ a:accounts  t:transactions  b:budget  enter:open  S:schedules  ?:help  q:quit ]")
	}
}

// setContext sets the context label shown on the left of the header (the active
// server/budget) and re-renders the header.
func (u *ui) setContext(label string) {
	u.contextLabel = label
	u.renderHeader()
}

// renderHeader draws the persistent header: the context label (or the app name
// when none is set) on the left, followed by the view tabs and help hint.
func (u *ui) renderHeader() {
	left := "[::b]Actual[::-]"
	if u.contextLabel != "" {
		left = "[::b]" + tview.Escape(u.contextLabel) + "[::-]"
	}
	u.header.SetText(left + "   [yellow]<a>[-]ccounts  [yellow]<t>[-]ransactions  [yellow]<b>[-]udget      [yellow]?[-] help")
}

// switchTo changes the visible body page and refreshes the status bar.
func (u *ui) switchTo(page string) {
	u.pages.SwitchToPage(page)
	u.setStatus(page)
}

// inputCapture is the global key handler. It is careful NOT to swallow keys that
// belong to a focused input field, form, or modal — otherwise typing 'a'/'q'/etc.
// into a search box or the add form would be eaten.
func (u *ui) inputCapture(ev *tcell.EventKey) *tcell.EventKey {
	// A modal page is open (help / categorize / add). Intercept the keys that
	// dismiss it (Escape always; '?' toggles help closed); otherwise let the
	// modal's own widgets handle the event.
	if u.modalOpen() {
		if ev.Key() == tcell.KeyEscape {
			u.closeModals()
			return nil
		}
		if ev.Key() == tcell.KeyRune && ev.Rune() == '?' && u.pages.HasPage(pageHelp) {
			u.closeModals()
			return nil
		}
		return ev
	}

	// No modal: if a text input or form has focus (e.g. the search field),
	// defer entirely so typed characters are not swallowed by global nav keys.
	if u.editing() {
		return ev
	}

	switch ev.Key() {
	case tcell.KeyEscape:
		// no-op at top level
		return nil
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			u.app.Stop()
			return nil
		case 'a':
			u.switchTo(pageAccounts)
			return nil
		case 't':
			u.openSelectedAccount()
			return nil
		case 'b':
			u.switchTo(pageBudget)
			return nil
		case 'S':
			u.openSchedules()
			return nil
		case '?':
			u.showHelp()
			return nil
		}
		// view-specific rune keys
		front, _ := u.pages.GetFrontPage()
		switch front {
		case pageTransactions:
			switch ev.Rune() {
			case '/':
				u.focusSearch()
				return nil
			case 'c':
				u.showCategorize()
				return nil
			case 'n':
				u.showAddForm()
				return nil
			case ' ':
				u.toggleCleared()
				return nil
			case 'd':
				u.confirmDeleteTx()
				return nil
			}
		case pageBudget:
			switch ev.Rune() {
			case '[':
				u.changeMonth(-1)
				return nil
			case ']':
				u.changeMonth(1)
				return nil
			case 'e':
				u.showBudgetEdit()
				return nil
			case 'x':
				u.toggleCarryover()
				return nil
			}
		}
	}
	return ev
}

// editing reports whether the currently focused primitive is a text input or
// form, in which case global key handling must defer to it.
func (u *ui) editing() bool {
	switch u.app.GetFocus().(type) {
	case *tview.InputField, *tview.Form, *tview.DropDown, *tview.Button:
		return true
	}
	return false
}

// modalPages lists every overlay/modal page name. Kept in one place so
// modalOpen and closeModals never drift apart (a missing entry in modalOpen lets
// the global handler eat the modal's keys; a missing entry in closeModals leaves
// the overlay un-dismissable by Escape).
var modalPages = []string{pageHelp, pageCategorize, pageAdd, pageBudgetEdit, pageConfirm}

// modalOpen reports whether a modal/overlay page is currently shown.
func (u *ui) modalOpen() bool {
	for _, name := range modalPages {
		if u.pages.HasPage(name) {
			return true
		}
	}
	return false
}

// closeModals removes any open modal/overlay pages and restores focus to the body.
func (u *ui) closeModals() {
	for _, name := range modalPages {
		if u.pages.HasPage(name) {
			u.pages.RemovePage(name)
		}
	}
	u.app.SetFocus(u.pages)
}

// flash shows a transient error message in the status bar. The next page switch
// restores the normal key hints.
func (u *ui) flash(msg string) {
	u.status.SetText("[red]" + tview.Escape(msg))
}

// flashInfo shows a transient, non-error status message (e.g. "Syncing…").
func (u *ui) flashInfo(msg string) {
	u.status.SetText("[aqua]" + tview.Escape(msg))
}

// showHelp opens a centered modal listing the key bindings.
func (u *ui) showHelp() {
	const help = `Actual TUI — key bindings

  a            accounts view
  t            transactions view
  b            budget view
  S            schedules view

Accounts
  enter        open selected account's transactions

Transactions
  /            search payee/notes
  c            categorize selected transaction
  n            add a new transaction
  space        toggle cleared/reconciled flag
  d            delete selected transaction (confirms first)

Budget
  [            previous month
  ]            next month
  e            edit budgeted amount (in euros)
  x            toggle carryover/rollover

  ?            toggle this help
  esc          close modal / cancel
  q            quit`

	modal := tview.NewModal().
		SetText(help).
		AddButtons([]string{"Close"}).
		SetDoneFunc(func(int, string) { u.closeModals() })
	u.pages.AddPage(pageHelp, modal, true, true)
	u.app.SetFocus(modal)
}

// centered wraps a primitive in a fixed-size box centered on screen, suitable
// for use as an overlay page over the main body.
func centered(p tview.Primitive, width, height int) tview.Primitive {
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(p, height, 1, true).
			AddItem(nil, 0, 1, false), width, 1, true).
		AddItem(nil, 0, 1, false)
}

// Run starts the blocking tview event loop. A syncing indicator is shown
// immediately and the initial data load runs off the UI goroutine, applying its
// result (or an in-UI error) via QueueUpdateDraw; subsequent reloads triggered
// by user actions follow the same pattern to stay on the UI goroutine.
func Run(ctx context.Context, api ClientAPI) error {
	return RunWithContext(ctx, api, "")
}

// RunWithContext is like Run but also sets the header's context label (e.g. the
// active server/budget), per the k9s-style layout. An empty contextLabel falls
// back to the plain app name.
func RunWithContext(ctx context.Context, api ClientAPI, contextLabel string) error {
	u := newUI(api)
	if contextLabel != "" {
		u.setContext(contextLabel)
	}

	// Show a syncing indicator immediately, then load data off the UI goroutine
	// so the first paint is instant instead of blocking on the CLI subprocess.
	// A load failure is rendered in-UI (status bar + accounts pane) rather than
	// aborting startup, so the user can read the now-full error message.
	u.renderAccountsMessage("Syncing with Actual… (loading accounts)")
	u.flashInfo("Syncing…")
	initialMonth := u.month // captured before the loop so the goroutine never races changeMonth
	go func() {
		accts, err := api.Accounts(ctx)
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.renderAccountsError(err)
				u.flash("load accounts: " + err.Error())
				return
			}
			u.setAccounts(accts)
			u.setStatus(pageAccounts)
		})
		// Initial budget load for the default month. A failure is shown in the
		// budget pane (not silently swallowed) so a parse/CLI error is visible
		// when the user navigates there.
		bm, berr := api.BudgetMonth(ctx, initialMonth)
		u.app.QueueUpdateDraw(func() {
			if berr != nil {
				u.renderBudgetError(berr)
				return
			}
			u.setBudget(bm)
		})
	}()

	return u.app.SetRoot(u.layout, true).EnableMouse(true).Run()
}
