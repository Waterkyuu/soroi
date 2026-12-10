package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// settings bounds the dataset, caller concurrency, and duration of the local workload.
type settings struct {
	// records is the number of materialized backend identities.
	records int
	// payload is the number of immutable bytes per record.
	payload int
	// workers controls simultaneous caller loops, not backend concurrency.
	workers int
	// capacity limits entries in distinct-read and batch workloads.
	capacity int
	// duration controls each phase when requests is zero.
	duration time.Duration
	// delay models source latency in shared and batched loads.
	delay time.Duration
	// requests optionally fixes the number of operations in each phase.
	requests uint64
}

// defaultSettings prepares a substantial dataset while bounding retained cache state.
func defaultSettings() settings {
	return settings{records: 1_000_000, payload: 256, workers: 64, capacity: 16_384,
		duration: 6 * time.Second, delay: 2 * time.Millisecond}
}

// validate rejects invalid dimensions and source allocations above one GiB, including record headers.
func (s settings) validate() error {
	badDimensions := s.records <= 0 || s.payload <= 0 || s.workers <= 0 || s.capacity <= 0
	badTiming := s.duration <= 0 || s.delay < 0 || s.delay > time.Second
	if badDimensions || badTiming || s.workers > 4096 {
		return errors.New(
			"records, payload, workers, capacity and duration must be positive; delay must be 0..1s; workers <=4096",
		)
	}
	if s.payload > 1<<20 || s.records > (1<<30)/(s.payload+64) {
		return errors.New("dataset including record headers must fit within 1 GiB")
	}
	return nil
}

const (
	// phaseWarm measures repeated reads of a preloaded working set.
	phaseWarm = iota
	// phaseChurn measures distinct reads through a bounded cache.
	phaseChurn
	// phaseSharing measures concurrent readers joining loads of one key.
	phaseSharing
	// phaseBatch measures distinct records loaded through bulk callbacks.
	phaseBatch
	// phaseMixed measures reads interleaved with local writes and invalidation.
	phaseMixed
)

// phase identifies one measured workload independently of its translated display label.
type phase struct {
	// name preserves the English workload identifier in JSON reports.
	name string
	// id selects the workload's presentation messages.
	id string
}

// phases runs distinct performance workloads without fault injection or duplicate cold scans.
var phases = [...]phase{
	{name: "Warm cache", id: "warm"},
	{name: "LRU churn", id: "lru"},
	{name: "Load sharing", id: "sharing"},
	{name: "Batch loading", id: "batch"},
	{name: "Mixed writes", id: "mixed"},
}

// workingSet reports the number of source identities a workload may address, rather than operation count.
func (s settings) workingSet(index int) int {
	switch index {
	case phaseWarm, phaseMixed:
		return min(s.records, 4096)
	case phaseSharing:
		return 1
	default:
		return s.records
	}
}

// engine owns the source dataset and publishes only snapshots to the terminal.
type engine struct {
	// config is immutable after construction.
	config settings
	// mu protects the current phase pointer and completed results.
	mu sync.Mutex
	// data is generated once and reused by later interactive runs.
	data []record
	// current owns the active phase; snapshots never mutate it.
	current *phaseRun
	// finished records drained phases in order.
	finished []phaseResult
	// index identifies the current or most recently completed scenario.
	index int
	// preparing distinguishes dataset allocation from measured traffic.
	preparing bool
	// running prevents overlapping runs through the public runner boundary.
	running bool
}

// newEngine constructs a runner without allocating the dataset or starting background work.
func newEngine(config settings) *engine {
	return &engine{config: config, index: -1, finished: make([]phaseResult, 0, len(phases))}
}

// run executes either the entire suite (-1) or one selected scenario and drains admitted work.
func (e *engine) run(ctx context.Context, selected int) (runReport, error) {
	config := e.config
	report := runReport{
		StartedAt:        time.Now(),
		GoVersion:        runtime.Version(),
		Procs:            runtime.GOMAXPROCS(0),
		Records:          config.records,
		PayloadBytes:     config.payload,
		Workers:          config.workers,
		Capacity:         config.capacity,
		PhaseSeconds:     config.duration.Seconds(),
		RequestsPerPhase: config.requests,
		BackendDelayMillis: float64(
			config.delay,
		) / float64(
			time.Millisecond,
		),
		Phases: make([]phaseResult, 0, len(phases)),
	}
	if err := config.validate(); err != nil {
		return report, err
	}
	if selected < -1 || selected >= len(phases) {
		return report, errors.New("scenario index is out of range")
	}
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return report, errors.New("a workload is already running")
	}
	e.running, e.preparing, e.current = true, true, nil
	e.finished = make([]phaseResult, 0, len(phases))
	e.mu.Unlock()
	defer e.finishRun()
	if e.data == nil {
		data, err := generateDataset(ctx, config.records, config.payload)
		if err != nil {
			return report, err
		}
		e.data = data
	}
	first, last := 0, len(phases)
	if selected >= 0 {
		first, last = selected, selected+1
	}
	for index := first; index < last; index++ {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		active, err := newPhase(ctx, config, e.data, index)
		if err != nil {
			return report, err
		}
		e.mu.Lock()
		e.current, e.index, e.preparing = active, index, false
		e.mu.Unlock()
		active.run(ctx)
		result := active.snapshot()
		e.mu.Lock()
		e.finished = append(e.finished, result)
		e.current = nil
		e.mu.Unlock()
		report.Phases = append(report.Phases, result)
		if result.Corrupt > 0 {
			return report, fmt.Errorf("%s returned %d invalid records", result.Name, result.Corrupt)
		}
	}
	report.Complete = ctx.Err() == nil
	return report, ctx.Err()
}

