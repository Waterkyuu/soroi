package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// TestSettingsRejectUnsafeLoads bounds allocation and worker admission before a run starts.
func TestSettingsRejectUnsafeLoads(t *testing.T) {
	for _, change := range []func(*settings){
		func(s *settings) { s.records = 0 },
		func(s *settings) { s.payload = -1 },
		func(s *settings) { s.workers = 0 },
		func(s *settings) { s.capacity = 0 },
		func(s *settings) { s.duration = 0 },
		func(s *settings) { s.records = 1 << 30 },
	} {
		config := defaultSettings()
		change(&config)
		if err := config.validate(); err == nil {
			t.Fatal("unsafe settings were accepted")
		}
	}
}

// TestDatasetAndLatency verifies detached immutable records and bounded latency accounting.
func TestDatasetAndLatency(t *testing.T) {
	data, err := generateDataset(context.Background(), 128, 64)
	if err != nil {
		t.Fatal(err)
	}
	for id, value := range data {
		if !value.valid(id, 64) {
			t.Fatalf("record %d failed validation", id)
		}
	}
	var histogram latencyHistogram
	for _, duration := range []time.Duration{time.Microsecond, 2 * time.Microsecond, time.Millisecond, time.Second} {
		histogram.record(duration)
	}
	if histogram.percentile(50) != 2*time.Microsecond || histogram.percentile(99) < time.Second {
		t.Fatalf("unexpected histogram: p50=%v p99=%v", histogram.percentile(50), histogram.percentile(99))
	}
	if new(latencyHistogram).percentile(99) != 0 {
		t.Fatal("empty histogram invented a latency")
	}
	var fractional latencyHistogram
	fractional.record(1001 * time.Nanosecond)
	if fractional.percentile(99) != 2*time.Microsecond {
		t.Fatal("latency bucket understated a fractional microsecond")
	}
}

// TestSuiteRunsRealSoroiQueries exercises every phase with a finite request budget.
func TestSuiteRunsRealSoroiQueries(t *testing.T) {
	config := defaultSettings()
	config.records, config.payload, config.workers, config.capacity = 128, 32, 4, 8
	config.duration, config.requests, config.delay = time.Hour, 128, 0
	engine := newEngine(config)
	result, err := engine.run(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Phases) != len(phases) || !result.Complete {
		t.Fatalf("incomplete suite: %+v", result)
	}
	for _, phase := range result.Phases {
		if phase.Completed != 128 || phase.AllocatedBytes == 0 || phase.Allocations == 0 || phase.Corrupt != 0 ||
			phase.Active != 0 ||
			phase.Queued != 0 {
			t.Fatalf("invalid final accounting: %+v", phase)
		}
		if phase.Stats.Loads != phase.Stats.LoadSuccesses+phase.Stats.LoadFailures+phase.Stats.LoadCancellations {
			t.Fatalf("unfinished shared work: %+v", phase)
		}
	}
	batch := result.Phases[phaseBatch]
	if batch.Stats.CacheHits != 0 || batch.Stats.CacheMisses != 0 || batch.SourceRecords == 0 ||
		result.Phases[phaseWarm].Stats.CacheHits != 128 {
		t.Fatal("direct batch reads and cached reads were not distinguished")
	}
	if len(phases) != 4 {
		t.Fatal("performance suite must have four distinct workloads")
	}
	for _, phase := range result.Phases {
		if phase.Errors != 0 || phase.Rejected != 0 {
			t.Fatalf("performance workload failed: %+v", phase)
		}
	}
}

