package main

import (
	"context"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	soroi "github.com/Waterkyuu/soroi"
)

// TestDashboardUsesNightOwl verifies the terminal colors and visible dashboard accents.
func TestDashboardUsesNightOwl(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	view := m.View()
	if want := (color.RGBA{R: 1, G: 22, B: 39, A: 255}); view.BackgroundColor != want {
		t.Fatalf("background = %v, want %v", view.BackgroundColor, want)
	}
	if want := (color.RGBA{R: 214, G: 222, B: 235, A: 255}); view.ForegroundColor != want {
		t.Fatalf("foreground = %v, want %v", view.ForegroundColor, want)
	}
	for _, want := range []string{"\x1b[38;2;127;219;202msoroi", "\x1b[38;2;173;219;103m"} {
		if !strings.Contains(view.Content, want) {
			t.Errorf("dashboard is missing Night Owl accent %q", want)
		}
	}
}

// TestDashboardFitsTerminal verifies wide, compact, and small-terminal rendering boundaries.
func TestDashboardFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{128, 44}, {128, 27}, {128, 26}, {127, 36}, {116, 27}, {116, 24}, {96, 36}, {60, 20}, {30, 8}} {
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

// TestDashboardUsesActualCounters distinguishes dataset scale, actual operation volume, and measured performance.
func TestDashboardUsesActualCounters(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.running, m.index = true, phaseWarm
	m.current = phaseResult{
		Name:           "Warm cache",
		Completed:      1_500_000,
		Seconds:        3,
		AllocatedBytes: 150_000_000,
		Allocations:    3_000_000,
		SourceCalls:    7,
		Stats:          soroi.Stats{CacheHits: 1_400_000, CacheMisses: 100_000},
	}
	m.rate, m.rates = 500_000, []float64{500_000}
	view := m.View().Content
	for _, want := range []string{"缓存读取", "100万", "256 B", "244.1 MiB", "并发 64", "1,500,000", "50万", "B/op", "allocs/op", "100.00", "2.0000", "缓存命中次数", "实际加载次数"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing performance measurement %q", want)
		}
	}
	for _, hidden := range []string{"失败后保留", "自动清理", "p99", "堆内存", "LRU"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("overview exposed capability demonstration %q", hidden)
		}
	}
}

// TestDetailsToggleUsesTheSameRun changes presentation without starting or canceling work.
func TestDetailsToggleUsesTheSameRun(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.running, m.index = true, phaseWarm
	m.current = phaseResult{Name: "Warm cache", Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100}}
	updated, command := m.Update(tea.KeyPressMsg{Code: 'd'})
	m = updated.(model)
	if command != nil || !m.running || !strings.Contains(m.View().Content, "平均次数/秒") {
		t.Fatal("details did not preserve the current workload")
	}
	updated, command = m.Update(tea.KeyPressMsg{Code: 'd'})
	if command != nil || strings.Contains(updated.View().Content, "平均次数/秒") {
		t.Fatal("returning to the overview did not hide secondary counters")
	}
}

