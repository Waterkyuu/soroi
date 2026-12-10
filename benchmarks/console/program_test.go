package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// TestProgramQuitDrainsUnderLoad proves keyboard input can stop a running workload through the real loop.
func TestProgramQuitDrainsUnderLoad(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	config := defaultSettings()
	config.records, config.payload, config.workers, config.capacity = 128, 32, 4, 8
	config.duration = time.Hour
	engine := newEngine(config)
	input, keys := io.Pipe()
	defer input.Close()
	defer keys.Close()
	active := make(chan struct{})
	detailsSeen := make(chan struct{})
	englishSeen := make(chan struct{})
	chineseSeen := make(chan struct{})
	var observed sync.Once
	var observedDetails sync.Once
	var observedEnglish sync.Once
	var observedChinese sync.Once
	program := tea.NewProgram(testModel(t, ctx, engine, true), tea.WithContext(ctx), tea.WithInput(input),
		tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler(),
		tea.WithFilter(func(state tea.Model, msg tea.Msg) tea.Msg {
			if _, ok := msg.(tickMsg); ok && state.(model).current.Completed > 0 {
				observed.Do(func() { close(active) })
			}
			if state.(model).details && state.(model).current.Completed > 0 {
				observedDetails.Do(func() { close(detailsSeen) })
				if state.(model).locale.Tag().String() == "en" {
					observedEnglish.Do(func() { close(englishSeen) })
				} else {
					select {
					case <-englishSeen:
						observedChinese.Do(func() { close(chineseSeen) })
					default:
					}
				}
			}
			return msg
		}))
	finished := make(chan runReport, 1)
	go func() {
		final, _ := program.Run()
		if final != nil {
			finished <- final.(model).report
		}
	}()
	select {
	case <-active:
	case <-ctx.Done():
		t.Fatal("terminal never processed telemetry under load")
	}
	if _, err := io.WriteString(keys, "d"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-detailsSeen:
	case <-ctx.Done():
		t.Fatal("terminal did not switch to details while requests were running")
	}
	for _, seen := range []chan struct{}{englishSeen, chineseSeen} {
		if _, err := io.WriteString(keys, "l"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-seen:
		case <-ctx.Done():
			t.Fatal("terminal did not switch language under load")
		}
	}
	if _, err := io.WriteString(keys, "q"); err != nil {
		t.Fatal(err)
	}
	select {
	case report := <-finished:
		if report.Complete || len(report.Phases) != 1 || report.Phases[0].Completed == 0 {
			t.Fatalf("quit lost the partial measured run: %+v", report)
		}
	case <-ctx.Done():
		t.Fatal("keyboard quit did not drain the active workload")
	}
}

// TestProgramCompletesSuite runs actual Bubble Tea messages with finite, real soroi traffic.
func TestProgramCompletesSuite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	config := defaultSettings()
	config.records, config.payload, config.workers, config.capacity = 128, 32, 4, 8
	config.requests, config.delay = 128, 0
	engine := newEngine(config)
	input, keys := io.Pipe()
	defer input.Close()
	defer keys.Close()
	updates := make(chan runReport, 1)
	program := tea.NewProgram(testModel(t, ctx, engine, true), tea.WithContext(ctx), tea.WithInput(input),
		tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler(),
		tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
			if done, ok := msg.(workloadDoneMsg); ok {
				updates <- done.report
			}
			return msg
		}))
	finished := make(chan error, 1)
	go func() {
		_, err := program.Run()
		finished <- err
	}()
	select {
	case report := <-updates:
		if !report.Complete || len(report.Phases) != len(phases) {
			t.Fatalf("program did not execute all phases: %+v", report)
		}
	case <-ctx.Done():
		t.Fatal("program did not finish its workload")
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("automatic program did not exit")
	}
}

// TestReportRoundTrip preserves numeric results and rejects a missing output directory.
func TestReportRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	want := runReport{Complete: true, Records: 1000, Phases: []phaseResult{{Name: "Warm cache", Completed: 100}}}
	if err := writeReport(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got runReport
	if err := json.Unmarshal(data, &got); err != nil || got.Phases[0].Completed != 100 || !got.Complete {
		t.Fatalf("report was not preserved: %+v %v", got, err)
	}
	if err := writeReport(filepath.Join(t.TempDir(), "missing", "report.json"), want); err == nil {
		t.Fatal("report silently disappeared")
	}
}
