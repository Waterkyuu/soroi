package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi/examples/tui/internal/panel"
)

// outcome gives terminal states both a label and a color.
func outcome(status, conclusion string) string {
	switch conclusion {
	case "success":
		return panel.Paint(panel.Green, "✓ Passed")
	case "failure", "timed_out":
		return panel.Paint(panel.Red, "× Failed")
	case "":
		if status == "in_progress" {
			return panel.Paint(panel.Mint, "● Running")
		}
		return panel.Paint(panel.Amber, "○ "+panel.Clean(status))
	default:
		return panel.Paint(panel.Muted, "– "+panel.Clean(conclusion))
	}
}

// activity shows the executor snapshot independently of the cumulative client counters.
func (m *monitor) activity() string {
	stats := m.budget.Stats()
	active := fmt.Sprintf("Active %d/%d   ", stats.Active, maxConcurrent)
	active += strings.Repeat("██ ", stats.Active)
	active = panel.Paint(
		panel.Mint,
		active,
	) + panel.Paint(
		panel.Muted,
		strings.Repeat("░░ ", maxConcurrent-stats.Active),
	)
	queued := fmt.Sprintf("Queued %-3d ", stats.Queued)
	slots := min(12, len(m.repos)+1)
	filled := min(slots, stats.Queued)
	queued += strings.Repeat("▰ ", filled)
	queued = panel.Paint(panel.Amber, queued) + panel.Paint(panel.Muted, strings.Repeat("· ", slots-filled))
	return active + "     " + queued
}

// View renders each repository independently so an unavailable project cannot hide a healthy one.
func (m *monitor) View() tea.View {
	p := m.page
	p.Title, p.Accent, p.Art = "GitHub Actions", panel.Violet, octocat()
	poll := "manual"
	if m.interval > 0 {
		poll = "poll " + m.interval.String()
	}
	stats := m.client.Stats()
	counts := fmt.Sprintf("%d loads   /   cache hits %d", stats.Loads, stats.CacheHits)
	summary := fmt.Sprintf("%d repos   /   %s   /   ", len(m.repos), poll)
	if p.Width < 90 {
		summary = poll + "   /   "
	}
	p.Summary = panel.Paint(panel.Muted, summary) + panel.Paint(panel.Mint, counts)
	p.Activity = m.activity()
	language := ""
	if m.repos[0].language != "" {
		language = "LANG    "
	}
	p.Columns = panel.Field(
		"REPOSITORY",
		26,
	) + language + panel.Field(
		"WORKFLOW",
		18,
	) + panel.Field(
		"BRANCH",
		12,
	) + "RESULT"
	states := m.runs.Snapshot()
	for i, state := range states {
		repo := m.repos[i]
		row := panel.Field(repo.name, 25) + " "
		if repo.language != "" {
			shade := panel.Blue
			if repo.language == "Rust" {
				shade = panel.Amber
			}
			row += panel.Paint(shade, panel.Field(repo.language, 8))
		}
		value, _ := state.Data.(run)
		switch {
		case !state.HasData && state.Err != nil:
			row += panel.Paint(panel.Red, panel.Clean(state.Err.Error()))
		case !state.HasData && m.reading[repo.name].Load():
			row += panel.Paint(panel.Mint, "● Reading GitHub")
		case !state.HasData:
			row += panel.Paint(panel.Muted, "○ Waiting for slot")
		case value.ID == 0:
			row += panel.Paint(panel.Muted, "No push workflows")
		default:
			row += panel.Field(value.Name, 17) + " " + panel.Paint(panel.Muted, panel.Field(value.Branch, 11)+" ")
			row += outcome(value.Status, value.Conclusion)
		}
		if state.Err != nil && state.HasData {
			row += panel.Paint(panel.Amber, "  stale")
		} else if state.Fetching && state.HasData {
			row += panel.Paint(panel.Mint, "  ↻")
		}
		p.Rows = append(p.Rows, row)
	}
	state := states[p.Cursor]
	current, _ := state.Data.(run)
	p.Detail = []string{"", panel.Paint(panel.Violet, "LATEST PUSH") + "   " + panel.Clean(m.repos[p.Cursor].name), ""}
	p.Keys = panel.Key("↑↓", "repository") + "    " + panel.Key("enter", "details")
	p.Keys += "    " + panel.Key("r", "refresh") + "    " + panel.Key("q", "quit")
	if p.Notice == "" {
		p.Notice = panel.Paint(panel.Muted, "GitHub REST API   /   Watching the latest push in each repository")
	}
	switch {
	case m.jobs != nil:
		m.showJobs(&p, m.expanded)
	case current.ID != 0:
		revision := panel.Clean(current.SHA[:min(8, len(current.SHA))])
		p.Detail = append(
			p.Detail,
			panel.Paint(panel.Muted, "Workflow     ")+panel.Clean(current.Name)+fmt.Sprintf("  #%d", current.Number),
			panel.Paint(panel.Muted, "Status       ")+outcome(current.Status, current.Conclusion),
			panel.Paint(panel.Muted, "Branch       ")+panel.Clean(current.Branch),
			panel.Paint(panel.Muted, "Revision     ")+panel.Paint(panel.Mint, revision),
			panel.Paint(panel.Muted, "Updated      ")+current.Updated.Local().Format("02 Jan 2006  15:04:05 MST"),
			"",
			panel.Paint(panel.Violet, "↵ Open jobs")+"   "+panel.Paint(panel.Muted, "Only the selected run is loaded"),
		)
	case state.Err == nil && !state.HasData:
		p.Detail = append(p.Detail, "Waiting for GitHub…")
	case state.Err == nil:
		p.Detail = append(p.Detail, "No push runs available")
	}
	if state.Err != nil {
		p.Notice = panel.Paint(panel.Red, panel.Clean(state.Err.Error()))
	}
	return p.View()
}

