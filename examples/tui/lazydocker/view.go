package main

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi/examples/tui/internal/panel"
)

// View keeps retained data visible during refresh and prompts before every write.
func (m *manager) View() tea.View {
	p := m.page
	p.Title, p.Accent, p.Art = "Docker", panel.Blue, whale()
	p.Columns = panel.Field("CONTAINER", 23) + panel.Field("IMAGE", 24) + panel.Field("STATE", 14) + "STATUS"
	state := m.list.Snapshot()
	p.Section = m.queryPanel(state)
	running := 0
	for _, row := range state.Data {
		shade := panel.Muted
		if row.State == "running" {
			running++
			shade = panel.Green
		}
		line := panel.Field(row.Names, 22) + " " + panel.Field(row.Image, 23) + " "
		line += panel.Paint(shade, panel.Field(row.State, 14)) + panel.Clean(row.Status)
		p.Rows = append(p.Rows, line)
	}
	p.Summary = panel.Paint(
		panel.Muted,
		fmt.Sprintf("%d containers   /   %d running   /   %d loads", len(state.Data), running, m.client.Stats().Loads),
	)
	p.Keys = panel.Key("↑↓", "select") + "    " + panel.Key("f", "refresh") + "    " + panel.Key("q", "quit")
	if p.Notice == "" {
		p.Notice = panel.Paint(
			panel.Muted,
			"Docker CLI   /   Container list + selected stats   /   Poll every "+m.interval.String(),
		)
	}
	switch {
	case state.Err != nil:
		p.Notice = panel.Paint(panel.Red, panel.Clean(state.Err.Error()))
	case !state.HasData:
		p.Detail = []string{"", "Connecting to Docker…"}
	case len(state.Data) == 0:
		p.Detail = []string{"", "No containers in this Docker context."}
	}
	if p.Cursor < len(state.Data) {
		row := state.Data[p.Cursor]
		id := row.ID[:min(12, len(row.ID))]
		title := panel.Paint(
			panel.Blue,
			"INSPECT",
		) + "   " + panel.Clean(
			row.Names,
		) + "   " + panel.Paint(
			panel.Muted,
			id,
		)
		p.Detail = []string{"", title, ""}
		if p.Height < 30 {
			p.Detail = []string{title}
		}
		if row.State == "running" {
			p.Keys += "    " + panel.Key("r", "restart") + "    " + panel.Key("x", "stop")
		} else {
			p.Keys += "    " + panel.Key("s", "start")
		}
		if m.stats != nil && row.ID == m.selected {
			m.showUsage(&p, row)
		}
	}
	if m.pending.verb != "" {
		a := m.pending
		p.Notice = panel.Paint(
			panel.Amber,
			fmt.Sprintf(
				"Confirm %s of %s (%s)?",
				a.verb,
				panel.Clean(a.target.Names),
				a.target.ID[:min(12, len(a.target.ID))],
			),
		)
		p.Keys = panel.Paint(panel.Green, "y") + " confirm    " + panel.Paint(panel.Blue, "esc") + " cancel"
	} else if m.busy {
		p.Keys = panel.Paint(panel.Muted, "Waiting for the command and both queries to finish…")
	}
	return p.View()
}

// showUsage never associates an old container's sample with a new selection.
func (m *manager) showUsage(p *panel.Page, row container) {
	s := m.stats.Snapshot()
	if s.Err != nil {
		p.Detail = append(p.Detail, panel.Paint(panel.Amber, "Stats unavailable   /   "+panel.Clean(s.Err.Error())))
	}
	if row.State != "running" {
		p.Detail = append(
			p.Detail,
			panel.Clean(row.Status),
			"",
			panel.Paint(panel.Muted, "Resource usage is available while running."),
		)
		return
	}
	if !s.HasData {
		if s.Err == nil {
			p.Detail = append(p.Detail, panel.Paint(panel.Mint, "Sampling resource usage…"))
		}
		return
	}
	ports := row.Ports
	if ports == "" {
		ports = "none"
	}
	values := s.Data
	p.Detail = append(p.Detail,
		panel.Paint(panel.Muted, "CPU          ")+panel.Paint(panel.Mint, panel.Clean(values.CPUPerc)),
		panel.Paint(panel.Muted, "Memory       ")+panel.Clean(values.MemUsage),
		panel.Paint(panel.Muted, "Network I/O  ")+panel.Clean(values.NetIO),
		panel.Paint(panel.Muted, "Block I/O    ")+panel.Clean(values.BlockIO),
		panel.Paint(panel.Muted, "PIDs         ")+panel.Clean(values.PIDs),
		panel.Paint(panel.Muted, "Ports        ")+panel.Clean(ports), "",
		panel.Paint(panel.Muted, "Sampled at   "+s.UpdatedAt.Format("15:04:05")))
}

// whale builds the Docker mark entirely from colored terminal characters.
func whale() []string {
	lines := []string{
		"",
		"             ▐██▌",
		"     ▗▄▄▖▗▄▄▖▗▄▄▖     ▗██▖",
		"     ▝▀▀▘▝▀▀▘▝▀▀▘     ▐███▄▄▄",
		" ▐██▌▐██▌▐██▌▐██▌▐██▌ ▄██████▘",
		"▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▟████▀▀▀▀",
		"▐██████████████████████▘",
		"▝█████████████████████▘",
		" ▝██████████████████▛",
		"  ▝▜█████████████▛▀▘",
		"     ▀▀▀▀▀▀▀▀▀▀▀",
		"",
	}
	for i, line := range lines {
		lines[i] = panel.Paint(panel.Blue, line)
	}
	return lines
}
