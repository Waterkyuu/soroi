# Strict capacity LRU single-owner comparison

Measured on 2026-12-07; archived on 2026-12-08. Positive MaxEntries clients use
one storage owner because their strict global LRU already serializes retained
state. Coordinated writes acquire their lock set directly. Unbounded clients
retain 64 buckets. Linked-list updates, synchronous eviction, type bindings,
notifications and time-based retention contracts are unchanged.

## Source and measurement identities

- Baseline commit: `ecfe12ef098009937d91c506312f95db1d2f5d12`.
- Initial candidate tree: `76422029b664f55524cf912588def0f19a259047`.
- Final candidate tree: `a230e4f21317672620effec4929f91bbca1ee146`.
- Main harness SHA-256: `1625bfa43a26b82b28462c091e8997e649a2c1579b02a265587518e1c76a7bc3`.
- Churn harness SHA-256: `374bb1d63975132b601eeec4e8848bb19d63932e2127c6cb534f2a7d5860ab5c`.
- [Archived samples, native reports, candidate patches and harnesses](inputs.tar.gz).
- Archive SHA-256: `4b8e49d47d088af062cc331d898c9c4dd989455883b8095efe5b979427c05292`. `SHA256SUMS` inside the archive verifies every payload.

Go 1.27.1, darwin/arm64, Apple M3 Pro. The main matrix and churn comparison
collect four 300 ms samples per case per version, sequentially in before/after,
after/before, before/after, after/before order. Median averages the middle two
sorted samples. All runtime settings and immutable source identities are in the
archived native reports. GOFLAGS is cleared; GOWORK=off and GOTOOLCHAIN=local.

The main 48 cases use Get, Set and Mixed; one or eight workers; one shared hot key
or 1,024 prepared string keys in worker stripes; Default, one-hour MaxAge,
one-hour GCTime, or MaxEntries=1,024 alone. Get measures warm hits, Set measures
overwrites, and Mixed alternates Set and Get on the same key before advancing.
One operation is one public API call, not a Set/Get pair. Initialization, warm-up
and final readback are excluded. No expiry or capacity eviction occurs here.

Churn measures one Set cycling 256 prepared keys through capacity 128. Workers
use disjoint stripes. Policies enable capacity alone, MaxAge, GCTime, or both
time policies; enabled durations are one hour. This supplements the matrix with
capacity eviction and idle-task cleanup, without time-based expiration.
Interleaving changes eviction frequency; concurrent B/op changes cannot be read
as a fixed allocation cost per eviction. Final capacity and nonzero evictions
are asserted after timing.

Parallel ns/op measures aggregate throughput, not individual latency. Go truncates
allocs/op; four-sample midpoint medians can be fractional. Four samples describe
trends and do not establish significance; overlapping ranges need more evidence.

## Outcome and discarded routing shortcut

The initial candidate additionally bypassed key hashing for single-owner clients.
Its bounded cases improved by 54.4% to 76.4%, but default one-worker hot Get rose
19.3 -> 20.465 ns/op (+6.0%). That shortcut was removed. The final candidate
restores the original routing function and repeats the entire 48-case matrix
and 8-case churn comparison against the same baseline.

All 12 final bounded cases reduce median time by 52.5% to 75.8%, with no B/op or
allocs/op changes anywhere in the 48-case matrix. At eight workers and 1,024 keys,
Get is 625.5 -> 296.95 ns/op (-52.5%), Set 679.9 -> 263.65 (-61.2%), and Mixed
641.7 -> 255.2 (-60.2%). Default one-worker hot Get is 19.15 -> 19.175 (+0.1%).

Final churn median time falls by 28.0% to 48.9%. Some concurrent byte counts
increase; for example CapacityOnly-8 is 112 -> 158.5 B/op. All before/after
allocation counts and time ranges remain visible below.

The main matrix shows +13.4% for unbounded hot MaxAge Set at eight workers,
204.7 -> 232.1 ns/op, with overlapping ranges (197.2-235.8 and 185.5-238.1).
Independent confirmation uses the same final binaries, eight alternating
500 ms samples per version, and gives 242.6 -> 238.85 ns/op (-1.5%). This did
not reproduce a stable regression; neither observation replaces the other.