// showJobs scrolls through the returned checks without issuing additional reads.
func (m *monitor) showJobs(p *panel.Page, r run) {
	s := m.jobs.Snapshot()
	p.Keys = panel.Key("↑↓", "scroll jobs") + "    " + panel.Key("esc", "repositories")
	p.Keys += "    " + panel.Key("r", "refresh") + "    " + panel.Key("q", "quit")
	p.Detail = []string{panel.Paint(panel.Violet, fmt.Sprintf("JOBS   /   %s #%d", panel.Clean(r.Name), r.Number)), ""}
	count := len(s.Data)
	offset := max(0, min(m.offset, count-jobsPerPage))
	for i, j := range s.Data[offset:] {
		if i >= jobsPerPage {
			break
		}
		p.Detail = append(
			p.Detail,
			panel.Field(j.Name, min(39, max(29, p.Width-51)))+"  "+outcome(j.Status, j.Conclusion),
		)
	}
	p.Notice = panel.Paint(
		panel.Muted,
		fmt.Sprintf(
			"Jobs %d–%d of %d   /   Updated %s",
			offset+1,
			min(count, offset+jobsPerPage),
			count,
			s.UpdatedAt.Format("15:04:05"),
		),
	)
	if count == 0 {
		p.Notice = "No jobs available yet"
	}
	if s.Fetching {
		p.Notice = panel.Paint(panel.Mint, "Reading jobs from GitHub…")
	}
	if s.Err != nil {
		p.Notice = panel.Paint(panel.Red, panel.Clean(s.Err.Error()))
	}
}

// octocat uses terminal quadrants to draw the GitHub mark without an image file.
func octocat() []string {
	lines := []string{
		"      ▄▄▟██████▙▄▄",
		"   ▗▟██████████████▙▖",
		"  ▟██▘ ▝▀▜████▛▀▘ ▝██▙",
		" ▟███▌            ▐███▙",
		"▐████▘            ▝████▌",
		"█████              █████",
		"█████▙            ▟█████",
		"▐██████▄▖      ▗▄██████▌",
		" ▜██▙▖▀██▀    ▀███████▛",
		"  ▜███▖        ██████▛",
		"   ▝▜████      ████▛▘",
		"      ▀▀▜      ▛▀▀",
	}
	for i, line := range lines {
		lines[i] = panel.Paint(panel.White, line)
	}
	return lines
}
