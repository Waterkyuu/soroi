# Cache matrix comparison

Baseline commit: `49e54f0eaab4318d1870434a8db23a5f1729e199`

Candidate HEAD: `49e54f0eaab4318d1870434a8db23a5f1729e199`

Candidate tree: `154e01fcfd472a86cad1c2f72d64a3a59c299535`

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
| BenchmarkCacheBaseline/Get/Keys=1/Default | 19.455 (19.34–19.75) | 21.27 (21.16–21.33) | +9.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/Default-8 | 3.296 (3.272–3.631) | 3.585 (3.583–4.021) | +8.8% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime | 36.44 (35.85–40.99) | 38.32 (37.67–38.47) | +5.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/GCTime-8 | 77.37 (76.9–83.36) | 80.855 (78.01–83.78) | +4.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge | 50.415 (49.39–51.28) | 48.69 (47.03–50.45) | -3.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxAge-8 | 8.4805 (8.376–9.318) | 8.113 (7.825–8.615) | -4.3% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries | 92.315 (90.9–97.92) | 98.01 (92.93–103.4) | +6.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1/MaxEntries-8 | 232.2 (229.9–233.3) | 227.15 (211.3–229) | -2.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default | 30.52 (29.96–32.65) | 32.535 (31.98–33.74) | +6.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/Default-8 | 5.106 (4.803–7.201) | 5.3945 (5.121–5.626) | +5.7% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime | 44.65 (43.89–47.97) | 47.61 (45.68–47.89) | +6.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/GCTime-8 | 7.832 (7.69–8.122) | 8.336 (8.099–8.448) | +6.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge | 63.495 (60.42–66.02) | 60.045 (59.03–60.45) | -5.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxAge-8 | 10.025 (9.756–10.74) | 9.7745 (9.579–9.938) | -2.5% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries | 111.55 (105.9–117.1) | 108.1 (106.7–108.8) | -3.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Get/Keys=1024/MaxEntries-8 | 292.75 (282.7–301.6) | 292.25 (282.1–308.3) | -0.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default | 71.79 (70.25–72.54) | 60.565 (56.6–73.79) | -15.6% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/Default-8 | 139.3 (135.8–146) | 141.1 (132.7–145.7) | +1.3% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime | 90.21 (89.32–91.86) | 80.625 (77.84–84.45) | -10.6% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/GCTime-8 | 149.15 (134.2–158.7) | 148.7 (138.1–159.6) | -0.3% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge | 84.645 (83.55–86.11) | 78.175 (70.82–87.31) | -7.6% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxAge-8 | 159.35 (158.3–160.7) | 157.1 (144.3–182.6) | -1.4% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries | 116.4 (115.3–118.1) | 124.8 (115.5–126.7) | +7.2% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1/MaxEntries-8 | 280.3 (279.4–281.7) | 276.4 (272.3–280.5) | -1.4% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default | 82.075 (81.42–82.66) | 67.135 (65.63–72.39) | -18.2% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/Default-8 | 29.055 (28.76–29.29) | 25.58 (24.56–27.85) | -12.0% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime | 108.65 (107.5–111.3) | 91.705 (89.97–97.16) | -15.6% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/GCTime-8 | 37.305 (37.08–51.16) | 32.675 (31.21–39.06) | -12.4% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge | 98.805 (97.9–100.1) | 82.25 (81.55–83.67) | -16.8% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxAge-8 | 33.615 (32.37–34.41) | 29.6 (27.81–46.21) | -11.9% | 32 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries | 131.3 (127.8–138.5) | 128.55 (127.9–133.2) | -2.1% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Mixed/Keys=1024/MaxEntries-8 | 260.25 (259.1–269.4) | 265.5 (264.9–271.8) | +2.0% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/Default | 111.35 (107.6–121.9) | 81.99 (81.75–107.6) | -26.4% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/Default-8 | 233.1 (184.4–238.1) | 221.6 (186.7–229.8) | -4.9% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime | 145.2 (142.8–146.9) | 115.2 (113.3–123.3) | -20.7% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/GCTime-8 | 211.95 (206–216.8) | 201.25 (190.9–210.8) | -5.0% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge | 112.9 (111–122.2) | 93.345 (86.26–105.6) | -17.3% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxAge-8 | 220.45 (190.3–243.1) | 220 (204.3–236.3) | -0.2% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries | 131.9 (131–135.6) | 141.95 (135.7–165.6) | +7.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1/MaxEntries-8 | 263.2 (260.9–265.3) | 264.9 (236.3–271.4) | +0.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default | 126.9 (123.3–133.9) | 91.57 (89.29–101.3) | -27.8% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/Default-8 | 49.24 (47.45–55.73) | 39.915 (39–58.36) | -18.9% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime | 171.95 (165.9–192.2) | 131.65 (125.5–172.8) | -23.4% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/GCTime-8 | 62.73 (61.33–64.59) | 47.44 (47.04–53.32) | -24.4% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge | 129.35 (126.9–137.7) | 96.78 (94.12–100.2) | -25.2% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxAge-8 | 49.415 (47.91–63.24) | 44.84 (39.96–58.77) | -9.3% | 64 | 0 | 1 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries | 150.15 (149.6–152.3) | 151.1 (148.6–153.6) | +0.6% | 0 | 0 | 0 | 0 |
| BenchmarkCacheBaseline/Set/Keys=1024/MaxEntries-8 | 270.9 (266.9–272.7) | 269.15 (262.6–274.2) | -0.6% | 0 | 0 | 0 | 0 |
