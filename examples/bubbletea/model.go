package main

import (
	"context"
	"fmt"
	"image/color"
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
}

// newModel constructs a ready dashboard without starting workers or allocating a dataset.
func newModel(ctx context.Context, engine *engine, auto bool) (model, error) {
	catalog, err := loadCatalog()
	if err != nil {
		return model{}, err
	}
	return model{
		catalog: catalog,
		locale:  catalog.Locale("zh-CN"),
		ctx:     ctx,
		engine:  engine,
		auto:    auto,
		index:   -1,
		width:   128,
		height:  44,
		results: make([]phaseResult, 0),
		rates:   make([]float64, 0, 60),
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
		if m.report.Complete && m.suite {
			m.details = true
		}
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
		return
	}
	index, preparing, current, results := m.engine.snapshot()
	if current.Name == "" && len(results) > 0 {
		current = results[len(results)-1]
	}
	m.preparing, m.results = preparing, results
	if current.Name == "" {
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
}

// resetHistory discards phase-owned chart samples and waits for a new rate interval.
func (m *model) resetHistory() {
	m.rates = m.rates[:0]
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
	if m.details && m.width >= 76 && m.height >= 24 {
		lines = m.detailLines(status)
	}
	if m.width < 76 || m.height < 24 {
		r := m.focusedResult()
		lines = []string{
			"soroi / " + status,
			m.datasetLine(),
			m.configurationLine(),
			m.phaseText(m.focusedPhase(), "title"),
			m.text("perf.volume", intl.Values{"completed": m.locale.Number(float64(r.Completed))}),
			m.text("perf.speed", intl.Values{"rate": m.rateValue(r)}),
			m.text(
				"perf.compactCounts",
				intl.Values{
					"hits":  m.countText(float64(r.Stats.CacheHits)),
					"loads": m.countText(float64(r.SourceCalls)),
				},
			),
			m.text("keys.compactRun") + "  " + m.text("keys.language"),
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

// focusedResult reads only the displayed workload's counters, including completed manual selections.
func (m model) focusedResult() phaseResult {
	name := phases[m.focusedPhase()].name
	if m.current.Name == name {
		return m.current
	}
	for _, result := range m.results {
		if result.Name == name {
			return result
		}
	}
	return phaseResult{}
}

// datasetLine makes configured source volume visible independently of how many operations have completed.
func (m model) datasetLine() string {
	config := m.engine.config
	return m.text("perf.dataset", intl.Values{"records": m.countText(float64(config.records)),
		"payload": config.payload, "mib": fmt.Sprintf("%.1f", float64(config.records)*float64(config.payload)/(1<<20))})
}

// configurationLine separates concurrent callers from the per-workload admission budget.
func (m model) configurationLine() string {
	config := m.engine.config
	limit := m.text("perf.duration", intl.Values{"seconds": fmt.Sprintf("%.1f", config.duration.Seconds())})
	if config.requests > 0 {
		limit = m.text("perf.requests", intl.Values{"count": m.countText(float64(config.requests))})
	}
	return m.text("perf.configuration", intl.Values{"workers": config.workers, "limit": limit})
}

// workloadLine reports the addressed key count and cache limit without displaying an unused delay setting.
func (m model) workloadLine(index int) string {
	config := m.engine.config
	line := m.text(
		"perf.workingSet",
		intl.Values{"records": m.countText(float64(config.workingSet(index)))},
	)
	if index == phaseChurn || index == phaseBatch {
		line += m.text("perf.capacity", intl.Values{"count": m.countText(float64(config.capacity))})
	}
	return line
}

// simulatedDelayLine emphasizes an applied source wait because it contributes to observed throughput.
func (m model) simulatedDelayLine(index int) string {
	if m.engine.config.delay <= 0 || (index != phaseSharing && index != phaseBatch) {
		return ""
	}
	text := m.text("perf.simulatedDelay", intl.Values{"delay": m.engine.config.delay.String()})
	return "\x1b[1m" + paint("red", text) + "\x1b[22m"
}

// rateValue shows interval throughput during a run and the workload's measured mean after it finishes.
func (m model) rateValue(r phaseResult) string {
	if r.Name == "" {
		return "--"
	}
	if m.running {
		if len(m.rates) == 0 {
			return "--"
		}
		return m.countText(m.rate)
	}
	return m.countText(r.rate())
}

// allocationValues formats per-operation process deltas without rounding a small positive allocation to zero.
func (m model) allocationValues(r phaseResult) (bytes, objects string) {
	if r.Completed == 0 {
		return "--", "--"
	}
	bytes, objects = fmt.Sprintf("%.2f", r.bytesPerOp()), fmt.Sprintf("%.4f", r.allocationsPerOp())
	if r.AllocatedBytes > 0 && r.bytesPerOp() < 0.01 {
		bytes = "<0.01"
	}
	if r.Allocations > 0 && r.allocationsPerOp() < 0.0001 {
		objects = "<0.0001"
	}
	return bytes, objects
}

// evidence chooses counters that explain the current workload's advantage, independently of other steps.
func (m model) evidence(index int, r phaseResult) (leftLabel, leftValue, rightLabel, rightValue string) {
	leftLabel, leftValue = m.text("evidence.cacheHits"), m.countText(float64(r.Stats.CacheHits))
	rightLabel, rightValue = m.text("evidence.hitRate"), fmt.Sprintf("%.1f%%", r.hitRate())
	switch index {
	case phaseChurn:
		leftLabel, leftValue = m.text("evidence.entries"), m.countText(float64(r.Stats.CacheEntries))
		rightLabel, rightValue = m.text("evidence.evictions"), m.countText(float64(r.Stats.LRUEvictions))
	case phaseSharing:
		leftLabel, leftValue = m.text("evidence.requests"), m.countText(float64(r.Completed))
		rightLabel, rightValue = m.text("evidence.merged"), m.countText(float64(r.Stats.MergedRequests))
	case phaseBatch:
		leftLabel, leftValue = m.text("evidence.records"), m.countText(float64(r.SourceRecords))
		average := 0.0
		if r.SourceCalls > 0 {
			average = float64(r.SourceRecords) / float64(r.SourceCalls)
		}
		rightLabel, rightValue = m.text("evidence.batchSize"), fmt.Sprintf("%.1f", average)
	case phaseMixed:
		rightLabel, rightValue = m.text("evidence.writes"), m.countText(float64(r.Writes))
	}
	if r.Name == "" {
		leftValue, rightValue = "--", "--"
	}
	return leftLabel, leftValue, rightLabel, rightValue
}

// overviewLines combines step-specific cache evidence with shared throughput and allocation measurements.
func (m model) overviewLines(status string) []string {
	index, r := m.focusedPhase(), m.focusedResult()
	title := m.phaseText(index, "title")
	if m.preparing {
		title = m.text("overview.preparing")
	}
	allocated, allocations := m.allocationValues(r)
	leftLabel, leftValue, rightLabel, rightValue := m.evidence(index, r)
	actualLoads := "--"
	if r.Name != "" {
		actualLoads = m.countText(float64(r.SourceCalls))
	}
	lines := []string{
		paint("cyan", "soroi") + paint("dim", " / "+m.text("app.lab")),
		m.datasetLine(),
		paint("dim", m.configurationLine()),
		paint("dim", m.workloadLine(index)),
		paint(
			"dim",
			m.text(
				"overview.step",
				intl.Values{"current": fmt.Sprintf("%02d", index+1), "total": fmt.Sprintf("%02d", len(phases))},
			),
		) + "    " + paint(
			"green",
			status,
		),
		paint("white", title),
		paint("dim", m.phaseText(index, "description")),
		m.simulatedDelayLine(index),
	}
	metrics := metricTable(
		[3]string{m.text("perf.rateLabel"), "B/op", "allocs/op"},
		[3]string{m.rateValue(r), allocated, allocations},
		[3]string{leftLabel, rightLabel, m.text("evidence.loads")},
		[3]string{leftValue, rightValue, actualLoads},
	)
	lines = append(lines, metrics...)
	errorRow := len(lines) + 2
	lines = append(
		lines,
		m.text("perf.volume", intl.Values{"completed": m.locale.Number(float64(r.Completed))}),
		m.text(
			"perf.resources",
			intl.Values{
				"seconds":   fmt.Sprintf("%.1f", r.Seconds),
				"allocated": fmt.Sprintf("%.2f", float64(r.AllocatedBytes)/(1<<20)),
			},
		),
		paint("dim", m.text("perf.errors", intl.Values{"errors": r.Errors + r.Rejected, "corrupt": r.Corrupt})),
		paint("dim", m.text("metric.throughput")),
		paint("cyan", sparkline(m.rates, 48, 0))+"  "+m.throughputText(),
		"",
		paint("dim", m.text("metric.progress")),
		paint("green", progressBar(m.progress(), 48))+fmt.Sprintf("  %.0f%%", 100*m.progress()),
		"",
		m.text("keys.run"),
		paint("dim", m.text("keys.overview")),
		paint("dim", m.text("perf.allocationScope")),
	)
	if m.err != nil {
		lines[errorRow] = paint("red", m.err.Error())
	}
	// Remove optional spacing before clipping so shorter windows retain the table and every measurement.
	for i := len(lines) - 1; i >= 0 && len(lines) > m.height; i-- {
		if lines[i] == "" {
			lines = append(lines[:i], lines[i+1:]...)
		}
	}
	if m.width >= 116 {
		for i, right := range gopher(m.monochrome) {
			row := i + 4
			if row < len(lines) {
				lines[row] += strings.Repeat(" ", max(2, 80-displayWidth(lines[row]))) + right
			}
		}
	}
	return lines
}

// metricTable separates performance and workload evidence into two groups of three 20-column cells.
func metricTable(headers, values, evidenceHeaders, evidenceValues [3]string) []string {
	segment := strings.Repeat("─", 22)
	border := func(left, middle, right string) string {
		return paint("dim", left+segment+middle+segment+middle+segment+right)
	}
	row := func(cells [3]string, shade string) string {
		line := paint("dim", "│")
		for _, cell := range cells {
			line += " " + paint(shade, padColumn(cell, 20)) + " " + paint("dim", "│")
		}
		return line
	}
	return []string{
		border("┌", "┬", "┐"),
		row(headers, "white"),
		row(values, "green"),
		border("├", "┼", "┤"),
		row(evidenceHeaders, "white"),
		row(evidenceValues, "green"),
		border("└", "┴", "┘"),
	}
}

// detailLines reports performance and cache evidence for each workload separately.
func (m model) detailLines(status string) []string {
	delayNotice := ""
	if m.engine.config.delay > 0 {
		for i, scenario := range phases {
			if i != phaseSharing && i != phaseBatch {
				continue
			}
			measured := m.running && m.index == i
			for _, result := range m.results {
				measured = measured || result.Name == scenario.name
			}
			if measured {
				text := m.text("perf.simulatedDelayFor", intl.Values{
					"delay":     m.engine.config.delay.String(),
					"workloads": m.phaseText(phaseSharing, "title") + " / " + m.phaseText(phaseBatch, "title"),
				})
				delayNotice = "\x1b[1m" + paint("red", text) + "\x1b[22m"
				break
			}
		}
	}
	lines := []string{
		paint("cyan", "soroi") + " / " + m.text("detail.title") + "    " + status,
		m.datasetLine(), m.configurationLine(), delayNotice,
		paint("white", padColumn(m.text("table.scenario"), 22)+padColumn(m.text("table.mean"), 14)+
			padColumn("B/op", 13)+padColumn("allocs/op", 13)+m.text("table.errors")),
	}
	measured := make([]phaseResult, len(phases))
	var completed uint64
	for i, scenario := range phases {
		var r phaseResult
		for _, result := range m.results {
			if result.Name == scenario.name {
				r = result
			}
		}
		if m.running && m.index == i {
			r = m.current
		}
		measured[i] = r
		rate, failures := "--", "--"
		if r.Name != "" {
			completed += r.Completed
			rate = m.countText(r.rate())
			failures = fmt.Sprintf("%d", r.Errors+r.Rejected+r.Corrupt)
		}
		allocated, allocations := m.allocationValues(r)
		lines = append(
			lines,
			padColumn(
				m.phaseText(i, "title"),
				22,
			)+padColumn(
				rate,
				14,
			)+padColumn(
				allocated,
				13,
			)+padColumn(
				allocations,
				13,
			)+failures,
		)
	}
	lines = append(
		lines,
		"",
		paint(
			"white",
			padColumn(m.text("table.scenario"), 22)+padColumn(m.text("evidence.summary"), 34)+m.text("evidence.loads"),
		),
	)
	for i, r := range measured {
		label, value, _, _ := m.evidence(i, r)
		actualLoads := "--"
		if r.Name != "" {
			actualLoads = m.countText(float64(r.SourceCalls))
		}
		lines = append(lines, padColumn(m.phaseText(i, "title"), 22)+padColumn(label+" "+value, 34)+actualLoads)
	}
	lines = append(lines, "", m.text("perf.total", intl.Values{"count": m.locale.Number(float64(completed))}),
		m.text("perf.allocationScope"), m.text("perf.summaryNote"), "", m.text("keys.details"))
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