// finishRun releases admission after preparation failure, cancellation, or normal completion.
func (e *engine) finishRun() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.running, e.preparing = false, false
}

// snapshot copies measured progress without exposing the engine's result slice to the UI.
func (e *engine) snapshot() (int, bool, phaseResult, []phaseResult) {
	e.mu.Lock()
	index, preparing, active := e.index, e.preparing, e.current
	results := append([]phaseResult{}, e.finished...)
	e.mu.Unlock()
	var current phaseResult
	if active != nil {
		current = active.snapshot()
	}
	return index, preparing, current, results
}

// phaseRun owns one Client, backend, and bounded counters until every worker has drained.
type phaseRun struct {
	// config supplies immutable workload bounds.
	config settings
	// index selects this phase's key distribution and operation mix.
	index int
	// client is the sole owner of this scenario's query state.
	client *soroi.Client
	// source tracks physical source work independently of Client.Loads.
	source *backend
	// budget owns optional execution limits and their occupancy statistics.
	budget *soroi.Executor
	// batcher coalesces distinct keys only in the batching scenario.
	batcher *soroi.Batcher[int, record]
	// started anchors monotonic phase and key-window measurements.
	started time.Time
	// allocationBytesStart excludes dataset generation and cache preloading from allocation deltas.
	allocationBytesStart uint64
	// allocationCountStart anchors the process allocation count for this workload alone.
	allocationCountStart uint64
	// elapsed freezes the final duration before an inactive phase is sampled.
	elapsed atomic.Int64
	// final freezes completed cache statistics before Close releases retained entries.
	final atomic.Pointer[phaseResult]
	// next assigns deterministic key positions and finite request tickets.
	next atomic.Uint64
	// completed counts all completed operations.
	completed atomic.Uint64
	// success counts validated operations without errors.
	success atomic.Uint64
	// failures counts non-overload failures.
	failures atomic.Uint64
	// rejected counts overload outcomes.
	rejected atomic.Uint64
	// corrupt counts mismatched row identities or payload boundaries.
	corrupt atomic.Uint64
	// writes counts explicit local write operations.
	writes atomic.Uint64
	// invalidations counts explicit stale transitions.
	invalidations atomic.Uint64
	// latency stores bounded request-latency buckets.
	latency latencyHistogram
	// successLatency separates successful caller latency from fast overload rejection.
	successLatency latencyHistogram
}

// newPhase configures actual soroi policies and performs clearly identified preloading before timing.
func newPhase(ctx context.Context, config settings, data []record, index int) (*phaseRun, error) {
	p := &phaseRun{config: config, index: index, source: &backend{data: data}}
	options := soroi.Options{StaleTime: time.Hour}
	switch index {
	case phaseChurn, phaseBatch:
		options.MaxEntries = config.capacity
	}
	if index == phaseSharing {
		options.StaleTime = 0
		p.source.delay = config.delay
	}
	if index == phaseBatch {
		p.source.delay = config.delay
		limit := max(1, config.workers/8)
		var err error
		p.budget, err = soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: limit, MaxQueued: limit})
		if err != nil {
			return nil, err
		}
		p.batcher, err = soroi.NewBatcher(ctx, p.source.bulk, soroi.BatchOptions{
			Wait: time.Millisecond, MaxBatchSize: 128, Executor: p.budget,
		})
		if err != nil {
			return nil, err
		}
	}
	p.client = soroi.NewClient(options)
	if index == phaseWarm || index == phaseMixed {
		for id := range config.workingSet(index) {
			if err := soroi.Set(p.client, id, data[id]); err != nil {
				p.client.Close()
				return nil, err
			}
		}
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	p.allocationBytesStart, p.allocationCountStart = memory.TotalAlloc, memory.Mallocs
	p.started = time.Now()
	return p, nil
}

