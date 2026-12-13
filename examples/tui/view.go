package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// count groups the measured counters for display in both output modes.
func count[N int | uint64](n N) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// summary keeps the total load count next to the number of consumers that shared it.
func (r report) summary() string {
	unit := " loads"
	if r.loads == 1 {
		unit = " load"
	}
	return count(r.synced) + " lights   /   " + count(r.merged) + " merged   /   " +
		count(r.loads) + unit + "   /   " + fmt.Sprint(r.discards) + " discarded"
}

// View adapts the projection to the terminal without affecting the source or subscriptions.
func (m *model) View() tea.View {
	screen := tea.NewView(m.render())
	screen.AltScreen = true
	return screen
}

// render reserves a fixed number of rows for controls and source status.
func (m *model) render() string {
	if m.headless || m.width < 1 || m.height < 1 {
		return ""
	}
	if m.width < 70 || m.height < 20 {
		return ansi.Truncate("Swarm needs 70x20  /  q quit", m.width, "")
	}
	const (
		// mint highlights live source state and the current command.
		mint = "\033[1;38;5;86m"
		// purple identifies the show and keyboard controls.
		purple = "\033[1;38;5;147m"
		// dim separates the projection from the measured values.
		dim = "\033[38;5;103m"
		// reset restores the terminal palette between sections.
		reset = "\033[0m"
	)
	w := min(m.width-4, 148)
	h := min(m.height-9, 44)
	status, ink := "LIVE", mint
	keys := "[space] push   [x] cut feed   [r] race   [q] quit"
	switch {
	case m.report.offline:
		status, ink = "OFFLINE", "\033[1;38;5;221m"
		keys = "[x] restore feed   [q] quit"
	case m.busy:
		status = "SYNCING"
	}
	if m.demo {
		keys = "AUTO REPLAY   /   [q] quit"
	}
	name := [...]string{"SATURN", "HELIX", "HEART", "VORTEX"}[m.report.shape]
	title := purple + "soroi" + reset + "  /  SWARM  /  " + dim + "Bubble Tea" + reset
	right := name + "   " + ink + status + reset
	gap := strings.Repeat(" ", w-ansi.StringWidth(title)-ansi.StringWidth(right))
	line := dim + strings.Repeat("─", w) + reset
	return "\n  " + title + gap + right + "\n  " + line + "\n  " +
		ink + m.report.summary() + reset + "\n" + m.sky(w, h) +
		"\n  " + ink + m.report.note + reset + "\n  " + line + "\n  " + purple + keys + reset
}
