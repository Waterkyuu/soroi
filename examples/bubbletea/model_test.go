package main

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	soroi "github.com/Waterkyuu/soroi"
)

// TestDashboardFitsTerminal verifies wide, compact, and small-terminal rendering boundaries.
func TestDashboardFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{128, 44}, {96, 36}, {60, 20}, {30, 8}} {
		m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
		m.width, m.height = size[0], size[1]
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) > size[1] {
			t.Fatalf("view has %d lines for %v", len(lines), size)
		}
		for _, line := range lines {
			if displayWidth(line) > size[0] {
				t.Fatalf("view exceeds %v: %q", size, line)
			}
		}
	}
}

// TestDashboardUsesActualCounters distinguishes cache decisions from physical source work.
func TestDashboardUsesActualCounters(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.running, m.index = true, 1
	m.current = phaseResult{Name: "Warm cache", Completed: 1000, SourceCalls: 7,
		Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100, MergedRequests: 93, Loads: 7}}
	view := m.View().Content
	for _, want := range []string{"重复读取", "已经放进缓存", "90.0%", "实际加载次数", "处理速度"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing metric %q", want)
		}
	}
	for _, hidden := range []string{"执行器", "p99", "goroutines", "缓存容量限制"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("overview exposed detail %q", hidden)
		}
	}
}

// TestDetailsToggleUsesTheSameRun changes presentation without starting or canceling work.
func TestDetailsToggleUsesTheSameRun(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.running, m.index = true, 1
	m.current = phaseResult{Name: "Warm cache", Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100}}
	updated, command := m.Update(tea.KeyPressMsg{Code: 'd'})
	m = updated.(model)
	if command != nil || !m.running || !strings.Contains(m.View().Content, "执行器") {
		t.Fatal("details did not preserve the current workload")
	}
	updated, command = m.Update(tea.KeyPressMsg{Code: 'd'})
	if command != nil || strings.Contains(updated.View().Content, "执行器") {
		t.Fatal("returning to the overview did not hide secondary counters")
	}
}

// TestReadyViewExplainsHowToStart shows one selected activity before allocating the dataset.
func TestReadyViewExplainsHowToStart(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	for _, want := range []string{"首次读取", "缓存为空", "a: 运行全部", "d: 详情", "l: English"} {
		if !strings.Contains(m.View().Content, want) {
			t.Fatalf("ready screen did not explain %q", want)
		}
	}
}

// TestChineseGuidanceRespectsTerminalColumns handles wide glyphs without clipping half a character.
func TestChineseGuidanceRespectsTerminalColumns(t *testing.T) {
	if displayWidth("缓存") != 4 {
		t.Fatal("Chinese glyphs must occupy two terminal columns")
	}
	line := fitLine(paint("dim", "缓存状态"), 5)
	if displayWidth(line) != 4 || !strings.Contains(line, "缓存") || strings.Contains(line, "状态") {
		t.Fatalf("wide text was clipped incorrectly: %q", line)
	}
}

// TestDashboardQuitCancelsWork prevents late completion messages from restarting the UI.
func TestDashboardQuitCancelsWork(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel, m.running = cancel, true
	updated, quit := m.Update(tea.KeyPressMsg{Code: 'q'})
	if ctx.Err() == nil || quit != nil || !updated.(model).quitting {
		t.Fatal("quit must cancel active work and wait for its drain result")
	}
	if _, next := updated.Update(tickMsg{}); next != nil {
		t.Fatal("late telemetry restarted a command")
	}
	if _, next := updated.Update(workloadDoneMsg{}); next == nil {
		t.Fatal("drained workload did not release the terminal")
	}
}

