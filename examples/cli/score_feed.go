package main

import (
	"context"
	"sync/atomic"

	"github.com/Waterkyuu/soroi"
)

// score identifies the match even when two games have the same result.
type score struct {
	// Match is the feed's public match ID.
	Match int
	// Result is the home and away goal tally.
	Result string
}

// scoreFeed simulates a bulk API and counts every invocation, including failures.
type scoreFeed struct {
	// ready opens once all viewers have subscribed.
	ready chan struct{}
	// calls measures actual bulk callbacks independently of client statistics.
	calls atomic.Int32
	// offline controls whether the next refresh can reach the feed.
	offline atomic.Bool
	// outage identifies the deliberate failure separately from cancellation.
	outage error
}

// load returns a keyed result for each match in a single feed request.
func (f *scoreFeed) load(ctx context.Context, ids []int) (map[int]soroi.BatchResult[score], error) {
	f.calls.Add(1)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-f.ready:
	}
	if f.offline.Load() {
		return nil, f.outage
	}
	scores := [...]string{"1-1", "2-0", "0-0", "0-1", "3-2", "1-0"}
	results := make(map[int]soroi.BatchResult[score], len(ids))
	for _, id := range ids {
		results[id] = soroi.BatchResult[score]{Data: score{Match: id, Result: scores[id%len(scores)]}}
	}
	return results, nil
}
