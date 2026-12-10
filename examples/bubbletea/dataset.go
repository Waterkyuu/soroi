package main

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// record is immutable source data; cache entries share its payload without copying it per read.
type record struct {
	// ID identifies the dataset row and is checked after every successful read.
	ID int
	// Revision changes during local writes without mutating shared payloads.
	Revision uint64
	// Data references this row's exclusive range of the generated payload allocation.
	Data []byte
}

// valid checks row identity and payload boundaries without hashing an entire large result per hit.
func (r record) valid(id, size int) bool {
	if id < 0 || size <= 0 {
		return false
	}
	return r.ID == id && len(r.Data) == size &&
		r.Data[0] == byte(id%251) && r.Data[size-1] == byte((id+size-1)%251)
}

// generateDataset materializes every row and payload before admitting measured traffic.
func generateDataset(ctx context.Context, count, size int) ([]record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data := make([]record, count)
	payload := make([]byte, count*size)
	for id := range data {
		if id%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		row := payload[id*size : (id+1)*size : (id+1)*size]
		for i := range row {
			row[i] = byte((id + i) % 251)
		}
		data[id] = record{ID: id, Data: row}
	}
	return data, nil
}

// backend owns physical source accounting independently of cache decisions and retries.
type backend struct {
	// data owns the immutable dataset shared across isolated scenarios.
	data []record
	// delay models cancellable backend service time.
	delay time.Duration
	// fail enables a repeatable failure for one in eleven record identities.
	fail bool
	// recoverAt ends duration-based fault injection; zero keeps finite tests deterministic.
	recoverAt time.Time
	// calls counts individual or bulk source callback entries.
	calls atomic.Uint64
	// records counts source records requested, even when their callback fails.
	records atomic.Uint64
	// active counts callbacks that have entered but not returned.
	active atomic.Int64
	// peak records maximum callback occupancy.
	peak atomic.Int64
}

// enter accounts for actual backend occupancy and waits without holding a cache lock.
func (b *backend) enter(ctx context.Context, count uint64) error {
	b.calls.Add(1)
	b.records.Add(count)
	active := b.active.Add(1)
	for previous := b.peak.Load(); active > previous; previous = b.peak.Load() {
		if b.peak.CompareAndSwap(previous, active) {
			break
		}
	}
	if b.delay == 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(b.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// load fetches one generated row and deliberately fails selected identities during recovery tests.
func (b *backend) load(ctx context.Context, id int) (record, error) {
	err := b.enter(ctx, 1)
	defer b.active.Add(-1)
	if err != nil {
		return record{}, err
	}
	failureWindow := b.recoverAt.IsZero() || time.Now().Before(b.recoverAt)
	if b.fail && failureWindow && id%11 == 0 {
		return record{}, errors.New("injected backend failure")
	}
	return b.data[id], nil
}

// bulk uses one physical callback for all keys collected by soroi.Batcher.
func (b *backend) bulk(ctx context.Context, keys []int) (map[int]soroi.BatchResult[record], error) {
	err := b.enter(ctx, uint64(len(keys)))
	defer b.active.Add(-1)
	if err != nil {
		return nil, err
	}
	results := make(map[int]soroi.BatchResult[record], len(keys))
	for _, key := range keys {
		results[key] = soroi.BatchResult[record]{Data: b.data[key]}
	}
	return results, nil
}
