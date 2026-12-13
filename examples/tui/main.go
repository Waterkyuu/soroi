package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
)

// main runs a keyboard-controlled show or a finite replay when output is redirected.
func main() {
	demo := flag.Bool("demo", false, "play the whole show once and exit")
	flag.Parse()
	if err := run(*demo); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run owns the command context and the shared lifetime of all subscriptions.
func run(demo bool) error {
	info, err := os.Stdout.Stat()
	if err != nil {
		return fmt.Errorf("inspect output: %w", err)
	}
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := newModel(ctx, newSwarm(client))
	m.headless = info.Mode()&os.ModeCharDevice == 0
	m.demo = demo || m.headless
	options := []tea.ProgramOption{}
	if m.headless {
		options = append(
			options,
			tea.WithInput(nil),
			tea.WithOutput(io.Discard),
			tea.WithoutRenderer(),
		)
	}
	if _, err := tea.NewProgram(m, options...).Run(); err != nil {
		return fmt.Errorf("run swarm: %w", err)
	}
	if m.headless {
		fmt.Print(m.transcript.String())
	}
	return m.err
}

// model keeps rendering independent of command-owned subscriptions.
type model struct {
	// ctx stops an outstanding command when the application exits.
	ctx context.Context
	// swarm is accessed only by the single active command.
	swarm *swarm
	// report is the last verified state, retained during the next command.
	report report
	// busy prevents overlapping source operations.
	busy bool
	// err propagates unexpected command failures to the caller.
	err error
	// width is the current terminal width in columns.
	width int
	// height is the current terminal height in rows.
	height int
	// frame advances only the local projection, never a source read.
	frame int
	// previous supplies starting coordinates for a formation change.
	previous formation
	// changed marks the first frame of the current transition.
	changed int
	// demo schedules the next action after each completed round.
	demo bool
	// headless skips animation and delays when there is no screen.
	headless bool
	// round indexes the next automatic action.
	round int
	// transcript retains one plain-text line per completed replay action.
	transcript strings.Builder
}

// newModel starts with conventional terminal dimensions until the first resize.
func newModel(ctx context.Context, s *swarm) *model {
	return &model{ctx: ctx, swarm: s, width: 80, height: 24}
}

// Init starts subscription setup without blocking the first paint.
func (m *model) Init() tea.Cmd {
	cmd := m.start(connect)
	if m.headless {
		return cmd
	}
	return tea.Batch(cmd, tick())
}

// tick advances the animation independently of query notifications.
func tick() tea.Cmd {
	return tea.Tick(time.Second/24, func(t time.Time) tea.Msg { return t })
}

// start returns an asynchronous command that delivers a verified round or a fatal error.
func (m *model) start(a action) tea.Cmd {
	m.busy = true
	return func() tea.Msg {
		result, err := m.swarm.step(m.ctx, a)
		if err != nil {
			return err
		}
		return result
	}
}

// Update accepts keyboard and replay actions through the same command path.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case time.Time:
		m.frame++
		return m, tick()
	case tea.KeyPressMsg:
		if v.Code == 'q' || v.Keystroke() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.busy || m.demo {
			return m, nil
		}
		if v.Code == 'x' {
			return m, m.start(toggle)
		}
		if !m.report.offline {
			switch v.Code {
			case tea.KeySpace:
				return m, m.start(push)
			case 'r':
				return m, m.start(race)
			}
		}
	case report:
		if v.shape != m.report.shape {
			m.previous, m.changed = m.report.shape, m.frame
		}
		m.busy, m.report = false, v
		if m.demo {
			return m, m.next()
		}
	case action:
		return m, m.start(v)
	case error:
		m.err = v
		return m, tea.Quit
	}
	return m, nil
}

// next lets each completed formation settle on screen before advancing the replay.
func (m *model) next() tea.Cmd {
	sequence := [...]action{push, toggle, toggle, race, push}
	next := tea.Quit()
	if m.round < len(sequence) {
		next = sequence[m.round]
		m.round++
	}
	if m.headless {
		m.transcript.WriteString(m.report.summary() + "  |  " + m.report.note + "\n")
		return func() tea.Msg { return next }
	}
	return tea.Tick(2500*time.Millisecond, func(time.Time) tea.Msg { return next })
}
