package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestMatchday follows the default command through a feed outage and a single-match push.
func TestMatchday(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), nil, &out); err != nil {
		t.Fatal(err)
	}
	transcript := out.String()
	for _, want := range []string{
		"10,000 viewers",
		"9,900 merged",
		"100 match keys",
		"1 bulk call",
		"10,000 cache hits",
		"10,000 still show the last score",
		"10,000 live again",
		"1-1 -> 2-1",
		"100 updated",
		"9,900 untouched",
		"3 feed calls",
	} {
		if !strings.Contains(transcript, want) {
			t.Errorf("missing %q in output:\n%s", want, transcript)
		}
	}
	deltas := []string{}
	for _, line := range strings.Split(transcript, "\n") {
		if _, delta, ok := strings.Cut(line, "  +"); ok {
			deltas = append(deltas, delta)
		}
	}
	if !slices.Equal(deltas, []string{"0", "1", "1", "0"}) {
		t.Errorf("feed calls for reload, outage, recovery and goal = %v", deltas)
	}
	if strings.Contains(transcript, "\x1b") {
		t.Error("redirected output contains terminal escape codes")
	}
}

// TestMatchdayCanceled ensures an interrupted command cannot print a successful replay.
func TestMatchdayCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := run(ctx, nil, &out); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("canceled replay returned %v and printed %q", err, out.String())
	}
}

// TestScoreFeed verifies that a failed batch cannot supply replacement scores.
func TestScoreFeed(t *testing.T) {
	feed := &scoreFeed{ready: make(chan struct{}), outage: errors.New("offline")}
	close(feed.ready)
	ids := []int{featured, 1}
	feed.offline.Store(true)
	if scores, err := feed.load(context.Background(), ids); !errors.Is(err, feed.outage) || len(scores) != 0 {
		t.Fatalf("offline feed returned %v, %v", scores, err)
	}

	feed.offline.Store(false)
	scores, err := feed.load(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if got := scores[id].Data; got.Match != id || got.Result == "" {
			t.Errorf("match %d returned %+v", id, got)
		}
	}
	if calls := feed.calls.Load(); calls != 2 {
		t.Errorf("feed calls = %d, want 2", calls)
	}
}