// TestBatchReadsDoNotCacheCompletedLoads verifies repeated keys can reach the batcher on later calls.
func TestBatchReadsDoNotCacheCompletedLoads(t *testing.T) {
	ctx := context.Background()
	config := defaultSettings()
	config.records, config.workers, config.requests, config.delay = 3, 1, 6, 0
	data, err := generateDataset(ctx, config.records, config.payload)
	if err != nil {
		t.Fatal(err)
	}
	run, err := newPhase(ctx, config, data, phaseBatch)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.batcher.Close)
	for ticket, want := range []int{0, 0, 1, 1, 2, 2} {
		if key, write := run.operation(uint64(ticket)); key != want || write {
			t.Fatalf("operation %d selected key %d and write %t, want a read of %d", ticket, key, write, want)
		}
	}
	run.run(ctx)
	result := run.snapshot()
	// The single worker completes each call before submitting the next one.
	if result.Success != 6 || result.SourceCalls != 6 || result.SourceRecords != 6 ||
		result.Stats.CacheHits != 0 || result.Stats.CacheMisses != 0 {
		t.Fatalf("unexpected direct batch workload: %+v", result)
	}
}

// TestSharingUsesOneLoader controls fan-in without relying on scheduling sleeps.
func TestSharingUsesOneLoader(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	t.Cleanup(client.Close)
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	load := func(context.Context) (record, error) {
		once.Do(func() { close(started) })
		<-release
		return record{ID: 0}, nil
	}
	first := soroi.Query(client, 0, load)
	defer first.Close()
	<-started
	second := soroi.Query(client, 0, load)
	defer second.Close()
	if stats := client.Stats(); stats.Loads != 1 || stats.MergedRequests != 1 {
		t.Fatalf("fan-in did not join the same load: %+v", stats)
	}
	close(release)
}

// TestMixedReadsAndWritesShareKeys verifies that both paths cover even a working set
// whose size is a multiple of the write interval.
func TestMixedReadsAndWritesShareKeys(t *testing.T) {
	ctx := context.Background()
	config := defaultSettings()
	config.records = 10
	data, err := generateDataset(ctx, config.records, config.payload)
	if err != nil {
		t.Fatal(err)
	}
	run, err := newPhase(ctx, config, data, phaseMixed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.client.Close)

	readsByKey := make([]int, config.records)
	for ticket := range uint64(100) {
		id, write := run.operation(ticket)
		if !write {
			readsByKey[id]++
		}
		run.perform(ctx, ticket)
	}
	result := run.snapshot()
	if result.Completed != 100 || result.Writes != 10 || result.Stats.CacheHits != 90 ||
		result.Errors != 0 || result.Corrupt != 0 || result.SourceCalls != 0 || result.Invalidations != 0 {
		t.Fatalf("unexpected mixed workload: %+v", result)
	}
	for id := range config.records {
		if readsByKey[id] != 9 {
			t.Fatalf("key %d received %d reads, want 9", id, readsByKey[id])
		}
		if state := soroi.GetState[record](run.client, id); !state.HasData || state.Data.Revision != uint64(id*10+1) {
			t.Fatalf("key %d did not receive its own Set: %+v", id, state.Data)
		}
	}
}

// TestCancellationStopsPreparationAndWorkers checks both lifetime boundaries without a large allocation.
func TestCancellationStopsPreparationAndWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := generateDataset(ctx, 128, 32); !errors.Is(err, context.Canceled) {
		t.Fatalf("preparation ignored cancellation: %v", err)
	}
	config := defaultSettings()
	config.records, config.payload, config.workers, config.capacity = 128, 32, 4, 8
	engine := newEngine(config)
	if result, err := engine.run(ctx, -1); !errors.Is(err, context.Canceled) || result.Complete {
		t.Fatalf("canceled suite succeeded: %+v %v", result, err)
	}
}

// TestAllocationRatesUseTheCurrentWorkload divides measured deltas by this workload's completed operations.
func TestAllocationRatesUseTheCurrentWorkload(t *testing.T) {
	for _, count := range []uint64{0, 4, 8} {
		r := phaseResult{Completed: count, AllocatedBytes: 400, Allocations: 6}
		wantBytes, wantObjects := 0.0, 0.0
		if count != 0 {
			wantBytes, wantObjects = 400/float64(count), 6/float64(count)
		}
		if r.bytesPerOp() != wantBytes || r.allocationsPerOp() != wantObjects {
			t.Fatalf("allocation rates did not use %d completed operations", count)
		}
	}
}
