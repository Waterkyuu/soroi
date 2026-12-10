package main

import (
	"context"
	"fmt"
	"image/color"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	intl "github.com/waterkyuu/go-intl"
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
	// catalog owns compiled read-only messages shared by this view's language selections.
	catalog *intl.Catalog
	// locale is the selected presentation language, owned by the serialized UI loop.
	locale intl.Locale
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
func newModel(ctx context.Context, engine *engine, auto bool) (model, error) {
	catalog, err := loadCatalog()
	if err != nil {
		return model{}, err
	}
	return model{
		catalog:   catalog,
		locale:    catalog.Locale("zh-CN"),
		ctx:       ctx,
		engine:    engine,
		auto:      auto,
		index:     -1,
		width:     128,
		height:    44,
		results:   make([]phaseResult, 0),
		rates:     make([]float64, 0, 60),
		hits:      make([]float64, 0, 60),
		latencies: make([]float64, 0, 60),
	}, nil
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
		// Sample the final counters before freezing the completed phase's charts.
		m.sample(time.Now())
		m.report, m.err, m.running = msg.report, msg.err, false
		if m.index >= 0 {
			// Keep the completed phase selected so its frozen charts keep the same owner.
			m.selected = m.index
		}
		if m.cancel != nil {
			m.cancel()
		}
		if m.auto {
			return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return tea.QuitMsg{} })
		}
	case tea.KeyPressMsg:
		focused := m.focusedPhase()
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
		case "l":
			language := "en"
			if m.locale.Tag().String() == language {
				language = "zh-CN"
			}
			m.locale = m.catalog.Locale(language)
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
		if focused != m.focusedPhase() {
			// Idle navigation changes the chart's owner; active runs keep their focused phase.
			m.resetHistory()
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
	m.results, m.index = []phaseResult{}, -1
	m.resetHistory()
	return m, func() tea.Msg {
		report, err := m.engine.run(ctx, selected)
		return workloadDoneMsg{report: report, err: err}
	}
}

// sample reads counters at a bounded cadence; requests never enqueue individual UI messages.
func (m *model) sample(now time.Time) {
	if !m.running {
		runtime.ReadMemStats(&m.memory)
		return
	}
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
		// Each phase has independent counters, so both history and the delta baseline must reset.
		m.resetHistory()
	}
	if !m.sampledAt.IsZero() && now.After(m.sampledAt) && current.Completed >= m.previous {
		m.rate = float64(current.Completed-m.previous) / now.Sub(m.sampledAt).Seconds()
		m.rates = appendSample(m.rates, m.rate)
	}
	m.index, m.current, m.previous, m.sampledAt = index, current, current.Completed, now
	m.hits = appendSample(m.hits, current.hitRate())
	m.latencies = appendSample(m.latencies, current.P99Micros)
	runtime.ReadMemStats(&m.memory)
}

// resetHistory discards phase-owned chart samples and waits for a new rate interval.
func (m *model) resetHistory() {
	m.rates, m.hits, m.latencies = m.rates[:0], m.hits[:0], m.latencies[:0]
	m.rate, m.previous, m.sampledAt = 0, 0, time.Time{}
}

// throughputText distinguishes an unmeasured interval from a measured interval with zero completions.
func (m model) throughputText() string {
	if len(m.rates) == 0 {
		return m.text("metric.waiting")
	}
	return m.text("metric.rate", intl.Values{"value": m.countText(m.rate)})
}

