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
	// details replaces the guided overview with the complete measurement table on demand.
	details bool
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
		case "d":
			m.details = !m.details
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

// displayStatus describes the run lifecycle independently of which measurement page is visible.
func (m model) displayStatus() string {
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
	return status
}

// View defaults to one explained scenario, with secondary statistics on a separate details page.
func (m model) View() tea.View {
	status := m.displayStatus()
	lines := m.overviewLines(status)
	if m.details && m.width >= 76 && m.height >= 33 {
		lines = m.detailLines(status)
	}
	if m.width < 76 || m.height < 24 {
		index := m.focusedPhase()
		lines = []string{
			"soroi / " + status,
			phases[index].name,
			phases[index].detail,
			fmt.Sprintf(
				"%.1f%% cache hits | %s backend calls",
				m.current.hitRate(),
				compact(float64(m.current.SourceCalls)),
			),
			"a: run all  enter: run/stop",
			"d: details  j/k: choose  q: quit",
		}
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

// focusedPhase follows an active run while allowing the idle screen to preview one selected scenario.
func (m model) focusedPhase() int {
	if m.running && m.index >= 0 {
		return m.index
	}
	return m.selected
}

// overviewLines explains the current experiment and emphasizes only its two relevant outcomes.
func (m model) overviewLines(status string) []string {
	index := m.focusedPhase()
	scenario := phases[index]
	r := m.current
	if r.Name != scenario.name {
		r = phaseResult{}
		for _, result := range m.results {
			if result.Name == scenario.name {
				r = result
			}
		}
	}
	title := scenario.name
	step := fmt.Sprintf("STEP %02d / %02d", index+1, len(phases))
	activity, watch := scenario.detail, scenario.watch
	leftLabel, leftValue, rightLabel, rightValue := primaryMetrics(index, r)
	if m.preparing {
		title, step = "Preparing the dataset", "BEFORE THE TEST"
		activity = "正在生成源数据，压测尚未开始。"
		watch = "数据准备完成后将进入第一个场景。"
		leftValue, rightValue = "--", "--"
	}
	if m.report.Complete && m.suite {
		title, step = "All scenarios finished", "COMPLETE"
		activity = "九个场景已运行完成。"
		watch = "按 d 查看每个场景的完整结果。"
		var completed, corrupt uint64
		for _, result := range m.report.Phases {
			completed, corrupt = completed+result.Completed, corrupt+result.Corrupt
		}
		leftLabel, leftValue = "COMPLETED REQUESTS", compact(float64(completed))
		rightLabel, rightValue = "DATA CHECK ERRORS", compact(float64(corrupt))
	}
	lines := []string{
		paint("cyan", "soroi") + paint("dim", " / cache lab"),
		paint("dim", "One scenario at a time. Watch what the cache changes."),
		"",
		paint("dim", step) + "    " + paint("green", status),
		paint("white", title),
		"",
		paint("dim", "正在做："+activity),
		paint("dim", "重点看："+watch),
		"",
		paint("dim", fmt.Sprintf("%-32s %s", leftLabel, rightLabel)),
		paint("green", fmt.Sprintf("%-32s %s", leftValue, rightValue)),
		"",
		paint("dim", "Throughput"),
	}
	rate := m.rate
	if !m.running {
		rate = r.rate()
	}
	lines = append(
		lines,
		paint("cyan", sparkline(m.rates, 34, 0))+"  "+compact(rate)+" op/s",
		"",
		paint("dim", "PROGRESS"),
		paint("green", progressBar(m.progress(), 34))+fmt.Sprintf("  %.0f%%", 100*m.progress()),
		"",
		paint(
			"dim",
			fmt.Sprintf(
				"%s source records / %d concurrent callers",
				compact(float64(m.engine.config.records)),
				m.engine.config.workers,
			),
		),
		"",
		"a: run all   enter: run / stop   j/k: choose a scenario",
		paint("dim", "d: details   q: quit"),
	)
	if m.width >= 116 {
		for i, right := range gopher(m.monochrome) {
			row := i + 3
			if row < len(lines) {
				lines[row] += strings.Repeat(" ", max(2, 80-displayWidth(lines[row]))) + right
			}
		}
	}
	if m.err != nil {
		lines = append(lines, paint("red", m.err.Error()))
	}
	return lines
}

// primaryMetrics chooses the two counters that explain the scenario instead of displaying every statistic.
func primaryMetrics(index int, r phaseResult) (leftLabel, leftValue, rightLabel, rightValue string) {
	leftLabel, leftValue = "CACHE HIT RATE", fmt.Sprintf("%.1f%%", r.hitRate())
	rightLabel, rightValue = "BACKEND CALLS", compact(float64(r.SourceCalls))
	switch index {
	case 2:
		leftLabel, leftValue = "CALLER REQUESTS", compact(float64(r.Completed))
	case 3:
		leftLabel, leftValue = "CACHED RECORDS", compact(float64(r.Stats.CacheEntries))
		rightLabel, rightValue = "EVICTIONS", compact(float64(r.Stats.LRUEvictions))
	case 4:
		leftLabel, leftValue = "AGE EXPIRATIONS", compact(float64(r.Stats.AgeExpirations))
		rightLabel, rightValue = "IDLE COLLECTIONS", compact(float64(r.Stats.GCCollections))
	case 5:
		leftLabel, leftValue = "FAILED READS", compact(float64(r.Errors))
		rightLabel, rightValue = "OLD DATA KEPT", compact(float64(r.Retained))
	case 6:
		leftLabel, leftValue = "ACCEPTED REQUESTS", compact(float64(r.Success))
		rightLabel, rightValue = "REJECTED REQUESTS", compact(float64(r.Rejected))
	case 7:
		leftLabel, leftValue = "RECORDS LOADED", compact(float64(r.SourceRecords))
	case 8:
		leftLabel, leftValue = "LOCAL WRITES", compact(float64(r.Writes))
		rightLabel, rightValue = "CACHE HIT RATE", fmt.Sprintf("%.1f%%", r.hitRate())
	}
	if r.Name == "" {
		leftValue, rightValue = "--", "--"
	}
	return leftLabel, leftValue, rightLabel, rightValue
}

// detailLines exposes the full comparison and diagnostics only when explicitly requested.
func (m model) detailLines(status string) []string {
	lines := []string{
		paint(
			"cyan",
			"soroi",
		) + paint(
			"dim",
			" / detailed measurements",
		) + "                         " + paint(
			"green",
			status,
		),
		paint("dim", "Actual scenario counters / press d to return to the guided view"),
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
	lines = append(lines, paint("dim", "d: overview   a: run all   enter: run / stop   q: quit"))
	if m.err != nil {
		lines = append(lines, paint("red", m.err.Error()))
	}
	return lines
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