// TestReadyViewExplainsHowToStart shows one selected activity before allocating the dataset.
func TestReadyViewExplainsHowToStart(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	for _, want := range []string{"缓存读取", "数据集", "100万", "a: 运行全部", "d: 结果", "l: English"} {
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
	m.cancel, m.running, m.index = cancel, true, phaseWarm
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
	}{{"en", "Cache reads", "THROUGHPUT (ops/s)"}, {"zh-CN", "缓存读取", "吞吐量（次/秒）"}} {
		updated, command := m.Update(tea.KeyPressMsg{Code: 'l'})
		m = updated.(model)
		if command != nil || ctx.Err() != nil || !m.running || m.current.Completed != 1000 || len(m.rates) != 2 {
			t.Fatal("switching language changed the active workload")
		}
		view := m.View().Content
		for _, text := range []string{want.title, want.metric, "1,000"} {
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
	m.rates = []float64{500, 700}
	engine.index = 1
	engine.finished = []phaseResult{{Name: "Load sharing", Completed: 20, Seconds: 1, P99Micros: 4,
		Stats: soroi.Stats{CacheHits: 20}}}
	m.sample(now)
	if len(m.rates) != 0 || m.rate != 0 || m.throughputText() != "等待采样" {
		t.Fatal("new phase kept old throughput samples or invented a rate")
	}
	if m.current.P99Micros != 4 {
		t.Fatal("new phase retained old latency data")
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
			m.rates = []float64{99}
			updated, cmd := m.Update(tea.KeyPressMsg{Code: test.key})
			m = updated.(model)
			if cmd != nil {
				t.Fatal("navigation started work")
			}
			if test.cleared {
				// Idle ticks must not refill a newly selected chart from the last engine snapshot.
				updated, _ = m.Update(tickMsg(time.Unix(100, 0)))
				m = updated.(model)
				if len(m.rates) != 0 || m.throughputText() != "等待采样" {
					t.Fatal("selected phase retained previous charts")
				}
			} else if len(m.rates) != 1 || m.rate != 99 {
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
	m.suite = true
	m.rates = []float64{100}
	engine.index = 1
	engine.finished = []phaseResult{{Name: "Load sharing", Completed: 100, Seconds: 1}}
	updated, _ := m.Update(workloadDoneMsg{report: runReport{Complete: true}})
	m = updated.(model)
	if m.running || m.focusedPhase() != 1 || m.current.Name != "Load sharing" || len(m.rates) != 1 || !m.details {
		t.Fatal("completion lost the finished workload or result table")
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: 'd'})
	if updated.(model).details || strings.Contains(updated.View().Content, "平均次数/秒") {
		t.Fatal("completed results prevented returning to step-specific evidence")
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

// TestCompletedSuiteShowsPerformanceTable keeps all measured workloads visible after completion.
func TestCompletedSuiteShowsPerformanceTable(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.width, m.height, m.suite, m.details = 76, 24, true, true
	for index, phase := range phases {
		var sourceRecords uint64
		if index == phaseBatch {
			sourceRecords = 510
		}
		m.results = append(
			m.results,
			phaseResult{
				Name:           phase.name,
				Completed:      1000,
				Seconds:        2,
				AllocatedBytes: 100_000,
				Allocations:    2000,
				SourceCalls:    7,
				SourceRecords:  sourceRecords,
				Stats:          soroi.Stats{CacheHits: 900},
			},
		)
	}
	m.report = runReport{Complete: true, Phases: m.results}
	view := m.View().Content
	if !strings.Contains(view, "1000 次查询 / 510 个后端键") {
		t.Fatal("completed batch summary did not show both request and backend key counts")
	}
	for _, want := range []string{"合计完成", "平均次数/秒", "4,000", "500", "B/op", "allocs/op", "缓存读取", "混合读写", "100万", "实际加载次数", "缓存命中次数", "900"} {
		if !strings.Contains(view, want) {
			t.Fatalf("completed performance summary is missing %q", want)
		}
	}
}

// TestWorkloadEvidenceUsesEachStepsCounters keeps cache, coalescing, and batching evidence tied to its own workload.
func TestWorkloadEvidenceUsesEachStepsCounters(t *testing.T) {
	for _, test := range []struct {
		// index selects the workload whose advantage is being demonstrated.
		index int
		// result contains only this workload's measured counters.
		result phaseResult
		// visible identifies the labels and values needed to interpret this workload.
		visible []string
	}{
		{phaseWarm, phaseResult{Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100}, SourceCalls: 7},
			[]string{"缓存命中次数", "900", "命中率", "90.0%", "实际加载次数", "7"}},
		{phaseSharing, phaseResult{Completed: 640, Stats: soroi.Stats{MergedRequests: 630}, SourceCalls: 10},
			[]string{"查询次数", "640", "合并的请求次数", "630", "实际加载次数", "10"}},
		{phaseBatch, phaseResult{Completed: 1_000, SourceRecords: 640, SourceCalls: 10},
			[]string{"查询次数", "1000", "后端收到的键数", "640", "实际加载次数", "10"}},
		{phaseMixed, phaseResult{Stats: soroi.Stats{CacheHits: 850}, Writes: 100, SourceCalls: 50},
			[]string{"缓存命中次数", "850", "修改缓存次数", "100", "实际加载次数", "50"}},
	} {
		m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
		m.selected = test.index
		m.current = test.result
		m.current.Name = phases[test.index].name
		view := m.View().Content
		for _, want := range test.visible {
			if !strings.Contains(view, want) {
				t.Fatalf("%s is missing %q", m.current.Name, want)
			}
		}
		// Selecting another completed workload must replace the evidence instead of summing both steps.
		next := (test.index + 1) % len(phases)
		m.results = []phaseResult{{Name: phases[next].name, SourceCalls: 12345}}
		m.selected = next
		if m.focusedResult().SourceCalls != 12345 {
			t.Fatal("navigation mixed counters from different steps")
		}
	}
}

// TestCompactBatchViewShowsBackendKeys keeps direct batch evidence visible in a small terminal.
func TestCompactBatchViewShowsBackendKeys(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.width, m.height, m.selected = 60, 20, phaseBatch
	m.current = phaseResult{Name: phases[phaseBatch].name, Completed: 64, SourceRecords: 32, SourceCalls: 2}
	view := m.View().Content
	for _, want := range []string{"已完成操作 64", "后端收到的键数 32", "实际加载次数 2"} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact batch view is missing %q", want)
		}
	}
}

// TestGroupedMetricTableKeepsCountersAndControlsVisible preserves all metrics while adding row and column boundaries.
func TestGroupedMetricTableKeepsCountersAndControlsVisible(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.width, m.height = 116, 27
	m.selected = phaseMixed
	m.current = phaseResult{Name: "Mixed writes", Completed: 25_665_501, Seconds: 6,
		AllocatedBytes: 100_000_000, Allocations: 2_000_000,
		SourceCalls: 1_283_100, Writes: 2_566_600, Stats: soroi.Stats{CacheHits: 20_514_800}}
	view := m.View().Content
	for _, want := range []string{"┌", "┬", "├", "┼", "└", "┴", "│", "吞吐量（次/秒）", "B/op", "allocs/op",
		"缓存命中次数", "修改缓存次数", "实际加载次数", "2051.48万", "256.66万", "128.31万",
		"25,665,501", "本项累计分配", "a: 运行全部", "q: 退出"} {
		if !strings.Contains(view, want) {
			t.Fatalf("grouped table omitted %q", want)
		}
	}
	m.height = 24
	view = m.View().Content
	for _, want := range []string{"┌", "┼", "└", "缓存命中次数", "修改缓存次数", "实际加载次数", "25,665,501", "q: 退出"} {
		if !strings.Contains(view, want) {
			t.Fatalf("short view omitted %q", want)
		}
	}
}

// TestSimulatedDelayHeadingMatchesTheWorkload hides unused settings and highlights delay that affects throughput.
func TestSimulatedDelayHeadingMatchesTheWorkload(t *testing.T) {
	for _, delay := range []time.Duration{0, 2 * time.Millisecond} {
		config := defaultSettings()
		config.delay = delay
		m := testModel(t, context.Background(), newEngine(config), false)
		for index := range phases {
			m.selected = index
			view := m.View().Content
			wantDelay := delay > 0 && (index == phaseSharing || index == phaseBatch)
			if strings.Contains(view, "模拟加载延迟") != wantDelay {
				t.Fatalf("workload %s showed the wrong delay setting for %s", phases[index].name, delay)
			}
			if wantDelay && !strings.Contains(view, "\x1b[1m\x1b[38;2;239;83;80m模拟加载延迟 2ms") {
				t.Fatal("the nonzero delay heading was not bold and red")
			}
		}
	}
}

// TestResultsIdentifyDelayedWorkloads distinguishes the source wait from soroi processing in the final table.
func TestResultsIdentifyDelayedWorkloads(t *testing.T) {
	m := testModel(t, context.Background(), newEngine(defaultSettings()), false)
	m.details = true
	m.results = []phaseResult{{Name: phases[phaseWarm].name, Completed: 100}}
	if strings.Contains(m.View().Content, "模拟加载延迟") {
		t.Fatal("an unused delay appeared for cached reads")
	}
	m.results = append(m.results, phaseResult{Name: phases[phaseSharing].name, Completed: 100})
	if !strings.Contains(m.View().Content, "模拟加载延迟 2ms") {
		t.Fatal("results concealed a measured workload's source delay")
	}
	m.engine.config.delay = 0
	if strings.Contains(m.View().Content, "模拟加载延迟") {
		t.Fatal("disabled delay remained in the results")
	}
}
