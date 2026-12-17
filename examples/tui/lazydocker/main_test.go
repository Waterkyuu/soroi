package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/charmbracelet/x/ansi"
)

// TestContainerControls checks confirmation, the immutable target and the two post-write refreshes.
func TestContainerControls(t *testing.T) {
	var writes, reads, metrics atomic.Int32
	run := func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "ps":
			reads.Add(1)
			return []byte(
				`{"ID":"abc123","Names":"worker","Image":"worker:1","State":"running","Status":"Up 1 minute"}`,
			), nil
		case "stats":
			metrics.Add(1)
			return []byte(`{"CPUPerc":"3.5%","MemUsage":"12MiB / 2GiB"}`), nil
		case "restart":
			if args[1] != "abc123" {
				t.Errorf("target %v", args)
			}
			writes.Add(1)
			return nil, nil
		}
		return nil, errors.New("unexpected command")
	}
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	m := newManager(client, run, 0)
	defer m.close()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for s := range m.list.Updates() {
		if s.Err != nil {
			t.Fatal(s.Err)
		}
		if s.HasData {
			break
		}
	}
	m.selectContainer()
	for s := range m.stats.Updates() {
		if s.Err != nil {
			t.Fatal(s.Err)
		}
		if s.HasData {
			break
		}
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "3.5%") {
		t.Fatal(m.View().Content)
	}
	key := func(code rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: code}); return cmd }
	key('r')
	key(tea.KeyEsc)
	key('y')
	if writes.Load() != 0 || m.busy {
		t.Fatal("canceled restart ran")
	}
	key('r')
	if !strings.Contains(ansi.Strip(m.View().Content), "worker") {
		t.Fatal("missing target")
	}
	cmd := key('y')
	if cmd == nil {
		t.Fatal("missing restart command")
	}
	m.Update(cmd())
	if writes.Load() != 1 || reads.Load() != 2 || metrics.Load() != 2 || m.busy {
		t.Fatalf("writes %d reads %d stats %d", writes.Load(), reads.Load(), metrics.Load())
	}
}

// TestContainerList checks stable navigation and malformed Docker output.
func TestContainerList(t *testing.T) {
	for _, tc := range []struct {
		data  string
		count int
		bad   bool
	}{
		{"", 0, false}, {"broken", 0, true}, {`{"ID":"b","Names":"beta"}
{"ID":"a","Names":"alpha"}`, 2, false},
	} {
		rows, err := containers([]byte(tc.data))
		if (err != nil) != tc.bad || len(rows) != tc.count {
			t.Fatalf("%q: %v %v", tc.data, rows, err)
		}
		if len(rows) > 0 && rows[0].Names != "alpha" {
			t.Fatal("unstable ordering")
		}
	}
}

// TestStaleConfirmation blocks a pending stop when Docker replaces the named container.
func TestStaleConfirmation(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	var reads atomic.Int32
	m := newManager(client, func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "stats" {
			return []byte("{}"), nil
		}
		if args[0] != "ps" {
			t.Errorf("unexpected write: %v", args)
			return nil, errors.New("write")
		}
		if reads.Add(1) == 1 {
			return []byte(`{"ID":"a1","Names":"api","State":"running"}`), nil
		}
		return []byte(`{"ID":"b2","Names":"api","State":"running"}`), nil
	}, 0)
	defer m.close()
	for s := range m.list.Updates() {
		if s.Err != nil {
			t.Fatal(s.Err)
		}
		if s.HasData {
			break
		}
	}
	m.selectContainer()
	m.key("x")
	if m.pending.target.ID != "a1" {
		t.Fatal("missing stop confirmation")
	}
	if _, err := m.list.Refetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.key("y") != nil || m.busy {
		t.Fatal("stale stop command was scheduled")
	}
}

// TestFailedSync never retries a successful write when the follow-up read fails.
func TestFailedSync(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	var writes atomic.Int32
	m := newManager(client, func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "start" {
			writes.Add(1)
			return nil, nil
		}
		if writes.Load() != 0 {
			return nil, errors.New("disconnected")
		}
		return []byte(`{"ID":"c3","Names":"api","State":"exited"}`), nil
	}, 0)
	defer m.close()
	for s := range m.list.Updates() {
		if s.Err != nil {
			t.Fatal(s.Err)
		}
		if s.HasData {
			break
		}
	}
	result, err := m.write.Mutate(context.Background(), action{verb: "start", target: m.list.Snapshot().Data[0]})
	if err != nil || result.SyncErr == nil || writes.Load() != 1 {
		t.Fatalf("write %v sync %v calls %d", err, result.SyncErr, writes.Load())
	}
}
