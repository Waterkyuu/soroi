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
	m.current = phaseResult{Name: "Warm cache", Completed: 1000, SourceCalls: 7,
		Stats: soroi.Stats{CacheHits: 900, CacheMisses: 100, MergedRequests: 93, Loads: 7}}
	view := m.View().Content
	for _, want := range []string{"90.0%", "900", "100", "93", "source", "p99", "Throughput"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing metric %q", want)
		}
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
