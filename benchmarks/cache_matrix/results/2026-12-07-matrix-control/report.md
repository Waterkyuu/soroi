# Cache matrix comparison

Baseline commit: `f28929284df00ced11b0d8a12bdbfb249e249992`

Candidate HEAD: `1e094e72b9b8a89c78c8c3c7bb63085918aad2b4`

Candidate tree: `14c0b3e8ac61f9c6236e049725842d6819de6a56`

Harness SHA-256: `1625bfa43a26b82b28462c091e8997e649a2c1579b02a265587518e1c76a7bc3`

Go environment (GOFLAGS cleared, GOWORK=off, GOTOOLCHAIN=local):

```json
{
	"CGO_ENABLED": "1",
	"GOARCH": "arm64",
	"GOEXPERIMENT": "",
	"GOFLAGS": "",
	"GOOS": "darwin",
	"GOVERSION": "go1.27.1"
}
```

GOGC: ``

GOMEMLIMIT: ``

GODEBUG: ``

GOMAXPROCS: ``

Build: `go test -c -o <temporary-binary> .`

Sample arguments: `-test.run=^$ -test.bench=^BenchmarkCacheBaseline$ -test.cpu=1,8 -test.benchmem -test.benchtime=300ms -test.count=1`

Order: before/after, after/before, before/after, after/before.

Four samples per case and version; median is the mean of the middle two values.
Time values use up to six significant digits. Go truncates allocs/op to an integer; Mixed may show 0 allocs/op with nonzero B/op.
Time ranges show observed minimum–maximum. Small changes and overlapping ranges require more sampling; these results do not establish statistical significance.
One operation is one public Get or Set. Mixed alternates Set and Get on the same key per worker (approximately 50:50, at most one extra Set per worker).
No worker suffix means 1 worker; -8 means 8 workers. Parallel ns/op measures aggregate throughput, not request latency.
MaxAge and GCTime are one hour; MaxEntries is 1,024. All cases are warm, without expiry or eviction. Values are prepared integers 42 and 43.

[Baseline samples](before.txt) · [Candidate samples](after.txt) · [Candidate changes against baseline](candidate.patch)

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| BenchmarkCacheBaseline/Get/Keys=1/Default | 19.615 (19.21–20.21) | 19.8 (19.2–20.18) | +0.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/Default-8 | 3.419 (3.292–3.511) | 3.529 (3.285–3.675) | +3.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime | 38.555 (36.62–39.6) | 37.375 (34.48–39.92) | -3.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime-8 | 80.48 (77.48–83.53) | 78.965 (77.96–86.16) | -1.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge | 50.735 (49.86–51.82) | 50.98 (50.27–54.89) | +0.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge-8 | 8.7215 (8.573–8.915) | 8.9305 (8.755–9.096) | +2.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries | 380.85 (375.5–431.5) | 387.5 (379.6–413.7) | +1.7% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries-8 | 563.45 (554.8–571.9) | 565.9 (563.3–573.1) | +0.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default | 30.765 (30.2–32.59) | 30.445 (29.74–30.73) | -1.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default-8 | 4.8985 (4.751–5.009) | 5.0215 (4.835–5.366) | +2.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime | 45.035 (44.87–45.56) | 45.28 (44.23–45.77) | +0.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime-8 | 8.1205 (7.875–8.407) | 8.088 (7.852–8.671) | -0.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge | 61.235 (61.16–61.54) | 61.425 (60.84–62.06) | +0.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge-8 | 10.275 (10.07–11.21) | 10.53 (10.3–11.19) | +2.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries | 399.55 (394.3–411.4) | 405.1 (397.8–413.7) | +1.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries-8 | 624.9 (617.6–627.1) | 618.85 (595.7–627.4) | -1.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default | 73.07 (68.56–73.3) | 72.445 (69.55–73.34) | -0.9% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default-8 | 140.9 (135.1–149.7) | 139.1 (133–141.5) | -1.3% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime | 93.445 (91.74–95.9) | 92.415 (90.82–93.64) | -1.1% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime-8 | 149.9 (133.9–152.3) | 148.9 (135.3–157) | -0.7% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge | 86.44 (84.36–92.08) | 85.75 (84.49–90.79) | -0.8% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge-8 | 160.4 (158.3–167.4) | 160.25 (154.7–166.5) | -0.1% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries | 404.6 (402.6–413.7) | 404.65 (403.2–408.8) | +0.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries-8 | 605.4 (597.4–610.8) | 601.85 (597.7–609.6) | -0.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default | 82.895 (81.12–83.14) | 82.995 (79.43–84.92) | +0.1% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default-8 | 29.74 (27.8–31.65) | 31.22 (27.85–34.16) | +5.0% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime | 111.1 (107.9–111.3) | 111.05 (108.5–113.5) | -0.0% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime-8 | 37.49 (36.98–37.82) | 38.125 (36.54–39.8) | +1.7% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge | 99.575 (96.88–100.6) | 100.53 (97.72–110.7) | +1.0% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge-8 | 33.985 (31.74–36.77) | 34.52 (32.47–37.35) | +1.6% | 32 | 32 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries | 417.5 (415.4–421) | 420.2 (415.5–432.2) | +0.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries-8 | 638.25 (634.1–643.4) | 656.85 (642.2–671.7) | +2.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/Default | 109.95 (106.9–110.8) | 110.25 (109–113.4) | +0.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/Default-8 | 232.55 (230.6–235) | 231.25 (229.7–237.4) | -0.6% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime | 145.9 (143.7–150.3) | 147.3 (144.2–157.3) | +1.0% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime-8 | 214.95 (211.8–217.4) | 206.2 (200.1–212.5) | -4.1% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge | 115.1 (114.2–131.7) | 113.65 (112.5–115.2) | -1.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge-8 | 233.5 (206.6–237.8) | 234.15 (209.5–235.7) | +0.3% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries | 419.35 (413.7–461.7) | 425.95 (421.4–443.7) | +1.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries-8 | 623.9 (617.8–641.7) | 621.1 (616.6–623.1) | -0.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default | 127.95 (124.3–130.2) | 126.95 (124.7–128.4) | -0.8% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default-8 | 51.235 (49.16–52.92) | 49.835 (47.57–52.37) | -2.7% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime | 166.95 (164.1–177.9) | 164.95 (163.5–165.9) | -1.2% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime-8 | 65.33 (61.68–77.86) | 60.44 (60.11–61.15) | -7.5% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge | 134.55 (129.8–149.2) | 129.05 (128.9–146.4) | -4.1% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge-8 | 52.755 (49.87–58.25) | 48.625 (48.18–48.65) | -7.8% | 64 | 64 | 1 | 1 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries | 439.85 (436.5–445.5) | 436.05 (432.7–444.8) | -0.9% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries-8 | 679.4 (640.7–746.8) | 684.65 (682.5–686) | +0.8% | 0 | 0 | 0 | 0 |
