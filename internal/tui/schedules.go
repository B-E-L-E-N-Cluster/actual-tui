package tui

import (
	"context"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/client"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// setSchedules renders the schedules table: a header row plus one row per
// schedule (Name / Next date / Amount). Payee and account IDs are resolved to
// human-readable names via the ui's lookup maps when available. Rendering is
// synchronous so tests can call it directly. An empty list shows an
// empty-state line rather than a blank pane.
func (u *ui) setSchedules(scheds []client.Schedule) {
	t := u.schedules
	t.Clear()

	if len(scheds) == 0 {
		u.renderSchedulesMessage("No schedules defined.")
		return
	}

	t.SetCell(0, 0, headerCell("NAME"))
	t.SetCell(0, 1, headerCell("NEXT"))
	t.SetCell(0, 2, headerCell("PAYEE"))
	t.SetCell(0, 3, headerCell("AMOUNT").SetAlign(tview.AlignRight))
	t.SetFixed(1, 0)

	for i, s := range scheds {
		name := s.Name
		if name == "" {
			name = s.ID
		}
		t.SetCell(i+1, 0, tview.NewTableCell(name).SetReference(s))
		t.SetCell(i+1, 1, tview.NewTableCell(s.NextDate))
		t.SetCell(i+1, 2, tview.NewTableCell(u.resolvePayee(s.Payee)))
		t.SetCell(i+1, 3, tview.NewTableCell(money(s.Amount)).SetAlign(tview.AlignRight))
	}
	t.Select(1, 0)
}

// renderSchedulesMessage clears the schedules table and shows a single
// informational line in place of rows (empty/loading/error states).
func (u *ui) renderSchedulesMessage(msg string) {
	t := u.schedules
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell(msg).
		SetSelectable(false).
		SetTextColor(tcell.ColorYellow))
}

// renderSchedulesError shows an error line in the schedules pane when loading
// fails (rather than crashing or leaving stale data).
func (u *ui) renderSchedulesError(err error) {
	t := u.schedules
	t.Clear()
	t.SetCell(0, 0, tview.NewTableCell("Error loading schedules: "+err.Error()).
		SetSelectable(false).
		SetTextColor(tcell.ColorRed))
}

// openSchedules switches to the schedules view and loads the schedule list off
// the UI goroutine, applying the result via QueueUpdateDraw. With a nil api
// (tests) it only switches the view. The 'S' key handler.
func (u *ui) openSchedules() {
	u.switchTo(pageSchedules)
	if u.api == nil {
		return
	}
	u.renderSchedulesMessage("Loading schedules…")
	go func() {
		scheds, err := u.api.Schedules(context.Background())
		u.app.QueueUpdateDraw(func() {
			if err != nil {
				u.renderSchedulesError(err)
				u.flash("load schedules: " + err.Error())
				return
			}
			u.setSchedules(scheds)
		})
	}()
}