// testModel fails at setup if the embedded catalogs cannot be compiled.
func testModel(t *testing.T, ctx context.Context, engine *engine, auto bool) model {
	t.Helper()
	m, err := newModel(ctx, engine, auto)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestLanguageTogglePreservesRun changes all visible copy without touching workload ownership.
func TestLanguageTogglePreservesRun(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.cancel, m.running, m.index = cancel, true, 1
	m.current = phaseResult{Name: "Warm cache", Completed: 1000, SourceCalls: 7,
		Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100}}
	m.rates = []float64{10, 20}
	for _, want := range []struct {
		// language is the expected bound catalog after a key press.
		language string
		// title identifies translated scenario text rather than a message key.
		title string
		// metric identifies a translated measurement with preserved numeric evidence.
		metric string
	}{{"en", "Repeated reads", "READS FROM CACHE"}, {"zh-CN", "重复读取", "从缓存读取的比例"}} {
		updated, command := m.Update(tea.KeyPressMsg{Code: 'l'})
		m = updated.(model)
		if command != nil || ctx.Err() != nil || !m.running || m.current.Completed != 1000 || len(m.rates) != 2 {
			t.Fatal("switching language changed the active workload")
		}
		view := m.View().Content
		for _, text := range []string{want.title, want.metric, "90.0%"} {
			if !strings.Contains(view, text) {
				t.Fatalf("%s is missing %q", want.language, text)
			}
		}
		if m.locale.Tag().String() != want.language {
			t.Fatalf("selected %s instead of %s", m.locale.Tag(), want.language)
		}
	}
}

// TestBilingualViewsFitTerminal checks every phase in both languages and both presentations.
func TestBilingualViewsFitTerminal(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	for _, language := range []string{"en", "zh-CN"} {
		m.locale = m.catalog.Locale(language)
		for index := range phases {
			m.selected = index
			for _, size := range [][2]int{{128, 36}, {76, 33}, {60, 20}, {30, 8}} {
				m.width, m.height = size[0], size[1]
				for _, details := range []bool{false, true} {
					m.details = details
					lines := strings.Split(m.View().Content, "\n")
					if len(lines) > m.height {
						t.Fatalf("%s has too many rows", language)
					}
					for _, line := range lines {
						if displayWidth(line) > m.width {
							t.Fatalf("%s exceeds %v: %q", language, size, line)
						}
					}
				}
			}
		}
	}
}

// TestPhaseChangeResetsHistory keeps the previous phase out of the next phase's charts and rate baseline.
func TestPhaseChangeResetsHistory(t *testing.T) {
	engine := newEngine(defaultSettings())
	m := testModel(t, context.Background(), engine, false)
	now := time.Unix(100, 0)
	m.running, m.index, m.previous, m.rate = true, 0, 1000, 500
	m.sampledAt = now.Add(-time.Second)
	m.rates, m.hits, m.latencies = []float64{500, 700}, []float64{10, 20}, []float64{100, 200}
	engine.index = 1
	engine.finished = []phaseResult{{Name: "Warm cache", Completed: 20, Seconds: 1, P99Micros: 4,
		Stats: soroi.Stats{CacheHits: 20}}}
	m.sample(now)
	if len(m.rates) != 0 || m.rate != 0 || m.throughputText() != "等待采样" {
		t.Fatal("new phase kept old throughput samples or invented a rate")
	}
	if len(m.hits) != 1 || m.hits[0] != 100 || len(m.latencies) != 1 || m.latencies[0] != 4 {
		t.Fatal("new phase kept old hit or latency samples")
	}
	engine.finished[0].Completed = 40
	m.sample(now.Add(200 * time.Millisecond))
	if len(m.rates) != 1 || m.rates[0] != 100 || m.throughputText() != "每秒 100次" {
		t.Fatalf("new phase used the previous phase's counter baseline: %v", m.rates)
	}
	m.running = false
	m.sample(now.Add(400 * time.Millisecond))
	if m.throughputText() != "每秒 100次" || len(m.rates) != 1 {
		t.Fatal("idle ticks changed the completed phase's throughput history")
	}
}

