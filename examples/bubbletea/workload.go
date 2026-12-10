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
	// capacity limits entries in cold, eviction, overload, and batch scenarios.
	capacity int
	// duration controls each phase when requests is zero.
	duration time.Duration
	// delay models source latency in sharing, failure, overload, and batching.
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

// phase describes the fixed workload and the soroi behavior it demonstrates.
type phase struct {
	// name is the stable scenario label in the terminal and report.
	name string
	// detail explains the workload and avoids attributing simulated behavior to a real service.
	detail string
	// watch identifies the outcome a reader should look for in this scenario.
	watch string
}

// phases keeps the same scenario order in interactive, automated, and headless runs.
var phases = [...]phase{
	{name: "Cold scan", detail: "从空缓存开始，依次读取大量不同的记录。",
		watch: "首次读取需要回源，命中率低是正常现象。"},
	{name: "Warm cache", detail: "数据已提前放入缓存，反复读取相同记录。",
		watch: "看命中率升高，回源次数接近零。"},
	{name: "Load sharing", detail: "多个调用者同时请求同一条数据。",
		watch: "看许多请求合并成少量回源。"},
	{name: "LRU churn", detail: "读取的数据量超过缓存容量。",
		watch: "看旧数据被淘汰，条目数保持在容量内。"},
	{name: "Age + idle GC", detail: "切换到新记录，让旧数据过期或闲置。",
		watch: "看过期数据和闲置数据被自动移除。"},
	{name: "Failure recovery", detail: "让部分回源暂时失败，再恢复后端。",
		watch: "看请求失败时，旧数据仍然可以使用。"},
	{name: "Overload guard", detail: "发送超出后端并发预算的请求。",
		watch: "看过量请求被拒绝，避免队列无限增长。"},
	{name: "Batch loading", detail: "把不同记录的请求收集成批，一起读取。",
		watch: "看多条记录只需少量后端调用。"},
	{name: "Mixed writes", detail: "同时进行缓存读取、本地写入和失效操作。",
		watch: "看写入持续发生时，读取仍能命中缓存。"},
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
	// observers own three subscriptions to key zero.
	observers [3]*soroi.QueryHandle[record]
	// notifications drains subscriptions before cleanup finishes.
	notifications sync.WaitGroup
	// started anchors monotonic phase and key-window measurements.
	started time.Time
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
	// retained counts failed reads with usable previous data.
	retained atomic.Uint64
	// corrupt counts mismatched row identities or payload boundaries.
	corrupt atomic.Uint64
	// writes counts explicit local write operations.
	writes atomic.Uint64
	// invalidations counts explicit stale transitions.
	invalidations atomic.Uint64
	// updates counts notifications actually consumed by subscribers.
	updates atomic.Uint64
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
	case 0, 3, 6, 7:
		options.MaxEntries = config.capacity
	}
	switch index {
	case 2, 5:
		options.StaleTime = 0
		p.source.delay = config.delay
	case 4:
		options.MaxAge, options.GCTime = 100*time.Millisecond, 150*time.Millisecond
	case 6, 7:
		p.source.delay = config.delay
	}
	if index == 5 {
		p.source.fail = true
		if config.requests == 0 {
			p.source.recoverAt = time.Now().Add(config.duration * 2 / 3)
		}
		options.Retry = 1
		options.RetryDelay = func(int) time.Duration { return time.Millisecond }
	}
	if index == 6 || index == 7 {
		limit := max(1, config.workers/8)
		var err error
		p.budget, err = soroi.NewExecutor(soroi.ExecutionOptions{MaxConcurrent: limit, MaxQueued: limit})
		if err != nil {
			return nil, err
		}
		if index == 6 {
			options.Executor = p.budget
		} else {
			p.batcher, err = soroi.NewBatcher(ctx, p.source.bulk, soroi.BatchOptions{
				Wait: time.Millisecond, MaxBatchSize: 128, Executor: p.budget,
			})
			if err != nil {
				return nil, err
			}
		}
	}
	p.client = soroi.NewClient(options)
	if index == 1 || index == 5 || index == 8 {
		count := min(len(data), 4096)
		if index == 5 {
			count = min(len(data), 64)
		}
		for id := range count {
			if err := soroi.Set(p.client, id, data[id]); err != nil {
				p.client.Close()
				return nil, err
			}
		}
	}
	for i := range p.observers {
		observer := soroi.Query(p.client, 0, func(ctx context.Context) (record, error) {
			return p.source.load(ctx, 0)
		}, soroi.QueryOptions{Disable: true})
		p.observers[i] = observer
		p.notifications.Add(1)
		go func() {
			defer p.notifications.Done()
			for range observer.Updates() {
				p.updates.Add(1)
			}
		}()
	}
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
	for _, observer := range p.observers {
		observer.Close()
	}
	p.notifications.Wait()
	// Normal workers wait for their flight to publish before returning. Canceled runs
	// are reported as incomplete and do not claim a fully settled load-count invariant.
	p.elapsed.Store(int64(time.Since(p.started)))
	result := p.snapshot()
	p.final.Store(&result)
	p.client.Close()
}

// key distributes traffic deterministically while keeping cache-friendly scenarios within a working set.
func (p *phaseRun) key(ticket uint64) int {
	count := p.config.records
	switch p.index {
	case 1, 8:
		count = min(count, 4096)
	case 2:
		return 0
	case 4:
		window := int(time.Since(p.started) / (200 * time.Millisecond))
		return (window*256 + int(ticket%256)) % count
	case 5:
		count = min(count, 64)
	}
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
	case p.index == 8 && ticket%20 == 0:
		value = p.source.data[id]
		value.Revision = ticket + 1
		err = soroi.Set(p.client, id, value)
		p.writes.Add(1)
	case p.index == 8 && ticket%20 == 1:
		returnsValue = false
		err = p.client.Invalidate(id, soroi.InvalidateOptions{Refetch: soroi.RefetchNone})
		p.invalidations.Add(1)
	case p.index == 8 && ticket%20 == 2:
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
			if p.index == 5 && soroi.GetState[record](p.client, id).HasData {
				p.retained.Add(1)
			}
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
	result := phaseResult{Name: phases[p.index].name, Seconds: elapsed.Seconds(), Completed: p.completed.Load(),
		Success: p.success.Load(), Errors: p.failures.Load(), Rejected: p.rejected.Load(), Retained: p.retained.Load(),
		Corrupt: p.corrupt.Load(), Writes: p.writes.Load(), Invalidations: p.invalidations.Load(),
		SourceCalls: p.source.calls.Load(), SourceRecords: p.source.records.Load(), PeakSource: p.source.peak.Load(),
		P50Micros: float64(p.latency.percentile(50)) / float64(time.Microsecond),
		P95Micros: float64(p.latency.percentile(95)) / float64(time.Microsecond),
		P99Micros: float64(p.latency.percentile(99)) / float64(time.Microsecond), Updates: p.updates.Load(),
		Stats: p.client.Stats(), SuccessP99Micros: float64(p.successLatency.percentile(99)) / float64(time.Microsecond)}
	if p.budget != nil {
		stats := p.budget.Stats()
		result.Active, result.Queued = stats.Active, stats.Queued
	}
	return result
}

// configurationLine formats the materialized dataset without claiming it is all resident in the cache.
func (s settings) configurationLine() string {
	return fmt.Sprintf("%s records x %d B | %d workers | LRU cap %s", compact(float64(s.records)),
		s.payload, s.workers, compact(float64(s.capacity)))
}
