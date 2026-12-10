package main

import (
	"context"
	"fmt"
	"image/color"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// tickMsg samples bounded telemetry on the serialized UI loop.
type tickMsg time.Time

// startMsg requests a suite (-1) or one selected scenario through the UI loop.
type startMsg int

// workloadDoneMsg transfers immutable final results from the background workload.
type workloadDoneMsg struct {
	// report preserves measured counters independently of the renderer.
	report runReport
	// err distinguishes canceled and failed runs from successful completion.
	err error
}

// model owns only display state; the engine owns concurrent workloads and cache clients.
type model struct {
	// ctx bounds all runs by the terminal program's lifetime.
	ctx context.Context
	// engine exposes bounded snapshots rather than a message per request.
	engine *engine
	// cancel stops the current run while preserving its final report.
	cancel context.CancelFunc
	// auto starts the suite automatically and exits after the final screen.
	auto bool
	// running prevents overlapping start commands.
	running bool
	// quitting waits for active work to drain before leaving the terminal.
	quitting bool
	// selected selects a scenario for a manual single-phase run.
	selected int
	// index identifies the current scenario in the suite table.
	index int
	// suite distinguishes whole-suite progress from a selected scenario.
	suite bool
	// width is the terminal's current column count.
	width int
	// height bounds the number of rendered rows.
	height int
	// monochrome selects a readable mascot when the terminal explicitly disables color.
	monochrome bool
	// current stores the most recently sampled scenario counters.
	current phaseResult
	// results holds fully drained scenarios from this run.
	results []phaseResult
	// report survives workload cleanup and is returned to the CLI.
	report runReport
	// err is the most recent workload failure or cancellation.
	err error
	// preparing identifies source generation before measured requests start.
	preparing bool
	// sampledAt anchors the next throughput sample.
	sampledAt time.Time
	// previous stores the previous completed-operation count within this phase.
	previous uint64
	// rate is the latest interval's completed operations per second.
	rate float64
	// rates retains at most sixty throughput samples.
	rates []float64
	// hits retains at most sixty cache-hit percentages.
	hits []float64
	// latencies retains at most sixty p99 bucket ceilings.
	latencies []float64
	// memory is sampled with the same bounded cadence as the charts.
	memory runtime.MemStats
}

// newModel constructs a ready dashboard without starting workers or allocating a dataset.
func newModel(ctx context.Context, engine *engine, auto bool) model {
	return model{ctx: ctx, engine: engine, auto: auto, index: -1, width: 128, height: 44,
		results: make([]phaseResult, 0), rates: make([]float64, 0, 60), hits: make([]float64, 0, 60),
		latencies: make([]float64, 0, 60)}
}

// Init schedules a fixed telemetry cadence and optionally starts the full suite.
func (m model) Init() tea.Cmd {
	if m.auto {
		return tea.Batch(nextTick(), func() tea.Msg { return startMsg(-1) })
	}
	return nextTick()
}

// nextTick samples at five frames per second regardless of request volume.
func nextTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(now time.Time) tea.Msg { return tickMsg(now) })
}

// Update serializes keyboard control, immutable workload results, resize, and telemetry.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.quitting {
		if done, ok := msg.(workloadDoneMsg); ok {
			m.report = done.report
			return m, tea.Quit
		}
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, msg.Width), max(1, msg.Height)
	case tea.ColorProfileMsg:
		profile := msg.String()
		m.monochrome = profile == "Ascii" || profile == "NoTTY" || profile == "Unknown"
	case startMsg:
		return m.start(int(msg))
	case tickMsg:
		m.sample(time.Time(msg))
		return m, nextTick()
	case workloadDoneMsg:
		m.report, m.err, m.running = msg.report, msg.err, false
		if m.cancel != nil {
			m.cancel()
		}
		m.sample(time.Now())
		if m.auto {
			return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return tea.QuitMsg{} })
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.quitting = true
			if m.cancel != nil {
				m.cancel()
			}
			if m.running {
				return m, nil
			}
			return m, tea.Quit
		case "a":
			return m.start(-1)
		case "enter", "space", "r":
			if m.running {
				m.cancel()
				return m, nil
			}
			return m.start(m.selected)
		case "j", "down":
			m.selected = min(m.selected+1, len(phases)-1)
		case "k", "up":
			m.selected = max(0, m.selected-1)
		}
	}
	return m, nil
}

