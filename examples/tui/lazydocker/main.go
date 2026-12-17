// Command lazydocker monitors and controls containers in the active Docker CLI context.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/Waterkyuu/soroi/examples/tui/internal/panel"
)

// main restores the terminal before reporting a startup failure.
func main() {
	flag.Parse()
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// start scopes reads, writes and resource polling to this terminal session.
func start() error {
	client := soroi.NewClient(soroi.Options{StaleTime: 3 * time.Second, GCTime: time.Minute})
	defer client.Close()
	m := newManager(client, docker, 5*time.Second)
	defer m.close()
	if _, err := tea.NewProgram(m).Run(); err != nil {
		return fmt.Errorf("monitor containers: %w", err)
	}
	return nil
}

// action freezes the target while the user considers a lifecycle operation.
type action struct {
	// verb comes exclusively from a supported keyboard binding.
	verb string
	// target preserves both the display name and full ID.
	target container
}

// outcome distinguishes an unsuccessful command from a successful write with a failed refresh.
type outcome struct {
	// action identifies the completed operation.
	action action
	// err reports a failure to execute the Docker command.
	err error
	// syncErr reports a subsequent list or resource query failure.
	syncErr error
}

// manager owns the active resource subscription and serializes confirmed writes.
type manager struct {
	// client stores the list and per-container measurements separately.
	client *soroi.Client
	// run executes the Docker CLI or a local test double.
	run command
	// interval controls automatic polling for both active queries.
	interval time.Duration
	// list observes container membership, state and uptime.
	list *soroi.QueryHandle[[]container]
	// stats follows only the selected container.
	stats *soroi.QueryHandle[usage]
	// selected holds the ID across list reordering.
	selected string
	// write refreshes the list and affected measurements after a successful action.
	write *soroi.MutationHandle[action, *refreshReport]
	// pending is the confirmation prompt, empty when browsing.
	pending action
	// busy prevents overlapping operations.
	busy bool
	// page retains focus, terminal geometry and the last action result.
	page panel.Page
}

// newManager binds one list query and a mutation that refreshes exactly two related keys.
func newManager(client *soroi.Client, run command, interval time.Duration) *manager {
	m := &manager{client: client, run: run, interval: interval}
	m.list = soroi.Query(client, "containers", func(ctx context.Context) ([]container, error) {
		data, err := run(ctx, "ps", "--all", "--no-trunc", "--format", "{{json .}}")
		if err != nil {
			return nil, err
		}
		return containers(data)
	}, soroi.QueryOptions{RefetchInterval: interval})
	m.write = soroi.Mutation(client, func(ctx context.Context, a action) (*refreshReport, error) {
		if _, err := run(ctx, a.verb, a.target.ID); err != nil {
			return nil, err
		}
		return &refreshReport{verb: a.verb}, nil
	}, func(ctx context.Context, report *refreshReport, a action) error {
		// Collect both receipts before the successful mutation snapshot is published.
		results, err := client.InvalidateAndWait(ctx, []any{"containers", "stats/" + a.target.ID})
		report.results = results
		return err
	})
	return m
}

// close releases active subscriptions and cancels outstanding mutation work.
func (m *manager) close() {
	m.write.Close()
	m.list.Close()
	if m.stats != nil {
		m.stats.Close()
	}
}

// selectContainer follows the selected ID after a reorder and stops polling a departed row.
func (m *manager) selectContainer() tea.Cmd {
	rows := m.list.Snapshot().Data
	for i, row := range rows {
		if row.ID == m.selected {
			m.page.Cursor = i
			break
		}
	}
	m.page.Cursor = max(0, min(m.page.Cursor, len(rows)-1))
	id := ""
	if len(rows) > 0 {
		id = rows[m.page.Cursor].ID
	}
	if id == m.selected && (id != "" || m.stats == nil) {
		return nil
	}
	if m.stats != nil {
		m.stats.Close()
		m.stats = nil
	}
	m.selected = id
	if id == "" {
		return nil
	}
	run := m.run
	m.stats = soroi.Query(m.client, "stats/"+id, func(ctx context.Context) (usage, error) {
		return sample(ctx, run, id)
	}, soroi.QueryOptions{RefetchInterval: m.interval})
	return panel.Watch(m.stats.Updates())
}

// Init listens for the initial list and subsequent refreshes.
func (m *manager) Init() tea.Cmd { return panel.Watch(m.list.Updates()) }

// Update keeps the terminal responsive while Docker and the follow-up queries run.
func (m *manager) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.page.Width, m.page.Height = v.Width, v.Height
	case panel.Change:
		return m, tea.Batch(tea.Cmd(v), m.selectContainer())
	case outcome:
		m.busy = false
		switch {
		case v.err != nil:
			m.page.Notice = panel.Paint(panel.Red, panel.Clean(v.err.Error()))
		case v.syncErr != nil:
			m.page.Notice = panel.Paint(panel.Amber, "Command succeeded, refresh failed. Press f to refresh.")
		default:
			m.page.Notice = panel.Paint(
				panel.Green,
				panel.Clean(v.action.target.Names)+"  /  "+v.action.verb+" succeeded   ·   see refresh results above",
			)
		}
	case tea.KeyPressMsg:
		return m, m.key(v.Keystroke())
	}
	return m, nil
}