// run stops admissions at the duration boundary, then waits for in-flight calls before closing resources.
func (p *phaseRun) run(ctx context.Context) {
	var workers sync.WaitGroup
	for range p.config.workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ctx.Err() == nil {
				ticket := p.next.Add(1) - 1
				if p.config.requests > 0 {
					if ticket >= p.config.requests {
						return
					}
				} else if time.Since(p.started) >= p.config.duration {
					return
				}
				p.perform(ctx, ticket)
			}
		}()
	}
	workers.Wait()
	if p.batcher != nil {
		p.batcher.Close()
	}
	// Normal workers wait for their flight to publish before returning. Canceled runs
	// are reported as incomplete and do not claim a fully settled load-count invariant.
	p.elapsed.Store(int64(time.Since(p.started)))
	result := p.snapshot()
	p.final.Store(&result)
	p.client.Close()
}

// key distributes traffic deterministically while keeping cache-friendly scenarios within a working set.
func (p *phaseRun) key(ticket uint64) int {
	count := p.config.workingSet(p.index)
	if count <= 0 {
		return 0
	}
	return int(ticket % uint64(count)) //nolint:gosec // Modulo is below the positive, validated int record count.
}

// perform counts one observable caller operation and checks every successful returned record.
func (p *phaseRun) perform(ctx context.Context, ticket uint64) {
	started := time.Now()
	id := p.key(ticket)
	var value record
	var err error
	returnsValue := true
	switch {
	case p.index == phaseMixed && ticket%20 == 0:
		value = p.source.data[id]
		value.Revision = ticket + 1
		err = soroi.Set(p.client, id, value)
		p.writes.Add(1)
	case p.index == phaseMixed && ticket%20 == 1:
		returnsValue = false
		err = p.client.Invalidate(id, soroi.InvalidateOptions{Refetch: soroi.RefetchNone})
		p.invalidations.Add(1)
	case p.index == phaseMixed && ticket%20 == 2:
		returnsValue = false
		err = soroi.Update(p.client, id, func(previous record) (record, error) {
			previous.Revision++
			return previous, nil
		})
		p.writes.Add(1)
	default:
		value, err = soroi.Fetch(ctx, p.client, id, func(ctx context.Context) (record, error) {
			if p.batcher != nil {
				return p.batcher.Load(ctx, id)
			}
			return p.source.load(ctx, id)
		})
	}
	duration := time.Since(started)
	p.latency.record(duration)
	switch {
	case err != nil:
		if errors.Is(err, soroi.ErrQueueFull) {
			p.rejected.Add(1)
		} else {
			p.failures.Add(1)
		}
	case returnsValue && !value.valid(id, p.config.payload):
		p.corrupt.Add(1)
	default:
		p.success.Add(1)
		p.successLatency.record(duration)
	}
	p.completed.Add(1)
}

// snapshot combines public cache statistics with independent workload counters.
func (p *phaseRun) snapshot() phaseResult {
	if result := p.final.Load(); result != nil {
		return *result
	}
	elapsed := time.Duration(p.elapsed.Load())
	if elapsed == 0 {
		elapsed = time.Since(p.started)
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	result := phaseResult{
		Name:             phases[p.index].name,
		Seconds:          elapsed.Seconds(),
		Completed:        p.completed.Load(),
		AllocatedBytes:   memory.TotalAlloc - p.allocationBytesStart,
		Allocations:      memory.Mallocs - p.allocationCountStart,
		Success:          p.success.Load(),
		Errors:           p.failures.Load(),
		Rejected:         p.rejected.Load(),
		Corrupt:          p.corrupt.Load(),
		Writes:           p.writes.Load(),
		Invalidations:    p.invalidations.Load(),
		SourceCalls:      p.source.calls.Load(),
		SourceRecords:    p.source.records.Load(),
		PeakSource:       p.source.peak.Load(),
		P50Micros:        float64(p.latency.percentile(50)) / float64(time.Microsecond),
		P95Micros:        float64(p.latency.percentile(95)) / float64(time.Microsecond),
		P99Micros:        float64(p.latency.percentile(99)) / float64(time.Microsecond),
		Stats:            p.client.Stats(),
		SuccessP99Micros: float64(p.successLatency.percentile(99)) / float64(time.Microsecond),
	}
	if p.budget != nil {
		stats := p.budget.Stats()
		result.Active, result.Queued = stats.Active, stats.Queued
	}
	// A phase can finish during sampling; its frozen result excludes later steps' allocations.
	if final := p.final.Load(); final != nil {
		return *final
	}
	return result
}