// countText uses familiar Chinese magnitudes while retaining compact English diagnostic values.
func (m model) countText(value float64) string {
	if m.locale.Tag().String() != "zh-CN" {
		return compact(value)
	}
	if value < 1e4 {
		return fmt.Sprintf("%.0f", value)
	}
	scale, key := 1e4, "number.tenThousands"
	if value >= 1e8 {
		scale, key = 1e8, "number.hundredMillions"
	}
	amount := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", value/scale), "0"), ".")
	return m.text(key, intl.Values{"value": amount})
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
	status := m.text("status.ready")
	if m.running {
		status = m.text("status.running")
	}
	if m.preparing {
		status = m.text("status.preparing")
	}
	if m.report.Complete {
		status = m.text("status.complete")
	}
	if m.err != nil {
		status = m.text("status.stopped")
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
			m.phaseText(index, "title"),
			m.phaseText(index, "activity"),
			m.phaseText(index, "watch"),
			m.text("compact.counters", intl.Values{
				"rate":  fmt.Sprintf("%.1f", m.current.hitRate()),
				"calls": m.countText(float64(m.current.SourceCalls)),
			}),
			m.text("keys.compactRun"),
			m.text("keys.compactMore"),
			m.text("keys.language"),
		}
	}
	lines = lines[:min(len(lines), m.height)]
	for i := range lines {
		lines[i] = fitLine(lines[i], m.width)
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen, view.WindowTitle = true, "soroi / "+m.text("app.title")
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
	title := m.phaseText(index, "title")
	step := m.text(
		"overview.step",
		intl.Values{"current": fmt.Sprintf("%02d", index+1), "total": fmt.Sprintf("%02d", len(phases))},
	)
	activity, watch := m.phaseText(index, "activity"), m.phaseText(index, "watch")
	leftLabel, leftValue, rightLabel, rightValue := m.primaryMetrics(index, r)
	if m.preparing {
		title, step = m.text("overview.preparing"), m.text("overview.before")
		activity = m.text("overview.preparingActivity")
		watch = m.text("overview.preparingWatch")
		leftValue, rightValue = "--", "--"
	}
	if m.report.Complete && m.suite {
		title, step = m.text("overview.finished"), m.text("status.complete")
		activity = m.text("overview.finishedActivity")
		watch = m.text("overview.finishedWatch")
		var completed, corrupt uint64
		for _, result := range m.report.Phases {
			completed, corrupt = completed+result.Completed, corrupt+result.Corrupt
		}
		leftLabel, leftValue = m.text("metric.completedRequests"), m.countText(float64(completed))
		rightLabel, rightValue = m.text("metric.dataCheckErrors"), m.countText(float64(corrupt))
	}
	lines := []string{
		paint("cyan", "soroi") + paint("dim", " / "+m.text("app.lab")),
		paint("dim", m.text("app.subtitle")),
		"",
		paint("dim", step) + "    " + paint("green", status),
		paint("white", title),
		"",
		paint("dim", m.text("overview.activity", intl.Values{"text": activity})),
		paint("dim", m.text("overview.watch", intl.Values{"text": watch})),
		"",
		paint("dim", padColumn(leftLabel, 32)+" "+rightLabel),
		paint("green", padColumn(leftValue, 32)+" "+rightValue),
		"",
		paint("dim", m.text("metric.throughput")),
	}
	lines = append(
		lines,
		paint("cyan", sparkline(m.rates, 34, 0))+"  "+m.throughputText(),
		"",
		paint("dim", m.text("metric.progress")),
		paint("green", progressBar(m.progress(), 34))+fmt.Sprintf("  %.0f%%", 100*m.progress()),
		"",
		paint(
			"dim",
			m.text("overview.dataset", intl.Values{
				"records": m.countText(float64(m.engine.config.records)),
				"workers": m.engine.config.workers,
			}),
		),
		"",
		m.text("keys.run"),
		paint("dim", m.text("keys.overview")),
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
func (m model) primaryMetrics(index int, r phaseResult) (leftLabel, leftValue, rightLabel, rightValue string) {
	leftLabel, leftValue = m.text("metric.hitRate"), fmt.Sprintf("%.1f%%", r.hitRate())
	rightLabel, rightValue = m.text("metric.backendCalls"), m.countText(float64(r.SourceCalls))
	switch index {
	case 2:
		leftLabel, leftValue = m.text("metric.callerRequests"), m.countText(float64(r.Completed))
	case 3:
		leftLabel, leftValue = m.text("metric.cachedRecords"), m.countText(float64(r.Stats.CacheEntries))
		rightLabel, rightValue = m.text("metric.evictions"), m.countText(float64(r.Stats.LRUEvictions))
	case 4:
		leftLabel, leftValue = m.text("metric.ageExpirations"), m.countText(float64(r.Stats.AgeExpirations))
		rightLabel, rightValue = m.text("metric.idleCollections"), m.countText(float64(r.Stats.GCCollections))
	case 5:
		leftLabel, leftValue = m.text("metric.failedReads"), m.countText(float64(r.Errors))
		rightLabel, rightValue = m.text("metric.oldDataKept"), m.countText(float64(r.Retained))
	case 6:
		leftLabel, leftValue = m.text("metric.acceptedRequests"), m.countText(float64(r.Success))
		rightLabel, rightValue = m.text("metric.rejectedRequests"), m.countText(float64(r.Rejected))
	case 7:
		leftLabel, leftValue = m.text("metric.recordsLoaded"), m.countText(float64(r.SourceRecords))
	case 8:
		leftLabel, leftValue = m.text("metric.localWrites"), m.countText(float64(r.Writes))
		rightLabel, rightValue = m.text("metric.hitRate"), fmt.Sprintf("%.1f%%", r.hitRate())
	}
	if r.Name == "" {
		leftValue, rightValue = "--", "--"
	}
	return leftLabel, leftValue, rightLabel, rightValue
}

// detailLines exposes the full comparison and diagnostics only when explicitly requested.
func (m model) detailLines(status string) []string {
	config := m.engine.config
	lines := []string{
		paint("cyan", "soroi") + paint("dim", " / "+m.text("detail.title")) + "    " + paint("green", status),
		paint("dim", m.text("detail.subtitle")),
		m.text("detail.configuration", intl.Values{
			"records": compact(float64(config.records)), "payload": config.payload,
			"workers": config.workers, "capacity": compact(float64(config.capacity)),
		}),
		paint("dim", strings.Repeat("─", 76)),
		paint("white", fmt.Sprintf("%s %s %s %s %s", padColumn(m.text("table.scenario"), 24),
			padColumn(m.text("table.rate"), 9), padColumn(m.text("table.hit"), 8),
			padColumn(m.text("table.source"), 9), "p99~")),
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
			"%s %s %9s %7.1f%% %9s %7s",
			marker,
			padColumn(m.phaseText(i, "title"), 21),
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
	rateLabel := m.text("metric.throughput")
	rateText := m.throughputText()
	rateWidth := max(1, min(48, m.width-displayWidth(rateLabel)-displayWidth(rateText)-3))
	title := "--"
	for i, scenario := range phases {
		if scenario.name == r.Name {
			title = m.phaseText(i, "title")
		}
	}
	lines = append(lines, "", paint("dim", strings.Repeat("─", 76)))
	lines = append(lines, m.text("detail.cache")+" / "+paint("white", title)+"    "+fmt.Sprintf("%.1fs", r.Seconds))
	lines = append(lines, paint("green", progressBar(r.hitRate()/100, 38))+paint("white", "  "+
		m.text("detail.freshHits", intl.Values{"rate": fmt.Sprintf("%5.1f", r.hitRate())})))
	lines = append(
		lines,
		paint("green", m.text("detail.hits", intl.Values{"count": compact(float64(r.Stats.CacheHits))}))+"  "+
			paint("yellow", m.text("detail.misses", intl.Values{"count": compact(float64(r.Stats.CacheMisses))}))+"  "+
			m.text(
				"detail.merged",
				intl.Values{
					"merged": compact(float64(r.Stats.MergedRequests)),
					"loads":  compact(float64(r.Stats.Loads)),
				},
			),
		m.text("detail.entries", intl.Values{"entries": compact(float64(r.Stats.CacheEntries)),
			"lru": compact(float64(r.Stats.LRUEvictions)), "age": compact(float64(r.Stats.AgeExpirations)),
			"idle": compact(float64(r.Stats.GCCollections))}),
		m.text("detail.executor", intl.Values{"active": r.Active, "queued": r.Queued,
			"rejected": compact(float64(r.Rejected)), "updates": compact(float64(r.Updates))}),
		m.text(
			"detail.outcomes",
			intl.Values{"success": compact(float64(r.Success)), "errors": compact(float64(r.Errors)),
				"retained": compact(float64(r.Retained)), "corrupt": r.Corrupt},
		),
		m.text("detail.writes", intl.Values{"writes": compact(float64(r.Writes)),
			"invalidations": compact(float64(r.Invalidations)), "records": compact(float64(r.SourceRecords))}),
		"",
		paint("cyan", rateLabel+" ")+sparkline(m.rates, rateWidth, 0)+"  "+rateText,
		paint("green", m.text("metric.hitRatio")+" ")+sparkline(m.hits, 48, 100)+fmt.Sprintf("  %.1f%%", r.hitRate()),
		paint("yellow", m.text("metric.latency"))+sparkline(m.latencies, 48, 0)+"  ~"+latencyText(r.P99Micros),
		m.text("detail.runtime", intl.Values{"p50": latencyText(r.P50Micros), "p95": latencyText(r.P95Micros),
			"heap": fmt.Sprintf("%.1f", float64(m.memory.HeapAlloc)/(1<<20)), "gc": m.memory.NumGC,
			"goroutines": runtime.NumGoroutine()}),
		"",
		m.text(
			"detail.suite",
		)+" / "+paint(
			"green",
			progressBar(m.progress(), 40),
		)+fmt.Sprintf(
			"  %.0f%%",
			m.progress()*100,
		),
		paint("dim", m.text("detail.note", intl.Values{"p99": latencyText(r.SuccessP99Micros)})),
		paint("dim", m.text("keys.details")),
	)
	if m.err != nil {
		lines = append(lines, paint("red", m.err.Error()))
	}
	return lines
}

// padColumn aligns translated labels by terminal columns rather than Unicode rune counts.
func padColumn(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-displayWidth(text)))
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

// text formats presentation copy using the model's current language without changing measured data.
func (m model) text(key string, values ...intl.Values) string {
	return m.locale.Text(key, values...)
}

// phaseText translates a scenario by its stable namespace rather than its report label.
func (m model) phaseText(index int, field string) string {
	return m.text("phase." + phases[index].id + "." + field)
}