Correctness checks passed: task fmt, task lint, race-enabled task test, task build,
and a separate race-enabled one-operation churn smoke run. Tests cover LRU value
reads, concurrent capacity enforcement, grouped eviction and type protection,
combined retention boundaries, stale timer callbacks, and HTTP cache eviction.

## Reproduction

Extract the archive to a new absolute directory and verify its checksums:

```sh
archive_inputs=$(mktemp -d)
tar -xzf benchmarks/cache_matrix/results/2026-12-07-capacity-single-owner/inputs.tar.gz -C "$archive_inputs"
(cd "$archive_inputs" && shasum -a 256 -c SHA256SUMS)
experiment_root=$(mktemp -d)
git worktree add --detach "$experiment_root/candidate" ecfe12ef098009937d91c506312f95db1d2f5d12
git -C "$experiment_root/candidate" apply --binary "$archive_inputs/matrix-final/candidate.patch"
git -C "$experiment_root/candidate" add -- client.go client_buckets.go client_lock.go capacity_test.go e2e/cache_capacity_test.go capacity_benchmark_test.go
(cd "$experiment_root/candidate" && task bench-cache BASELINE=ecfe12ef098009937d91c506312f95db1d2f5d12 OUTPUT="$experiment_root/matrix")
```

Use `matrix/candidate.patch` instead to reconstruct the initial candidate. Patches
include all six changed source/test files and exclude unrelated user deletions.
The recorded candidate trees also identify the snapshots in the original Git
object store. The measurement snapshot predates this report; report-only changes
do not alter any measured Go source or harness.

For supplemental churn, export the baseline and reconstructed candidate separately,
copy `harnesses/capacity_benchmark_test.go` into both, and compile each root with
`GOFLAGS= GOWORK=off GOTOOLCHAIN=local go test -c -o <binary> .`. Alternate the
binaries for four rounds with:

```text
-test.run=^$ -test.bench=^BenchmarkCapacityChurn$ -test.cpu=1,8 -test.benchmem -test.benchtime=300ms -test.count=1
```

For the independent hot MaxAge write confirmation, use those same binaries for
eight alternating rounds with:

```text
-test.run=^$ -test.bench=^BenchmarkCacheBaseline$/^Set$/^Keys=1$/^MaxAge$ -test.cpu=8 -test.benchmem -test.benchtime=500ms -test.count=1
```

