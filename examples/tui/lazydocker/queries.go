package main

import (
	"strings"

	"github.com/Waterkyuu/soroi"
	"github.com/Waterkyuu/soroi/examples/tui/internal/panel"
)

// refreshReport preserves the outcome of the last successful command independently of later reads.
type refreshReport struct {
	// verb identifies the Docker command that triggered both invalidations.
	verb string
	// results holds the per-key receipts returned by InvalidateAndWait.
	results []soroi.RefreshResult
}

// result labels only keys targeted by this write, including skipped or failed refreshes.
func (r *refreshReport) result(key string) string {
	if r != nil {
		for _, receipt := range r.results {
			if receipt.Key != key {
				continue
			}
			switch {
			case receipt.Err != nil:
				return panel.Paint(panel.Red, "× Failed")
			case receipt.Refreshed:
				return panel.Paint(panel.Green, "✓ Refreshed")
			default:
				return panel.Paint(panel.Amber, "Skipped")
			}
		}
	}
	return panel.Paint(panel.Muted, "—")
}

// liveState describes a subscribed query without starting a read or changing its freshness.
func liveState[T any](s soroi.Snapshot[T]) string {
	switch {
	case s.Fetching && s.HasData:
		return panel.Paint(panel.Amber, panel.Field("Refreshing", 13))
	case s.Fetching:
		return panel.Paint(panel.Mint, panel.Field("Loading", 13))
	case s.Err != nil:
		return panel.Paint(panel.Red, panel.Field("Error", 13))
	case s.Stale:
		return panel.Paint(panel.Amber, panel.Field("Stale", 13))
	default:
		return panel.Paint(panel.Green, panel.Field("Ready", 13))
	}
}

// queryPanel shows the current handles and the last mutation's receipts side by side.
// Container names are display labels only; receipt matching always uses the full ID.
func (m *manager) queryPanel(list soroi.Snapshot[[]container]) []string {
	report := m.write.Snapshot().Data
	column := "LAST ACTION"
	if m.busy {
		report = nil
		column = "IN PROGRESS"
	} else if report != nil {
		column = "AFTER " + strings.ToUpper(report.verb)
	}
	title := panel.Paint(panel.Blue, panel.Field("QUERIES", 27))
	columns := panel.Field("SUBSCRIPTION", 19) + panel.Field("LIVE STATE", 13)
	active := panel.Paint(panel.Mint, panel.Field("● Subscribed", 19))
	inactive := panel.Paint(panel.Muted, panel.Field("○ Unsubscribed", 19)+panel.Field("—", 13))
	rows := []string{
		"   " + title + panel.Paint(panel.Muted, columns) + panel.Paint(panel.Blue, column),
		"   " + panel.Field("containers", 27) + active + liveState(list) + report.result("containers"),
	}
	// Keep nearby subscriptions visible without allocating handles for inactive containers.
	capacity := 5
	if m.page.Height < 33 {
		capacity = 3
	}
	start := max(0, min(m.page.Cursor+1, len(list.Data))-capacity)
	end := min(len(list.Data), start+capacity)
	for _, row := range list.Data[start:end] {
		state := inactive
		if m.stats != nil && m.selected == row.ID {
			state = active + liveState(m.stats.Snapshot())
		}
		name := "   " + panel.Field("stats/"+row.Names, 26) + " "
		rows = append(rows, name+state+report.result("stats/"+row.ID))
	}
	return rows
}
