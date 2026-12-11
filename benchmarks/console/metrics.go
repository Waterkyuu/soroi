package main

import (
	"fmt"
	"math/bits"
	"sync/atomic"
	"time"

	soroi "github.com/Waterkyuu/soroi"
)

// compact formats counters and rates with decimal units for a bounded-width terminal column.
func compact(value float64) string {
	for _, unit := range []struct {
		// threshold is the decimal scale represented by suffix.
		threshold float64
		// suffix labels the rounded counter without implying binary byte units.
		suffix string
	}{{threshold: 1e9, suffix: "G"}, {threshold: 1e6, suffix: "M"}, {threshold: 1e3, suffix: "k"}} {
		if value >= unit.threshold {
			return fmt.Sprintf("%.1f%s", value/unit.threshold, unit.suffix)
		}
	}
	return fmt.Sprintf("%.0f", value)
}

// latencyHistogram bounds memory independently of the number of completed requests.
// Quantiles are upper bounds of power-of-two microsecond buckets, not exact samples.
type latencyHistogram struct {
	// buckets count requests by their rounded-up latency range.
	buckets [32]atomic.Uint64
}

// record adds one end-to-end operation latency without retaining individual samples.
func (h *latencyHistogram) record(duration time.Duration) {
	micros := int64(1)
	if duration > 0 {
		// Round nanoseconds upward before choosing a bucket so its ceiling never
		// understates a measured latency between two whole microseconds.
		micros = int64((duration-1)/time.Microsecond) + 1
	}
	index := min(bits.Len64(uint64(micros-1)), len(h.buckets)-1)
	h.buckets[index].Add(1)
}

// percentile returns an approximate bucket ceiling, or zero when no request completed.
func (h *latencyHistogram) percentile(percent uint64) time.Duration {
	var counts [32]uint64
	var total uint64
	for i := range counts {
		counts[i] = h.buckets[i].Load()
		total += counts[i]
	}
	if total == 0 {
		return 0
	}
	target := (total*percent + 99) / 100
	var accumulated uint64
	for i, count := range counts {
		accumulated += count
		if accumulated >= target {
			return time.Duration(uint64(1)<<i) * time.Microsecond
		}
	}
	return 0
}

// phaseResult records measured outcomes of one isolated cache policy and workload.
type phaseResult struct {
	// Name identifies the scenario and its policy in the report.
	Name string
	// Seconds includes workers draining their admitted operations.
	Seconds float64
	// Completed counts successful and failed operations, including local writes.
	Completed uint64
	// AllocatedBytes counts process heap bytes allocated since this workload's preparation finished.
	AllocatedBytes uint64
	// Allocations counts process heap allocations during this workload, including terminal instrumentation.
	Allocations uint64
	// Success counts operations returning the expected result without an error.
	Success uint64
	// Errors counts operations that failed without an execution-budget rejection.
	Errors uint64
	// Rejected preserves the execution-budget rejection count in older reports.
	Rejected uint64
	// Corrupt counts returned data that failed identity or payload validation.
	Corrupt uint64
	// Writes counts successful whole-value cache writes during measurement.
	Writes uint64
	// Invalidations is retained for readers of reports from earlier versions.
	Invalidations uint64
	// SourceCalls counts physical backend callback entries, including bulk callbacks.
	SourceCalls uint64
	// SourceRecords counts records requested from those backend callbacks.
	SourceRecords uint64
	// PeakSource records peak physically executing backend callbacks.
	PeakSource int64
	// Active preserves the occupied execution slot count in older reports.
	Active int
	// Queued preserves the execution budget queue depth in older reports.
	Queued int
	// P50Micros is an approximate upper-bound median request latency in microseconds.
	P50Micros float64
	// P95Micros is an approximate upper-bound p95 request latency in microseconds.
	P95Micros float64
	// P99Micros is an approximate upper-bound p99 request latency in microseconds.
	P99Micros float64
	// SuccessP99Micros excludes rejection and failures to prevent misleading overload comparisons.
	SuccessP99Micros float64
	// Stats comes from Client.Stats rather than inferred hit or load counts.
	Stats soroi.Stats
}

// bytesPerOp averages this workload's process allocation bytes over its completed operations.
func (r phaseResult) bytesPerOp() float64 {
	if r.Completed == 0 {
		return 0
	}
	return float64(r.AllocatedBytes) / float64(r.Completed)
}

// allocationsPerOp averages this workload's process allocation count over its completed operations.
func (r phaseResult) allocationsPerOp() float64 {
	if r.Completed == 0 {
		return 0
	}
	return float64(r.Allocations) / float64(r.Completed)
}

// hitRate uses soroi's fresh Fetch decisions, excluding inspection reads and writes.
func (r phaseResult) hitRate() float64 {
	lookups := r.Stats.CacheHits + r.Stats.CacheMisses
	if lookups == 0 {
		return 0
	}
	return 100 * float64(r.Stats.CacheHits) / float64(lookups)
}

// rate returns completed caller operations per second, including failures and rejection.
func (r phaseResult) rate() float64 {
	if r.Seconds <= 0 {
		return 0
	}
	return float64(r.Completed) / r.Seconds
}

// runReport preserves configuration and per-phase results for independent inspection.
type runReport struct {
	// StartedAt records the wall-clock start independently of elapsed measurements.
	StartedAt time.Time
	// GoVersion identifies the runtime used by the workload and terminal.
	GoVersion string
	// Procs reports available Go execution parallelism.
	Procs int
	// Records counts actual materialized source records.
	Records int
	// PayloadBytes is the immutable payload size of each source record.
	PayloadBytes int
	// Workers is the number of concurrent caller loops.
	Workers int
	// Capacity preserves the legacy cache limit for report consumers.
	Capacity int
	// PhaseSeconds is the requested duration before draining each phase.
	PhaseSeconds float64
	// RequestsPerPhase optionally replaces the duration limit with a finite operation count.
	RequestsPerPhase uint64
	// BackendDelayMillis records the simulated source delay in relevant scenarios.
	BackendDelayMillis float64
	// Complete distinguishes a finished suite from cancellation or preparation failure.
	Complete bool
	// Phases contains completed phase results in execution order.
	Phases []phaseResult
}