## Final 48-case matrix

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| BenchmarkCacheBaseline/Get/Keys=1/Default | 19.15 (19.1–19.43) | 19.175 (19.1–19.25) | +0.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/Default-8 | 3.25 (3.232–3.277) | 3.245 (3.235–3.271) | -0.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime | 35.93 (34.44–36.28) | 37.22 (36–38.03) | +3.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime-8 | 80.975 (76.57–83.9) | 81.305 (76.78–86.68) | +0.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge | 49.85 (49.4–50.32) | 49.8 (49.66–49.94) | -0.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge-8 | 9.5535 (8.802–9.616) | 9.7 (9.027–11.43) | +1.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries | 372.3 (372.1–372.9) | 90.275 (90.13–91.49) | -75.8% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries-8 | 566.15 (565.3–568.3) | 232.7 (232.2–233.1) | -58.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default | 29.205 (28.87–29.62) | 29.845 (29.49–30.37) | +2.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default-8 | 4.609 (4.574–4.77) | 4.653 (4.611–4.708) | +1.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime | 44.78 (43.9–45.13) | 44.825 (44.3–45.19) | +0.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime-8 | 7.672 (7.547–7.889) | 7.642 (7.454–7.731) | -0.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge | 59.955 (59.35–60.36) | 59.85 (59.8–60.83) | -0.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge-8 | 11.61 (10.75–12.69) | 11.45 (11.02–13.02) | -1.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries | 389.5 (388.4–389.7) | 106.7 (106.1–107.3) | -72.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries-8 | 625.5 (624.2–627.7) | 296.95 (289.1–297.8) | -52.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default | 68.39 (68.21–68.86) | 69.145 (68.76–69.47) | +1.1% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default-8 | 134.55 (116.9–143.4) | 138.95 (134.7–143.9) | +3.3% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime | 88.71 (88.29–90.01) | 89.6 (88.88–90.52) | +1.0% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime-8 | 151 (147.2–154.7) | 152.55 (148.6–155.9) | +1.0% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge | 82.72 (82.38–83.76) | 82.945 (82.71–83.45) | +0.3% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge-8 | 158.75 (156.6–161.1) | 159.75 (158.5–161.3) | +0.6% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries | 397.2 (395.4–397.9) | 114.75 (114.5–115.2) | -71.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries-8 | 602.5 (601.3–604.5) | 280.85 (280.1–282.3) | -53.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default | 79.605 (78.81–79.78) | 79.455 (78.52–80.19) | -0.2% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default-8 | 27.945 (27.5–28.27) | 28.11 (27.83–28.23) | +0.6% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime | 106.45 (106.1–106.8) | 106.6 (105.9–107.5) | +0.1% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime-8 | 35.48 (35.18–35.79) | 35.605 (35.45–36.29) | +0.4% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge | 96.295 (96.03–96.49) | 96.745 (95.98–96.87) | +0.5% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge-8 | 31.78 (31.6–32.09) | 32.045 (31.98–32.31) | +0.8% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries | 407.8 (407.3–410.4) | 125.55 (125.3–126.5) | -69.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries-8 | 641.7 (640.4–643.5) | 255.2 (254.3–256.9) | -60.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/Default | 106.45 (105.7–106.6) | 106.8 (106–107.1) | +0.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/Default-8 | 228.15 (226.7–231) | 224.8 (183.6–227.4) | -1.5% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime | 138 (137.7–139.7) | 139.2 (138.2–140.2) | +0.9% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime-8 | 206.6 (205.6–208.1) | 211.1 (202.5–215.5) | +2.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge | 110.35 (110–111.3) | 110.5 (110.3–116.3) | +0.1% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge-8 | 204.7 (197.2–235.8) | 232.1 (185.5–238.1) | +13.4% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries | 410.7 (409.8–410.9) | 129.2 (128.5–129.6) | -68.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries-8 | 622.05 (619.8–624.5) | 258.3 (254.2–265.7) | -58.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default | 121.75 (121.4–122.1) | 122.15 (121.9–122.4) | +0.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default-8 | 46.78 (45.67–47.75) | 47.655 (46.14–48.98) | +1.9% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime | 161.95 (161.6–164.2) | 162.55 (161.3–162.9) | +0.4% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime-8 | 59.93 (58.83–60.42) | 60.25 (59.11–60.5) | +0.5% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge | 125.35 (125–126.4) | 125.25 (124.7–125.5) | -0.1% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge-8 | 47.515 (46.96–48.49) | 48.105 (47.63–48.36) | +1.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries | 430.75 (430.7–431.8) | 148 (146.9–149.3) | -65.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries-8 | 679.9 (630.2–683.7) | 263.65 (262.7–265.1) | -61.2% | 0 | 0 | 0 | 0 |

## Final capacity churn

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| BenchmarkCapacityChurn/CapacityOnly | 668.95 (666.8–671.3) | 399.15 (396.2–416.3) | -40.3% | 336 | 336 | 2 | 2 |
| BenchmarkCapacityChurn/CapacityOnly-8 | 757.2 (736.8–760.1) | 398.35 (396.4–400.9) | -47.4% | 112 | 158.5 | 0 | 0 |
| BenchmarkCapacityChurn/GCTime | 958.7 (954.1–962.5) | 688.65 (674.9–690.7) | -28.2% | 565 | 565 | 6 | 6 |
| BenchmarkCapacityChurn/GCTime-8 | 856.55 (849–857.9) | 454.05 (449.5–466.6) | -47.0% | 190.5 | 200.5 | 2 | 2 |
| BenchmarkCapacityChurn/MaxAge | 674.9 (668.4–681) | 404.05 (403.3–409.1) | -40.1% | 336 | 336 | 2 | 2 |
| BenchmarkCapacityChurn/MaxAge-8 | 762.55 (758.2–769.8) | 396.5 (394.9–400.2) | -48.0% | 111.5 | 151.5 | 0 | 0 |
| BenchmarkCapacityChurn/MaxAgeGCTime | 965.9 (962.5–968.3) | 695.9 (683.5–696.9) | -28.0% | 560 | 560 | 6 | 6 |
| BenchmarkCapacityChurn/MaxAgeGCTime-8 | 861.9 (858.8–871.1) | 440.45 (427.6–445.1) | -48.9% | 190.5 | 183 | 2 | 1.5 |

