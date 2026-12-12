package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/Waterkyuu/soroi"
)

const (
	// matches is also the capacity of one bulk request to the score feed.
	matches = 100
	// viewers counts independent subscriptions, evenly split across the matches.
	viewers = 10_000
	// featured is the match that receives a goal from the push feed.
	featured = 42
)

// main stops the active demonstration on interrupt.
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run defaults to matchday and keeps the project lookup command for explicit IDs.
func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) > 0 {
		return runProjects(ctx, args, out)
	}

	feed := &scoreFeed{ready: make(chan struct{}), outage: errors.New("score feed offline")}
	batch, err := soroi.NewBatcher(ctx, feed.load, soroi.BatchOptions{
		// Every round requests all matches, so the size limit dispatches the batch.
		Wait:         time.Minute,
		MaxBatchSize: matches,
	})
	if err != nil {
		return fmt.Errorf("create score batcher: %w", err)
	}
	defer batch.Close()
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close() // All subscriptions share the lifetime of this replay.

	audience := make(subscribers, viewers)
	for i := range audience {
		id := i%matches + 1
		audience[i] = soroi.Query(client, id, batch.Fetcher(id))
	}
	// Hold the first response until every viewer has joined the cold start.
	close(feed.ready)
	if err := audience.receive(ctx, nil); err != nil {
		return err
	}
	board := newScoreboard(out, audience[featured-1])
	board.open(client.Stats(), feed.calls.Load())

	// Each viewer reloads once while the scores are fresh.
	for i := range audience {
		id := i%matches + 1
		if _, err := soroi.Fetch(ctx, client, id, batch.Fetcher(id)); err != nil {
			return fmt.Errorf("reload match %d: %w", id, err)
		}
	}
	board.reload(client.Stats(), feed.calls.Load())

	// The refresh fails, but each subscription still has its last successful score.
	feed.offline.Store(true)
	_, err = client.InvalidateAndWait(ctx, soroi.QueryFilter{})
	if err == nil {
		return errors.New("unexpected success while the score feed was offline")
	}
	if !errors.Is(err, feed.outage) {
		return fmt.Errorf("refresh during outage: %w", err)
	}
	if err := audience.receive(ctx, feed.outage); err != nil {
		return err
	}
	board.offline(len(audience), feed.calls.Load())

	feed.offline.Store(false)
	if _, err := client.InvalidateAndWait(ctx, soroi.QueryFilter{}); err != nil {
		return fmt.Errorf("restore live scores: %w", err)
	}
	if err := audience.receive(ctx, nil); err != nil {
		return err
	}
	board.live(len(audience), feed.calls.Load())

	// An authoritative push carries the new score, so no read is necessary.
	before := audience[featured-1].Snapshot().Data
	goal := score{Match: featured, Result: "2-1"}
	if err := soroi.Set(client, featured, goal); err != nil {
		return fmt.Errorf("publish goal: %w", err)
	}
	updated, err := audience.countGoal(goal)
	if err != nil {
		return err
	}
	board.goal(before, updated, feed.calls.Load())
	return ctx.Err()
}