// key requires an explicit yes before starting, stopping or restarting a container.
func (m *manager) key(key string) tea.Cmd {
	if key == "q" || key == "ctrl+c" {
		return tea.Quit
	}
	if m.busy {
		return nil
	}
	if m.pending.verb != "" {
		a := m.pending
		m.pending = action{}
		if key != "y" {
			return nil
		}
		state := m.list.Snapshot()
		valid := state.Err == nil && m.page.Cursor < len(state.Data)
		if !valid || state.Data[m.page.Cursor].ID != a.target.ID || state.Data[m.page.Cursor].State != a.target.State {
			m.page.Notice = panel.Paint(panel.Amber, "Container changed. Check the current selection and try again.")
			return nil
		}
		m.busy = true
		m.page.Notice = panel.Paint(
			panel.Amber,
			a.verb+"   /   "+panel.Clean(a.target.Names)+"   ·   command and refresh in progress",
		)
		return func() tea.Msg {
			result, err := m.write.Mutate(context.Background(), a)
			return outcome{action: a, err: err, syncErr: result.SyncErr}
		}
	}
	m.page.Notice = ""
	if key == "f" {
		if err := m.client.Invalidate([]any{"containers", "stats/" + m.selected}); err != nil {
			m.page.Notice = panel.Clean(err.Error())
		}
		return nil
	}
	state := m.list.Snapshot()
	if m.page.Cursor >= len(state.Data) {
		return nil
	}
	row := state.Data[m.page.Cursor]
	if row.ID != m.selected {
		return m.selectContainer()
	}
	switch key {
	case "up", "k", "down", "j":
		delta := 1
		if key == "up" || key == "k" {
			delta = -1
		}
		next := m.page.Cursor + delta
		if next < 0 || next >= len(state.Data) {
			return nil
		}
		previous, current := panel.Clean(row.Names), panel.Clean(state.Data[next].Names)
		m.page.Notice = panel.Paint(panel.Mint, "Switched stats   ") + previous + "  →  " + current
		m.page.Cursor = next
		m.selected = ""
		return m.selectContainer()
	case "s", "x", "r":
		verb := map[string]string{"s": "start", "x": "stop", "r": "restart"}[key]
		if state.Err != nil {
			m.page.Notice = "Refresh the list before making changes."
			return nil
		}
		running := row.State == "running"
		if verb == "start" && running || verb != "start" && !running {
			return nil
		}
		m.pending = action{verb: verb, target: row}
	}
	return nil
}