## Initial 48-case matrix with discarded routing shortcut

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| BenchmarkCacheBaseline/Get/Keys=1/Default | 19.3 (19.14–19.35) | 20.465 (20.41–20.57) | +6.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/Default-8 | 3.2655 (3.246–3.329) | 3.426 (3.399–3.455) | +4.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime | 36.965 (36.84–37.6) | 35.8 (35.43–36.73) | -3.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime-8 | 76.545 (75.98–83.17) | 80.285 (76.74–83.44) | +4.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge | 50.155 (49.36–51.36) | 50.095 (49.31–50.61) | -0.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge-8 | 9.3625 (8.48–10.52) | 8.797 (8.285–9.284) | -6.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries | 374.1 (372.6–379.8) | 88.39 (87.76–89.38) | -76.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries-8 | 565.8 (563.4–566.9) | 224.6 (220.5–226.8) | -60.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default | 29.555 (28.8–30.05) | 30.01 (29.74–30.77) | +1.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default-8 | 4.647 (4.567–4.77) | 4.815 (4.775–6.647) | +3.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime | 45.255 (44.41–46.09) | 44.79 (44.35–45.19) | -1.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime-8 | 7.681 (7.63–7.738) | 7.7515 (7.709–8.041) | +0.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge | 59.915 (59.25–61.09) | 60.68 (59.97–61.62) | +1.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge-8 | 10.54 (10.1–12.31) | 10.14 (9.881–11.14) | -3.8% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries | 390.1 (389.2–397.3) | 101.6 (99.49–102.8) | -74.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries-8 | 625.65 (623–629.2) | 285 (281.8–288.3) | -54.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default | 68.925 (68.02–69.5) | 69.275 (68.71–70.02) | +0.5% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default-8 | 139.85 (134.4–146.3) | 137.95 (113.7–141.5) | -1.4% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime | 89.515 (88.43–90.99) | 89.75 (89.39–93.35) | +0.3% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime-8 | 150.75 (148.1–153.7) | 147.45 (146.3–148.9) | -2.2% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge | 83.545 (82.56–84.6) | 83.35 (83.11–83.63) | -0.2% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge-8 | 158.2 (156.5–159.3) | 161.1 (150.3–163.7) | +1.8% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries | 397.85 (397–399.9) | 111.5 (110.3–112.2) | -72.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries-8 | 602.1 (601.2–608.8) | 272.05 (270.9–273.5) | -54.8% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default | 79.45 (79.07–81.53) | 80.1 (79.59–81.68) | +0.8% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default-8 | 28.03 (27.85–28.44) | 27.95 (27.8–28.12) | -0.3% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime | 106.25 (106–110.1) | 106.55 (106–108.4) | +0.3% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime-8 | 35.945 (35.39–38) | 35.765 (35.72–36.86) | -0.5% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge | 96.585 (95.81–97.71) | 95.755 (95.66–97.7) | -0.9% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge-8 | 32.865 (31.95–34.55) | 32.075 (31.82–33.7) | -2.4% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries | 407.65 (407.3–415.6) | 120.9 (120.2–122.7) | -70.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries-8 | 641.8 (641.1–644.1) | 246.55 (241.8–250.2) | -61.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/Default | 107.4 (106.3–108.7) | 107.1 (106–109.8) | -0.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/Default-8 | 232.7 (219.6–237.6) | 235.35 (190.6–236.7) | +1.1% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime | 139.6 (139.2–142.5) | 141.4 (140.6–143) | +1.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime-8 | 205.2 (201.3–206.1) | 213.8 (210.2–218) | +4.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge | 111 (109.1–112.4) | 111.8 (110.8–112.3) | +0.7% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge-8 | 233.95 (193–241.7) | 240.7 (237.8–241.4) | +2.9% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries | 411.4 (410.7–411.7) | 126.5 (124.8–178.9) | -69.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries-8 | 619 (613.6–623.2) | 251.35 (247.5–253.3) | -59.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default | 122.45 (121.4–123.2) | 122.95 (122.2–123.6) | +0.4% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default-8 | 47.455 (46.78–47.7) | 47.98 (46.4–48.58) | +1.1% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime | 161.75 (161.3–162.9) | 162.2 (160.5–164.4) | +0.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime-8 | 60.49 (59.72–60.89) | 60.37 (59.96–63.63) | -0.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge | 125.8 (125.1–131.8) | 125.55 (124.8–127.3) | -0.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge-8 | 47.49 (46.87–49.18) | 48.045 (47.53–50.23) | +1.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries | 430.65 (429.4–434.2) | 142.7 (141.5–145.1) | -66.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries-8 | 676.7 (659.4–684.8) | 257 (255.3–267.1) | -62.0% | 0 | 0 | 0 | 0 |

