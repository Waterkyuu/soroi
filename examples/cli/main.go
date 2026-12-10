package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"

	"github.com/Waterkyuu/soroi"
)

// main runs one batch of project lookups and stops outstanding work on interrupt.
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run connects the CLI to a local fixture and prints one outcome per input ID.
func run(ctx context.Context, args []string, out io.Writer) error {
	ids, err := parseIDs(args)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	output := log.New(out, "", 0)
	var requests atomic.Int32
	source := httptest.NewServer(newBatchEndpoint(output, &requests))
	defer source.Close()
	batcher, err := soroi.NewBatcher(ctx, projectLoader(source.Client(), source.URL+batchPath), soroi.BatchOptions{
		MaxBatchSize: len(ids),
	})
	if err != nil {
		return fmt.Errorf("create project batcher: %w", err)
	}
	defer batcher.Close()

	results := batcher.LoadMany(ctx, ids)
	output.Print("")
	uniqueIDs := make(map[int]struct{}, len(ids))
	var failures int
	for index, result := range results {
		id := ids[index]
		uniqueIDs[id] = struct{}{}
		if result.Err != nil {
			failures++
			output.Printf("%d %v", id, result.Err)
			continue
		}
		output.Printf("%d %-8s %s", id, result.Data.Name, result.Data.Status)
	}
	output.Printf("\n%s · %s · %s",
		formatCount(len(results), "result"),
		formatCount(len(uniqueIDs), "unique ID"),
		formatCount(int(requests.Load()), "backend request"),
	)
	if failures > 0 {
		return fmt.Errorf("%s failed", formatCount(failures, "project lookup"))
	}
	return nil
}

// parseIDs validates positive project IDs while preserving their order and duplicates.
func parseIDs(args []string) ([]int, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("usage: project-check ID [ID ...]")
	}
	ids := make([]int, 0, len(args))
	for _, arg := range args {
		id, err := strconv.Atoi(arg)
		if err != nil || id < 1 {
			return nil, fmt.Errorf("invalid project ID %q: expected a positive integer", arg)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// formatCount labels a CLI counter with the singular or plural English noun.
func formatCount(count int, noun string) string {
	if count != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", count, noun)
}
