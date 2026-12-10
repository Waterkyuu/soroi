package main

import (
	"context"
	"strings"
	"testing"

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
	for _, want := range []string{"热缓存", "提前放入缓存", "90.0%", "回源次数", "吞吐量"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing metric %q", want)
		}
	}
	for _, hidden := range []string{"执行器", "p99", "goroutines", "LRU 淘汰"} {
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
	for _, want := range []string{"冷扫描", "空缓存", "a: 运行全部", "d: 详情", "l: English"} {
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
	}{{"en", "Warm cache", "CACHE HIT RATE"}, {"zh-CN", "热缓存", "缓存命中率"}} {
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