// TestScenarioSelectionClearsOnlyChangedIdleCharts handles manual navigation without erasing a live run.
func TestScenarioSelectionClearsOnlyChangedIdleCharts(t *testing.T) {
	for _, test := range []struct {
		// name identifies the navigation boundary being exercised.
		name string
		// key is the navigation input passed through the model update loop.
		key rune
		// selected is the initial idle selection.
		selected int
		// running keeps the active phase in focus while the idle selection changes.
		running bool
		// cleared reports whether the displayed phase actually changes.
		cleared bool
	}{
		{name: "next idle phase", key: 'j', selected: 0, cleared: true},
		{name: "previous idle phase", key: 'k', selected: 1, cleared: true},
		{name: "first boundary", key: 'k', selected: 0},
		{name: "last boundary", key: 'j', selected: len(phases) - 1},
		{name: "selection during run", key: 'j', selected: 0, running: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
			m.selected, m.running, m.index, m.rate = test.selected, test.running, 0, 99
			m.rates, m.hits, m.latencies = []float64{99}, []float64{90}, []float64{4}
			updated, cmd := m.Update(tea.KeyPressMsg{Code: test.key})
			m = updated.(model)
			if cmd != nil {
				t.Fatal("navigation started work")
			}
			if test.cleared {
				// Idle ticks must not refill a newly selected chart from the last engine snapshot.
				updated, _ = m.Update(tickMsg(time.Unix(100, 0)))
				m = updated.(model)
				if len(m.rates)+len(m.hits)+len(m.latencies) != 0 || m.throughputText() != "等待采样" {
					t.Fatal("selected phase retained previous charts")
				}
			} else if len(m.rates) != 1 || m.rate != 99 || len(m.hits) != 1 || len(m.latencies) != 1 {
				t.Fatal("unchanged displayed phase lost its charts")
			}
		})
	}
}

// TestCompletionKeepsChartFocus binds the frozen charts to the last phase rather than an old idle selection.
func TestCompletionKeepsChartFocus(t *testing.T) {
	engine := newEngine(defaultSettings())
	m := testModel(t, context.Background(), engine, false)
	m.running, m.index, m.selected, m.rate = true, 1, 0, 100
	m.rates = []float64{100}
	engine.index = 1
	engine.finished = []phaseResult{{Name: "Warm cache", Completed: 100, Seconds: 1}}
	updated, _ := m.Update(workloadDoneMsg{report: runReport{Complete: true}})
	m = updated.(model)
	if m.running || m.focusedPhase() != 1 || m.current.Name != "Warm cache" || len(m.rates) != 1 {
		t.Fatal("completion changed the displayed phase without changing its charts")
	}
}

// TestReadableNumbersAndRates renders Chinese magnitudes and units without unexplained metric abbreviations.
func TestReadableNumbersAndRates(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	for _, test := range []struct {
		// language selects the display conventions under test.
		language string
		// value is a measured counter or rate before presentation rounding.
		value float64
		// count is the expected localized magnitude.
		count string
		// rate is the complete rate label shown beside the history.
		rate string
	}{
		{language: "zh-CN", value: 0, count: "0", rate: "每秒 0次"},
		{language: "zh-CN", value: 2400, count: "2400", rate: "每秒 2400次"},
		{language: "zh-CN", value: 16384, count: "1.64万", rate: "每秒 1.64万次"},
		{language: "zh-CN", value: 152200, count: "15.22万", rate: "每秒 15.22万次"},
		{language: "zh-CN", value: 4800000, count: "480万", rate: "每秒 480万次"},
		{language: "zh-CN", value: 120000000, count: "1.2亿", rate: "每秒 1.2亿次"},
		{language: "en", value: 100, count: "100", rate: "100 operations/s"},
		{language: "en", value: 4800000, count: "4.8M", rate: "4.8M operations/s"},
	} {
		m.locale = m.catalog.Locale(test.language)
		m.rate, m.rates = test.value, []float64{test.value}
		if m.countText(test.value) != test.count || m.throughputText() != test.rate {
			t.Fatalf(
				"%s %v displayed %q and %q",
				test.language,
				test.value,
				m.countText(test.value),
				m.throughputText(),
			)
		}
		m.rates = m.rates[:0]
		if m.throughputText() != m.text("metric.waiting") {
			t.Fatal("a missing sample was presented as a measured rate")
		}
	}
}

// TestReadableRateFitsDetails preserves the full rate label in the smallest supported details view.
func TestReadableRateFitsDetails(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.width, m.height, m.details = 76, 33, true
	m.rate, m.rates = 4_800_000, []float64{4_800_000}
	if !strings.Contains(m.View().Content, "每秒 480万次") {
		t.Fatal("the readable rate was clipped from the details view")
	}
}
