package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/Waterkyuu/soroi"
)

// inspector owns one shared cache for the application lifetime.
type inspector struct {
	// client coalesces scans across views of the same folder.
	client *soroi.Client
	// load performs an actual traversal.
	load func(context.Context, string) (report, error)
	// scans excludes failed attempts that never reached the filesystem.
	scans atomic.Uint64
	// fail injects a transient error before a walk.
	fail atomic.Bool
	// generate serializes writes to the private Studio workspace.
	generate *soroi.MutationHandle[string, string]
}

// newInspector limits retries to injected failures and owns the only write target.
func newInspector(studio string, load func(context.Context, string) (report, error), delay time.Duration) *inspector {
	client := soroi.NewClient(soroi.Options{
		StaleTime: 5 * time.Minute, MaxEntries: 12, Retry: 3,
		RetryIf:    func(err error) bool { return errors.Is(err, errSimulated) },
		RetryDelay: func(int) time.Duration { return delay },
	})
	b := &inspector{client: client, load: load}
	b.generate = soroi.Mutation(client, func(ctx context.Context, folder string) (string, error) {
		if folder != studio {
			return "", errors.New("only Studio accepts demo files")
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		file, err := os.CreateTemp(studio, "Render-*.bin")
		if err != nil {
			return "", err
		}
		sizeErr := file.Truncate(100_000_000)
		if err := errors.Join(sizeErr, file.Close()); err != nil {
			return "", errors.Join(err, os.Remove(file.Name()))
		}
		return file.Name(), nil
	}, func(ctx context.Context, _ string, folder string) error {
		_, err := client.InvalidateAndWait(ctx, folder)
		return err
	})
	return b
}

// errSimulated distinguishes the demonstration from actual filesystem errors.
var errSimulated = errors.New("simulated scan failure")

// close releases subscriptions and cancels pending work before removing the samples.
func (b *inspector) close() {
	b.generate.Close()
	b.client.Close()
}

// view carries a consistent set of panel values through one Wails event.
type view struct {
	// Report retains the previous values during refresh and on ordinary errors.
	Report report
	// HasData distinguishes an empty directory from the initial load.
	HasData bool
	// Fetching indicates that a shared scan is pending.
	Fetching bool
	// Stale warns that the current report may be out of date.
	Stale bool
	// Error is the latest unsuccessful scan, if any.
	Error string
}

// watch subscribes the three totals, category map and file browser to the same key.
func (b *inspector) watch(folder string) *soroi.QueriesHandle[view] {
	query := soroi.Definition[report]{Key: folder, Fetcher: func(ctx context.Context) (report, error) {
		if b.fail.Load() {
			return report{}, errSimulated
		}
		b.scans.Add(1)
		return b.load(ctx, folder)
	}}
	return soroi.QueriesWithCombine(
		b.client,
		combine,
		query, query, query, query, query,
	)
}

// combine projects the five independent subscriptions into one render per window.
func combine(states []soroi.Snapshot[any]) view {
	state := states[0]
	v := view{HasData: state.HasData, Fetching: state.Fetching, Stale: state.Stale}
	if state.Err != nil {
		v.Error = fmt.Sprint(state.Err)
	}
	if v.HasData {
		files := states[4].Data.(report)
		v.Report = report{
			Bytes:      state.Data.(report).Bytes,
			Files:      states[1].Data.(report).Files,
			Folders:    states[2].Data.(report).Folders,
			Categories: states[3].Data.(report).Categories,
			Largest:    files.Largest, Candidates: files.Candidates,
		}
	}
	return v
}