// start transfers one cancelable run to a command, keeping blocking work off the UI loop.
func (m model) start(selected int) (tea.Model, tea.Cmd) {
	if m.running {
		return m, nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel, m.running, m.preparing, m.suite, m.err = cancel, true, true, selected < 0, nil
	m.current, m.report = phaseResult{}, runReport{}
	m.results, m.rates, m.hits, m.latencies = []phaseResult{}, []float64{}, []float64{}, []float64{}
	m.index, m.previous, m.sampledAt = -1, 0, time.Time{}
	return m, func() tea.Msg {
		report, err := m.engine.run(ctx, selected)
		return workloadDoneMsg{report: report, err: err}
	}
}

// sample reads counters at a bounded cadence; requests never enqueue individual UI messages.
func (m *model) sample(now time.Time) {
	index, preparing, current, results := m.engine.snapshot()
	if current.Name == "" && len(results) > 0 {
		current = results[len(results)-1]
	}
	m.preparing, m.results = preparing, results
	if current.Name == "" {
		runtime.ReadMemStats(&m.memory)
		return
	}
	if index != m.index {
		m.previous, m.sampledAt, m.rate = 0, now, 0
	}
	if !m.sampledAt.IsZero() && now.After(m.sampledAt) && current.Completed >= m.previous {
		m.rate = float64(current.Completed-m.previous) / now.Sub(m.sampledAt).Seconds()
	}
	m.index, m.current, m.previous, m.sampledAt = index, current, current.Completed, now
	if m.running {
		m.rates = appendSample(m.rates, m.rate)
		m.hits = appendSample(m.hits, current.hitRate())
		m.latencies = appendSample(m.latencies, current.P99Micros)
	}
	runtime.ReadMemStats(&m.memory)
}

// appendSample retains a fixed history so a long interactive session has bounded chart memory.
func appendSample(history []float64, value float64) []float64 {
	if len(history) == 60 {
		copy(history, history[1:])
		history = history[:59]
	}
	return append(history, value)
}

// View renders the build-console-inspired layout and never traverses the source dataset.
func (m model) View() tea.View {
	status := "READY"
	if m.running {
		status = "RUNNING"
	}
	if m.preparing {
		status = "PREPARING DATA"
	}
	if m.report.Complete {
		status = "COMPLETE"
	}
	if m.err != nil {
		status = "STOPPED"
	}
	lines := []string{
		paint(
			"cyan",
			"soroi",
		) + paint(
			"dim",
			" / query stress console",
		) + "                         " + paint(
			"green",
			status,
		),
		paint("dim", "$ soroi-bubbletea --auto     preview 3 / local synthetic workload"),
		m.engine.config.configurationLine(),
		paint("dim", strings.Repeat("─", 76)),
		paint("white", fmt.Sprintf("%-24s %9s %8s %9s %8s", "Scenario", "ops/s", "hit", "source", "p99~")),
	}
	for i, scenario := range phases {
		marker, shade := "·", "dim"
		var result phaseResult
		for _, finished := range m.results {
			if finished.Name == scenario.name {
				marker, shade, result = "✓", "green", finished
			}
		}
		if m.running && m.index == i {
			marker, shade, result = "●", "yellow", m.current
		}
		if !m.running && m.selected == i {
			marker = ">"
		}
		row := fmt.Sprintf(
			"%s %-21s %9s %7.1f%% %9s %7s",
			marker,
			scenario.name,
			compact(
				result.rate(),
			),
			result.hitRate(),
			compact(float64(result.SourceCalls)),
			latencyText(result.P99Micros),
		)
		lines = append(lines, paint(shade, row))
	}
	r := m.current
	lines = append(lines, "", paint("dim", strings.Repeat("─", 76)))
	lines = append(lines, "Cache / "+paint("white", r.Name)+"    "+fmt.Sprintf("%.1fs", r.Seconds))
	lines = append(
		lines,
		paint(
			"green",
			progressBar(r.hitRate()/100, 38),
		)+paint(
			"white",
			fmt.Sprintf("  %5.1f%% fresh hits", r.hitRate()),
		),
	)
	lines = append(lines, paint("green", fmt.Sprintf("%s hits", compact(float64(r.Stats.CacheHits))))+"  "+
		paint("yellow", fmt.Sprintf("%s misses", compact(float64(r.Stats.CacheMisses))))+"  "+
		fmt.Sprintf(
			"%s merged  %s shared loads",
			compact(float64(r.Stats.MergedRequests)),
			compact(float64(r.Stats.Loads)),
		))
	lines = append(
		lines,
		fmt.Sprintf(
			"Entries %-7s  LRU %-7s  age %-7s  idle GC %s",
			compact(float64(r.Stats.CacheEntries)),
			compact(
				float64(r.Stats.LRUEvictions),
			),
			compact(float64(r.Stats.AgeExpirations)),
			compact(float64(r.Stats.GCCollections)),
		),
	)
	lines = append(lines, fmt.Sprintf("Executor active %-3d queued %-3d  rejected %-7s  updates %s", r.Active, r.Queued,
		compact(float64(r.Rejected)), compact(float64(r.Updates))))
	lines = append(lines, fmt.Sprintf("Success %-8s errors %-7s retained %-7s corrupt %d", compact(float64(r.Success)),
		compact(float64(r.Errors)), compact(float64(r.Retained)), r.Corrupt))
	lines = append(lines, fmt.Sprintf("Writes %-9s invalidations %-7s source records %s", compact(float64(r.Writes)),
		compact(float64(r.Invalidations)), compact(float64(r.SourceRecords))))
	if m.width >= 116 {
		mascot := gopher(m.monochrome)
		for i, right := range mascot {
			row := i + 4
			if row < len(lines) {
				lines[row] += strings.Repeat(" ", max(2, 80-displayWidth(lines[row]))) + right
			}
		}
	}
	lines = append(lines, "", paint("cyan", "Throughput ")+sparkline(m.rates, 48, 0)+"  "+compact(m.rate)+" op/s")
	lines = append(lines, paint("green", "Hit ratio  ")+sparkline(m.hits, 48, 100)+fmt.Sprintf("  %.1f%%", r.hitRate()))
	lines = append(lines, paint("yellow", "Latency p99")+sparkline(m.latencies, 48, 0)+"  ~"+latencyText(r.P99Micros))
	lines = append(
		lines,
		fmt.Sprintf("p50~ %-8s p95~ %-8s  heap %.1f MiB  Go GCs %d  goroutines %d", latencyText(r.P50Micros),
			latencyText(r.P95Micros), float64(m.memory.HeapAlloc)/(1<<20), m.memory.NumGC, runtime.NumGoroutine()),
	)
	progress := m.progress()
	lines = append(
		lines,
		"",
		"Suite / "+paint("green", progressBar(progress, 40))+fmt.Sprintf("  %.0f%%", progress*100),
	)
	lines = append(
		lines,
		paint(
			"dim",
			"All-call p99~ | success p99~ "+latencyText(r.SuccessP99Micros)+" | closed-loop synthetic traffic",
		),
	)
	lines = append(lines, paint("dim", "a: run suite   j/k: select   enter: run / stop   q: drain and quit"))
	if m.err != nil {
		lines = append(lines, paint("red", m.err.Error()))
	}
	if m.width < 76 || m.height < 33 {
		lines = []string{"soroi / " + status, m.engine.config.configurationLine(), r.Name,
			fmt.Sprintf("%s op/s | %.1f%% hit", compact(m.rate), r.hitRate()),
			fmt.Sprintf("%s ops | %s source", compact(float64(r.Completed)), compact(float64(r.SourceCalls))),
			"Resize to 116x34 for full view", "a: suite  enter: run/stop  q: quit"}
	}
	lines = lines[:min(len(lines), m.height)]
	for i := range lines {
		lines[i] = fitLine(lines[i], m.width)
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen, view.WindowTitle = true, "soroi / query stress console"
	view.BackgroundColor = color.RGBA{R: 23, G: 23, B: 23, A: 255}
	view.ForegroundColor = color.RGBA{R: 197, G: 201, B: 207, A: 255}
	return view
}

// progress reports completion of the requested run, excluding dataset preparation.
func (m model) progress() float64 {
	if m.report.Complete {
		return 1
	}
	if !m.running || m.preparing {
		return 0
	}
	fraction := m.current.Seconds / m.engine.config.duration.Seconds()
	if m.engine.config.requests > 0 {
		fraction = float64(m.current.Completed) / float64(m.engine.config.requests)
	}
	if !m.suite {
		return min(1, fraction)
	}
	return min(1, (float64(len(m.results))+min(1, fraction))/float64(len(phases)))
}
