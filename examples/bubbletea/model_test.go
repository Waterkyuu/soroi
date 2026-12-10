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
		m := newModel(context.Background(), newEngine(defaultSettings()), false)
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
	m := newModel(context.Background(), newEngine(defaultSettings()), false)
	m.running, m.index = true, 1
	m.current = phaseResult{Name: "Warm cache", Completed: 1000, SourceCalls: 7,
		Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100, MergedRequests: 93, Loads: 7}}
	view := m.View().Content
	for _, want := range []string{"Warm cache", "提前放入缓存", "90.0%", "BACKEND CALLS", "Throughput"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing metric %q", want)
		}
	}
	for _, hidden := range []string{"Executor", "p99", "goroutines", "LRU churn"} {
		if strings.Contains(view, hidden) {
			t.Fatalf("overview exposed detail %q", hidden)
		}
	}
}

// TestDetailsToggleUsesTheSameRun changes presentation without starting or canceling work.
func TestDetailsToggleUsesTheSameRun(t *testing.T) {
	m := newModel(context.Background(), newEngine(defaultSettings()), false)
	m.running, m.index = true, 1
	m.current = phaseResult{Name: "Warm cache", Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100}}
	updated, command := m.Update(tea.KeyPressMsg{Code: 'd'})
	m = updated.(model)
	if command != nil || !m.running || !strings.Contains(m.View().Content, "Executor") {
		t.Fatal("details did not preserve the current workload")
	}
	updated, command = m.Update(tea.KeyPressMsg{Code: 'd'})
	if command != nil || strings.Contains(updated.View().Content, "Executor") {
		t.Fatal("returning to the overview did not hide secondary counters")
	}
}

// TestReadyViewExplainsHowToStart shows one selected activity before allocating the dataset.
func TestReadyViewExplainsHowToStart(t *testing.T) {
	m := newModel(context.Background(), newEngine(defaultSettings()), false)
	for _, want := range []string{"Cold scan", "空缓存", "a: run all", "d: details"} {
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
	m := newModel(context.Background(), newEngine(defaultSettings()), false)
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