## Initial capacity churn

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| BenchmarkCapacityChurn/CapacityOnly | 670.9 (662.3–674) | 393.65 (387.7–407.6) | -41.3% | 336 | 336 | 2 | 2 |
| BenchmarkCapacityChurn/CapacityOnly-8 | 761.3 (757.3–765.1) | 365.4 (361.6–376.4) | -52.0% | 116 | 138.5 | 0 | 0 |
| BenchmarkCapacityChurn/GCTime | 959.2 (950.5–965.6) | 679.2 (670.6–683.1) | -29.2% | 565 | 565 | 6 | 6 |
| BenchmarkCapacityChurn/GCTime-8 | 855.2 (767–865.7) | 430.75 (422.3–437.6) | -49.6% | 197 | 191 | 2 | 1.5 |
| BenchmarkCapacityChurn/MaxAge | 675.95 (672.7–679.7) | 398.9 (394.2–410.4) | -41.0% | 336 | 336 | 2 | 2 |
| BenchmarkCapacityChurn/MaxAge-8 | 774.5 (764.2–775.5) | 371.55 (367.9–375.8) | -52.0% | 116.5 | 139 | 0 | 0 |
| BenchmarkCapacityChurn/MaxAgeGCTime | 969.9 (952.2–1021) | 679.75 (677.4–693.6) | -29.9% | 560 | 560 | 6 | 6 |
| BenchmarkCapacityChurn/MaxAgeGCTime-8 | 874.55 (871.4–881.1) | 422.05 (403.8–431.5) | -51.7% | 199.5 | 184 | 2 | 1 |

## Independent MaxAge write confirmation

```text
MaxAge hot-key writes: independent confirmation

Baseline: ecfe12ef098009937d91c506312f95db1d2f5d12
Candidate tree: a230e4f21317672620effec4929f91bbca1ee146
Command arguments: -test.run=^$ -test.bench=^BenchmarkCacheBaseline$/^Set$/^Keys=1$/^MaxAge$ -test.cpu=8 -test.benchmem -test.benchtime=500ms -test.count=1
Eight 500 ms samples per version; alternating order; same frozen binaries as the final churn comparison.
Before ns/op: [199.8, 238.7, 245.8, 244.3, 240.9, 246.6, 240.5, 244.7]
After ns/op: [236.4, 237.4, 235.8, 242.2, 240.4, 239.6, 238.4, 239.3]
Median: 242.6 -> 238.85 ns/op (-1.5%).
No source changes were made for this confirmation. Retain the original 48-case result separately.
```
