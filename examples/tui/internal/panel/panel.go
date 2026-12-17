// Package panel lays out the two terminal dashboards in the benchmark console's Night Owl palette.
package panel

import (
	"image/color"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// Mint highlights the current section.
	Mint = "127;219;202"
	// Blue identifies interactive controls and the whale.
	Blue = "112;190;255"
	// Violet marks the GitHub dashboard.
	Violet = "195;166;255"
	// Green signals a healthy resource.
	Green = "173;219;103"
	// Amber identifies pending changes and stale data.
	Amber = "255;203;139"
	// Red highlights failures that require attention.
	Red = "255;113;133"
	// Muted separates metadata from primary labels.
	Muted = "135;166;190"
	// White is the default text color on dark terminals.
	White = "222;232;245"
)

// Paint colors a span without resetting the background of a selected row.
func Paint(rgb, text string) string { return "\x1b[38;2;" + rgb + "m" + text + "\x1b[39m" }

// Clean keeps backend output on one line, even when a name contains terminal escapes.
func Clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, ansi.Strip(text))
}

// Field fits untrusted text into a fixed number of terminal columns.
func Field(text string, width int) string {
	return pad(ansi.Truncate(Clean(text), width, "…"), width)
}

// pad preserves ANSI spans when aligning a styled row.
func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

// Change delivers the command for the next notification on a live subscription.
type Change tea.Cmd

// Watch wakes Bubble Tea on a query update and stops when its owner closes the handle.
func Watch[T any](updates <-chan T) tea.Cmd {
	return func() tea.Msg {
		if _, ok := <-updates; !ok {
			return nil
		}
		return Change(Watch(updates))
	}
}

// Page separates the scrollable resource list from the selected resource's details.
type Page struct {
	// Width is the terminal's current column count.
	Width int
	// Height includes the two fixed footer rows.
	Height int
	// Title names the active tool.
	Title string
	// Accent identifies the tool in its header and selection.
	Accent string
	// Summary reports query activity or the current polling policy.
	Summary string
	// Activity optionally shows live request counts above the table.
	Activity string
	// Columns names the fields in each row.
	Columns string
	// Rows holds aligned, styled resource data.
	Rows []string
	// Cursor selects a row by its position in the full list.
	Cursor int
	// Section optionally displays a second table above the resource details.
	Section []string
	// Detail contains the selected resource's status and measurements.
	Detail []string
	// Art is a terminal character drawing with no image protocol dependencies.
	Art []string
	// Notice reports the outcome of an operation or a confirmation prompt.
	Notice string
	// Keys lists actions available on this screen.
	Keys string
}

// View keeps the cursor and controls visible while clipping long rows and collapsing artwork on small screens.
func (p Page) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	view.BackgroundColor = color.RGBA{R: 1, G: 19, B: 34, A: 255}
	view.ForegroundColor = color.RGBA{R: 222, G: 232, B: 245, A: 255}
	if p.Width < 80 || p.Height < 24 {
		view.Content = ansi.Truncate("Resize to 80 x 24 or larger  /  q quit", max(1, p.Width), "")
		return view
	}
	w := min(112, p.Width-4)
	title := Paint(p.Accent, "soroi") + "  /  \x1b[1m" + p.Title + "\x1b[22m"
	rule := Paint("53;83;108", strings.Repeat("─", w))
	lines := []string{"", pad(title, w-ansi.StringWidth(p.Summary)) + p.Summary}
	if p.Activity != "" {
		if p.Height == 24 {
			lines = lines[1:]
		}
		lines = append(lines, p.Activity)
	}
	lines = append(lines, rule, Paint(Muted, "   "+p.Columns))
	// Reserve the detail pane and controls before allocating rows to the list.
	n := min(max(5, len(p.Rows)), 12, p.Height-len(lines)-17)
	if len(p.Section) > 0 {
		n = min(n, max(3, p.Height-len(lines)-18-len(p.Section)))
	}
	start := max(0, p.Cursor-n+1)
	for i := start; i < start+n; i++ {
		line := ""
		if i < len(p.Rows) {
			line = "   " + p.Rows[i]
			if i == p.Cursor {
				line = "\x1b[48;2;19;52;78m" + pad(Paint(p.Accent, " ▸ ")+p.Rows[i], w) + "\x1b[49m"
			}
		}
		lines = append(lines, line)
	}
	lines = append(lines, rule)
	if len(p.Section) > 0 {
		lines = append(lines, p.Section...)
		lines = append(lines, rule)
	}
	room := min(14, p.Height-len(lines)-4)
	for i := range room {
		line := ""
		if i < len(p.Detail) {
			line = p.Detail[i]
		}
		y := i - (room-len(p.Art))/2
		if room >= len(p.Art) && y >= 0 && y < len(p.Art) {
			x := w - 31
			line = pad(ansi.Truncate(line, x-2, "…"), x) + p.Art[y]
		}
		lines = append(lines, line)
	}
	lines = append(lines, rule, p.Notice, p.Keys)
	for i, line := range lines {
		lines[i] = "  " + ansi.Truncate(line, w, "…") + "\x1b[0m"
	}
	view.Content = strings.Join(lines, "\n")
	return view
}

// Key highlights a keyboard shortcut beside its action.
func Key(key, label string) string {
	return Paint(Blue, key) + " " + label
}
