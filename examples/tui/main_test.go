package main

import (
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/charmbracelet/x/ansi"
)

// TestShowReplay runs the actual Bubble Tea command loop with no terminal or presentation delays.
func TestShowReplay(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	m := newModel(t.Context(), newSwarm(client))
	m.demo = true
	m.headless = true
	program := tea.NewProgram(
		m,
		tea.WithoutRenderer(),
		tea.WithInput(nil),
		tea.WithOutput(io.Discard),
	)
	last, err := program.Run()
	if err != nil {
		t.Fatal(err)
	}
	final := last.(*model)
	if final.err != nil || final.report.discards != 1 || final.report.loads != 4 || final.report.offline {
		t.Fatalf("incomplete replay: %+v, %v", final.report, final.err)
	}
	trace := final.transcript.String()
	if !strings.Contains(trace, "9,999") || !strings.Contains(trace, "Late reply discarded") {
		t.Fatal(final.transcript.String())
	}
}

// TestKeyboardAndResize exercises action gating, recovery and layout at real terminal sizes.
func TestKeyboardAndResize(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Hour})
	defer client.Close()
	m := newModel(t.Context(), newSwarm(client))
	m.Update(m.start(connect)())
	for _, code := range []rune{tea.KeySpace, 'x', 'x', 'r'} {
		_, cmd := m.Update(tea.KeyPressMsg{Code: code})
		if cmd == nil {
			t.Fatalf("key %q was ignored", code)
		}
		if _, extra := m.Update(tea.KeyPressMsg{Code: 'r'}); extra != nil {
			t.Fatal("accepted overlapping commands")
		}
		m.Update(cmd())
		if m.report.offline {
			if _, extra := m.Update(tea.KeyPressMsg{Code: tea.KeySpace}); extra != nil {
				t.Fatal("accepted a push from the offline source")
			}
		}
	}
	if m.report.shape != heart || m.report.discards != 1 {
		t.Fatalf("old reply won: %+v", m.report)
	}
	for _, size := range []tea.WindowSizeMsg{
		{Width: 120, Height: 36}, {Width: 80, Height: 24}, {Width: 46, Height: 12}, {Width: 1, Height: 1},
	} {
		m.Update(size)
		view := m.View()
		lines := strings.Split(view.Content, "\n")
		if !view.AltScreen || len(lines) > size.Height {
			t.Fatalf("unexpected screen at %v", size)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > size.Width {
				t.Fatalf("line overflow at %v: %q", size, ansi.Strip(line))
			}
		}
	}
}
