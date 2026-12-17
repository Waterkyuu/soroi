package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Waterkyuu/soroi"
	"github.com/charmbracelet/x/ansi"
)

// queryLine returns a single visible query so a different row cannot satisfy an assertion.
func queryLine(t *testing.T, m *manager, name string) string {
	t.Helper()
	screen := ansi.Strip(m.View().Content)
	for line := range strings.SplitSeq(screen, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), name+" ") {
			return line
		}
	}
	t.Fatalf("missing query %q in %s", name, screen)
	return ""
}

// TestSubscriptionSwitch follows real handles and verifies that only the new selection keeps polling.
func TestSubscriptionSwitch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var oldReads, newReads atomic.Int32
		run := func(_ context.Context, args ...string) ([]byte, error) {
			if args[0] == "ps" {
				return []byte(`{"ID":"a","Names":"cache","State":"running"}
{"ID":"b","Names":"proxy","State":"running"}`), nil
			}
			if args[len(args)-1] == "a" {
				oldReads.Add(1)
			} else {
				newReads.Add(1)
			}
			return []byte(`{"CPUPerc":"4%"}`), nil
		}
		client := soroi.NewClient(soroi.Options{})
		defer client.Close()
		m := newManager(client, run, 5*time.Second)
		defer m.close()
		m.Update(tea.WindowSizeMsg{Width: 96, Height: 34})
		synctest.Wait()
		m.selectContainer()
		synctest.Wait()
		if !strings.Contains(queryLine(t, m, "stats/cache"), "Subscribed") {
			t.Fatal("cache should be subscribed")
		}
		m.key("j")
		synctest.Wait()
		time.Sleep(6 * time.Second)
		synctest.Wait()
		if oldReads.Load() != 1 || newReads.Load() != 2 {
			t.Fatalf("cache reads %d, proxy reads %d", oldReads.Load(), newReads.Load())
		}
		if !strings.Contains(queryLine(t, m, "stats/cache"), "Unsubscribed") {
			t.Fatal("old subscription remains visible")
		}
		for _, key := range []string{"containers", "stats/proxy"} {
			if !strings.Contains(queryLine(t, m, key), "Subscribed") {
				t.Fatal(key)
			}
		}
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		if !strings.Contains(queryLine(t, m, "stats/proxy"), "Subscribed") ||
			!strings.Contains(m.View().Content, "quit") {
			t.Fatal("compact layout lost controls")
		}
	})
}

// TestActionRefreshPanel separates per-key receipts from subsequent periodic or manual reads.
func TestActionRefreshPanel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var started, failStats atomic.Bool
		run := func(_ context.Context, args ...string) ([]byte, error) {
			switch args[0] {
			case "ps":
				if started.Load() {
					return []byte(`{"ID":"a","Names":"proxy","State":"running"}`), nil
				}
				return []byte(`{"ID":"a","Names":"proxy","State":"exited"}`), nil
			case "stats":
				if failStats.Load() {
					return nil, errors.New("stats unavailable")
				}
				return []byte("{}"), nil
			case "start":
				started.Store(true)
			case "stop":
				started.Store(false)
			default:
				return nil, errors.New("write rejected")
			}
			return nil, nil
		}
		client := soroi.NewClient(soroi.Options{})
		defer client.Close()
		m := newManager(client, run, 0)
		defer m.close()
		m.Update(tea.WindowSizeMsg{Width: 96, Height: 34})
		synctest.Wait()
		m.selectContainer()
		synctest.Wait()
		execute := func(key string) {
			t.Helper()
			m.key(key)
			cmd := m.key("y")
			if cmd == nil {
				t.Fatal("missing operation", key)
			}
			m.Update(cmd())
			synctest.Wait()
		}
		execute("s")
		if !strings.Contains(ansi.Strip(m.View().Content), "AFTER START") ||
			strings.Count(m.View().Content, "Refreshed") != 2 {
			t.Fatal(m.View().Content)
		}
		execute("r")
		if strings.Contains(m.View().Content, "Refreshed") {
			t.Fatal("failed command retained a previous receipt")
		}
		failStats.Store(true)
		execute("x")
		failStats.Store(false)
		m.key("f")
		synctest.Wait()
		if !strings.Contains(queryLine(t, m, "containers"), "Refreshed") ||
			!strings.Contains(queryLine(t, m, "stats/proxy"), "Failed") {
			t.Fatal("manual read overwrote the write results")
		}
	})
}
