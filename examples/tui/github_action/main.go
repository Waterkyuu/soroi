// Command github_action watches the latest push workflow across GitHub repositories.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/Waterkyuu/soroi/examples/tui/internal/panel"
)

// jobsPerPage leaves space for the selected run and the terminal controls.
const jobsPerPage = 10

// main reports startup errors after Bubble Tea restores the terminal.
func main() {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// start keeps anonymous access manual to conserve GitHub's unauthenticated request budget.
func start() error {
	token := os.Getenv("GH_TOKEN")
	if token == "" {
		token = os.Getenv("GITHUB_TOKEN")
	}
	var cadence time.Duration
	if token != "" {
		cadence = 30 * time.Second
	}
	flag.DurationVar(&cadence, "interval", cadence, "poll interval, e.g. 30s (0 for manual refresh)")
	flag.Parse()
	if cadence < 0 {
		return fmt.Errorf("interval must be non-negative")
	}
	repos := flag.Args()
	if len(repos) == 0 {
		repos = []string{"Waterkyuu/soroi", "charmbracelet/bubbletea", "cli/cli", "docker/cli", "go-gitea/gitea"}
	}
	valid := regexp.MustCompile(`^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$`)
	for _, repo := range repos {
		if !valid.MatchString(repo) {
			return fmt.Errorf("expected owner/repo, got %q", repo)
		}
	}
	budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: 3, MaxQueued: len(repos) + 1})
	if err != nil {
		return fmt.Errorf("allocate request budget: %w", err)
	}
	client := soroi.NewClient(soroi.Options{Executor: budget, StaleTime: 30 * time.Second, GCTime: 5 * time.Minute})
	defer client.Close()
	api := github{base: "https://api.github.com", http: &http.Client{Timeout: 12 * time.Second}, token: token}
	m := newMonitor(client, api, repos, cadence)
	defer m.close()
	if _, err = tea.NewProgram(m).Run(); err != nil {
		return fmt.Errorf("monitor workflows: %w", err)
	}
	return nil
}

// monitor owns a group of independent repository queries and at most one jobs subscription.
type monitor struct {
	// client shares cached jobs and the request budget across views.
	client *soroi.Client
	// api handles authenticated or public reads.
	api github
	// repos determines the stable ordering of the grouped snapshots.
	repos []string
	// interval is zero in manual mode.
	interval time.Duration
	// runs retains independent availability and failure state for every row.
	runs *soroi.QueriesHandle[[]soroi.Snapshot[any]]
	// jobs is nil until the user expands a run.
	jobs *soroi.QueryHandle[[]job]
	// jobKey identifies the particular attempt subscribed to by jobs.
	jobKey string
	// expanded identifies the job list even as newer runs arrive in the overview.
	expanded run
	// offset scrolls through jobs in the expanded view.
	offset int
	// page stores screen dimensions and the repository cursor.
	page panel.Page
}

// newMonitor subscribes to the overview immediately; the executor bounds active HTTP requests.
func newMonitor(client *soroi.Client, api github, repos []string, interval time.Duration) *monitor {
	specs := make([]soroi.QuerySpec, 0, len(repos))
	for _, repo := range repos {
		specs = append(specs, soroi.Definition[run]{
			Key:     repo,
			Fetcher: func(ctx context.Context) (run, error) { return api.latest(ctx, repo) },
			Options: soroi.QueryOptions{RefetchInterval: interval},
		})
	}
	return &monitor{client: client, api: api, repos: repos, interval: interval, runs: soroi.Queries(client, specs...)}
}

// close releases every polling subscription before the client shuts down.
func (m *monitor) close() {
	m.collapse()
	m.runs.Close()
}

// collapse leaves cached checks available for an immediate return to the same attempt.
func (m *monitor) collapse() {
	if m.jobs != nil {
		m.jobs.Close()
	}
	m.jobs = nil
	m.jobKey = ""
	m.offset = 0
}

// expand switches a live detail view to the latest run when a new push arrives.
func (m *monitor) expand() tea.Cmd {
	repo := m.repos[m.page.Cursor]
	current, _ := m.runs.Snapshot()[m.page.Cursor].Data.(run)
	if current.ID == 0 {
		m.collapse()
		return nil
	}
	key := fmt.Sprintf("%s/jobs/%d/%d", repo, current.ID, current.Attempt)
	if key == m.jobKey {
		return nil
	}
	m.collapse()
	m.jobKey = key
	m.expanded = current
	m.jobs = soroi.Query(m.client, key, func(ctx context.Context) ([]job, error) {
		return m.api.jobs(ctx, repo, current.ID)
	}, soroi.QueryOptions{RefetchInterval: m.interval})
	return panel.Watch(m.jobs.Updates())
}

// Init starts the Bubble Tea listener for all repository rows.
func (m *monitor) Init() tea.Cmd { return panel.Watch(m.runs.Updates()) }

// Update navigates repositories or jobs, and refreshes only the selected resource.
func (m *monitor) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.page.Width, m.page.Height = v.Width, v.Height
	case panel.Change:
		if m.jobs != nil {
			return m, tea.Batch(tea.Cmd(v), m.expand())
		}
		return m, tea.Cmd(v)
	case tea.KeyPressMsg:
		switch v.Keystroke() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "esc":
			m.collapse()
		case "enter":
			if m.jobs == nil {
				return m, m.expand()
			}
			m.collapse()
		case "r":
			key := m.repos[m.page.Cursor]
			if m.jobs != nil {
				key = m.jobKey
			}
			if err := m.client.Invalidate(key); err != nil {
				m.page.Notice = panel.Clean(err.Error())
			}
		case "up", "k", "down", "j":
			delta := 1
			if v.Code == tea.KeyUp || v.Code == 'k' {
				delta = -1
			}
			if m.jobs == nil {
				m.page.Cursor = max(0, min(len(m.repos)-1, m.page.Cursor+delta))
			} else {
				m.offset = max(0, min(len(m.jobs.Snapshot().Data)-jobsPerPage, m.offset+delta))
			}
		}
	}
	return m, nil
}
