# v0.4.0-alpha.0.2 release comparisons

Measured on 2026-12-09 on Apple M3 Pro, macOS 14.6/darwin-arm64,
Go 1.27.1. This release comparison freezes three revisions:

| Build | Source commit |
| --- | --- |
| Preview 1 (`v0.4.0-alpha.0.1`) | `c237312c72b248f1f7f9ab36524702ddeb1a00af` |
| main at comparison start | `014706961a413460d1ad181c7e03eb1f16f9adf7` |
| Preview 2 library source | `49e54f0eaab4318d1870434a8db23a5f1729e199` |

The release merge `5fca8d1dbe4f24dee4c8f5fdf74a0b532f1ccccc` has the same tree
as the measured candidate. Subsequent release commits fix Windows archive
extraction in the benchmark command and record evidence; they do not change
the measured library implementation.

## Preview 1 comparison

[All 64 cases with time ranges, B/op and allocs/op](vs-preview1.md).

## main comparison

[All 64 cases with time ranges, B/op and allocs/op](vs-main.md).

## API migration and fair interpretation

Preview 1 and main return `Snapshot` from Get. Preview 2 returns `(value, ok)`
and exposes `GetState` for the previous full-state contract. The 48-case value
matrix compares the public task of retrieving retained Data/HasData from the
old Get against the new value Get. It therefore includes the API simplification,
not just changes behind an identical function signature. Sixteen supplemental
GetState cases preserve full-state semantics: old Get versus new GetState.
Both use one common workload and tiny version-specific adapters, archived below.

For snapshot callers, rename `client.Get` to `client.GetState`, and
`soroi.Get[V]` to `soroi.GetState[V]`. Value callers use `value, ok := client.Get(key)`
or `value, ok := soroi.Get[V](client, key)`. An unavailable value, invalid key,
closed client or typed mismatch returns false; GetState preserves detailed
errors and freshness. A cached zero/nil can be present; stale retained values
remain readable. Reads perform no source I/O and data remains shared read-only.

## Measurement method and tradeoffs

Each build runs all 64 cases four times for 300 ms per case with `-test.cpu=1,8`.
The build orders are preview1/main/preview2, preview2/main/preview1,
main/preview1/preview2, and preview2/preview1/main. Binaries run sequentially.
Medians average the middle two sorted values. Raw samples and min-max ranges
are retained. Parallel ns/op measures aggregate throughput rather than latency;
small changes and overlapping ranges do not establish significance.

One shared hot key or 1,024 preloaded keys; Get, GetState, Set and Mixed;
defaults, one-hour MaxAge, one-hour GCTime or MaxEntries=1,024. Initialization,
warm-up and final value verification occur outside timing. No expiration or
eviction occurs. Mixed alternates Set/Get, counting each API call as one
operation, not one pair. This is a local cache matrix, not a grouped query,
network, tail-latency, or production workload benchmark.

The candidate's eight-worker hot default value Get is 3.8455 ns/op versus
123.8 for preview 1 and 322.8 for main. Hot GCTime Get is 79.595 versus
498.85 and 589.1. Exact GCTime still updates a shared access timestamp.
For 1,024 keys and eight workers, default Set rises from preview 1's 36.82
to 55.735 ns/op (+51.4%); eligible overwrites allocate 64 B/op and 1 alloc/op.
Full-state GetState at 1,024 keys/eight workers rises from 27.095 to 29.45
ns/op (+8.7%) for default and 59.245 to 66.1 (+11.6%) for MaxAge. All rows,
including regressions and memory costs, are present in both reports.
Go truncates allocs/op to integers, so Mixed can report 0 with nonzero B/op.

## Evidence and reproduction

[Raw samples, common harness, API adapters, metadata, source patches and runner](inputs.tar.gz).
Archive SHA-256: `e68dd8f707bf4a6c7a6fd73b05e728969d0095fa830650a0909cc7241525a60e`. The archive's SHA256SUMS covers each payload.
The runner smoke-checks every case and validates exactly four samples for all
64 cases in each build before generating reports. There are 768 timed rows.

Extract the archive into a new absolute directory and verify SHA256SUMS. The
tracked Git objects above must exist in the source repository. Use a fresh
workspace; the runner refuses to append to existing raw samples:

```sh
SOROI_RELEASE_REPO=/absolute/path/to/soroi \
SOROI_RELEASE_WORKSPACE=/absolute/path/to/new-experiment \
python3 /absolute/path/to/extracted/compare.py
```

The runner exports the three pinned sources, overlays its common harness and
corresponding adapters, builds independent test binaries, smoke-checks them,
then measures. `GOFLAGS=` clears instrumentation, `GOWORK=off`, and
`GOTOOLCHAIN=local` fixes the installed Go toolchain. Tar, Git, Go, Python 3,
`sw_vers`, and `sysctl` are required for this macOS reproduction.
