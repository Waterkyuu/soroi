// Command github_action watches the latest push workflow across GitHub repositories.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/Waterkyuu/soroi/examples/tui/internal/panel"
)

// maxConcurrent limits all GitHub reads, including jobs opened from the overview.
const maxConcurrent = 3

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
	api := github{base: "https://api.github.com", http: &http.Client{Timeout: 12 * time.Second}, token: token}
	m, err := newMonitor(api, flag.Args(), cadence)
	if err != nil {
		return err
	}
	defer m.close()
	if _, err = tea.NewProgram(m).Run(); err != nil {
		return fmt.Errorf("monitor workflows: %w", err)
	}
	return nil
}

// repository describes one row. Built-in language labels require no metadata requests.
type repository struct {
	// name is the GitHub owner and repository path.
	name string
	// language is the known primary language, empty for custom watchlists.
	language string
}

// watchlist preserves custom argument order or selects six Go and six Rust projects.
func watchlist(names []string) []repository {
	if len(names) > 0 {
		rows := make([]repository, len(names))
		for i, name := range names {
			rows[i].name = name
		}
		return rows
	}
	return []repository{
		{name: "Waterkyuu/soroi", language: "Go"},
		{name: "charmbracelet/bubbletea", language: "Go"},
		{name: "cli/cli", language: "Go"},
		{name: "docker/cli", language: "Go"},
		{name: "junegunn/fzf", language: "Go"},
		{name: "gohugoio/hugo", language: "Go"},
		{name: "BurntSushi/ripgrep", language: "Rust"},
		{name: "astral-sh/uv", language: "Rust"},
		{name: "tokio-rs/tokio", language: "Rust"},
		{name: "helix-editor/helix", language: "Rust"},
		{name: "alacritty/alacritty", language: "Rust"},
		{name: "sharkdp/fd", language: "Rust"},
	}
}

// monitor owns a group of independent repository queries and at most one jobs subscription.
type monitor struct {
	// client shares cached jobs and the request budget across views.
	client *soroi.Client
	// api handles authenticated or public reads.
	api github
	// repos determines the stable ordering of the grouped snapshots.
	repos []repository
	// budget provides live counts from the executor shared by runs and jobs.
	budget *soroi.Executor
	// reading identifies fetchers inside the executor, since Fetching includes queued work.
	reading map[string]*atomic.Bool
	// sampling prevents overlapping redraw timers while execution slots change hands.
	sampling bool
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
func newMonitor(api github, names []string, interval time.Duration) (*monitor, error) {
	repos := watchlist(names)
	valid := regexp.MustCompile(`^[a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+$`)
	for _, repo := range repos {
		if !valid.MatchString(repo.name) {
			return nil, fmt.Errorf("expected owner/repo, got %q", repo.name)
		}
	}
	budget, err := soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: maxConcurrent, MaxQueued: len(repos) + 1})
	if err != nil {
		return nil, fmt.Errorf("allocate request budget: %w", err)
	}
	client := soroi.NewClient(soroi.Options{Executor: budget, StaleTime: 30 * time.Second, GCTime: 5 * time.Minute})
	reading := make(map[string]*atomic.Bool, len(repos))
	specs := make([]soroi.QuerySpec, 0, len(repos))
	for _, repo := range repos {
		if reading[repo.name] == nil {
			reading[repo.name] = new(atomic.Bool)
		}
		active := reading[repo.name]
		specs = append(specs, soroi.Definition[run]{
			Key: repo.name,
			Fetcher: func(ctx context.Context) (run, error) {
				active.Store(true)
				defer active.Store(false)
				return api.latest(ctx, repo.name)
			},
			Options: soroi.QueryOptions{RefetchInterval: interval},
		})
	}
	return &monitor{
		client: client, api: api, repos: repos, interval: interval,
		runs: soroi.Queries(client, specs...), budget: budget, reading: reading,
	}, nil
}

// close releases every polling subscription before the client shuts down.
func (m *monitor) close() {
	m.collapse()
	m.runs.Close()
	m.client.Close()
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
	repo := m.repos[m.page.Cursor].name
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

// sampleActivity redraws slot handoffs that do not publish a new query snapshot.
func sampleActivity() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(now time.Time) tea.Msg { return now })
}

// Update navigates repositories or jobs, and refreshes only the selected resource.
func (m *monitor) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.page.Width, m.page.Height = v.Width, v.Height
	case panel.Change:
		var sample, detail tea.Cmd
		if !m.sampling {
			m.sampling = true
			sample = sampleActivity()
		}
		if m.jobs != nil {
			detail = m.expand()
		}
		return m, tea.Batch(tea.Cmd(v), sample, detail)
	case time.Time:
		stats := m.budget.Stats()
		m.sampling = stats.Active+stats.Queued > 0
		if m.sampling {
			return m, sampleActivity()
		}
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
			key := m.repos[m.page.Cursor].name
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
