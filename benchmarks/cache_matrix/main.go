// Command cache_matrix compares the complete cache matrix against an explicit Git baseline.
package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// main exposes one reproducible comparison command without third-party tools or libraries.
func main() {
	baseline := flag.String("baseline", "", "required pre-optimization Git revision")
	output := flag.String("output", "", "new results directory (defaults to a UTC timestamp)")
	benchtime := flag.String("benchtime", "300ms", "duration of each sample; keep identical for both versions")
	flag.Parse()
	root, err := command(".", "git", "rev-parse", "--show-toplevel")
	if err == nil {
		err = runComparison(strings.TrimSpace(string(root)), *baseline, *output, *benchtime)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// command keeps arguments out of the shell and fixes Go build settings for both snapshots.
func command(dir, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if name == "go" {
		cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	}
	data, err := cmd.CombinedOutput()
	if err != nil {
		return data, fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, data)
	}
	return data, nil
}

// gitValue resolves immutable source identities and returns Git errors with their command context.
func gitValue(root string, args ...string) (string, error) {
	data, err := command(root, "git", args...)
	return strings.TrimSpace(string(data)), err
}

// exportTree extracts a Git snapshot without checking out or changing the caller's working tree.
func exportTree(root, tree, destination string) error {
	if err := os.Mkdir(destination, 0o750); err != nil {
		return err
	}
	archive := destination + ".tar"
	if _, err := command(root, "git", "archive", "--format=tar", "--output="+archive, tree); err != nil {
		return err
	}
	// GNU tar treats a Windows drive prefix in an archive path as a remote host.
	// Resolve both names from their shared parent so extraction stays local on every platform.
	_, err := command(
		filepath.Dir(destination),
		"tar",
		"-xf", filepath.Base(archive),
		"-C", filepath.Base(destination),
	)
	return err
}

// runComparison freezes staged code, alternates four samples per build and preserves incomplete runs.
func runComparison(root, baseline, output, benchtime string) (resultErr error) {
	if baseline == "" {
		return fmt.Errorf("baseline is required: task bench-cache BASELINE=<pre-optimization-commit>")
	}
	if _, err := command(root, "git", "diff", "--quiet"); err != nil {
		return fmt.Errorf("stage the intended changes before benchmarking: %w", err)
	}
	untracked, err := gitValue(root, "ls-files", "--others", "--exclude-standard", "--", "*.go", "go.mod", "go.sum")
	if err != nil {
		return err
	}
	if untracked != "" {
		return fmt.Errorf("stage new Go source files before benchmarking:\n%s", untracked)
	}
	before, err := gitValue(root, "rev-parse", "--verify", baseline+"^{commit}")
	if err != nil {
		return err
	}
	head, err := gitValue(root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tree, err := gitValue(root, "write-tree")
	if err != nil {
		return err
	}
	if output == "" {
		output = filepath.Join(
			"benchmarks",
			"cache_matrix",
			"results",
			time.Now().UTC().Format("20060102T150405.000000000Z"),
		)
	}
	if !filepath.IsAbs(output) {
		output = filepath.Join(root, output)
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o750); err != nil {
		return err
	}
	if err := os.Mkdir(output, 0o750); err != nil {
		return fmt.Errorf("results must use a new directory: %w", err)
	}
	metadata := fmt.Sprintf(
		"Baseline commit: `%s`\n\nCandidate HEAD: `%s`\n\nCandidate tree: `%s`\n",
		before,
		head,
		tree,
	)
	defer func() {
		if resultErr != nil {
			incomplete := "# Incomplete cache matrix comparison\n\n" + metadata + "\n\n```text\n" + resultErr.Error() + "\n```\n"
			// #nosec G703 -- The local CLI intentionally writes reports into the requested results directory.
			if err := os.WriteFile(filepath.Join(output, "report.md"), []byte(incomplete), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, "save incomplete report:", err)
			}
		}
	}()
	patch, err := command(root, "git", "diff", "--binary", before, tree)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(output, "candidate.patch"), patch, 0o600); err != nil {
		return err
	}
	temp, err := os.MkdirTemp("", "soroi-cache-matrix-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(temp); err != nil {
			fmt.Fprintln(os.Stderr, "remove temporary snapshots:", err)
		}
	}()
	for label, revision := range map[string]string{"before": before, "after": tree} {
		if err := exportTree(root, revision, filepath.Join(temp, label)); err != nil {
			return err
		}
	}
	// #nosec G304 -- The harness has a fixed filename inside the private temporary candidate export.
	harness, err := os.ReadFile(filepath.Join(temp, "after", "cache_baseline_benchmark_test.go"))
	if err != nil {
		return err
	}
	// #nosec G703 -- Only the fixed harness path inside the private baseline export is replaced.
	if err := os.WriteFile(
		filepath.Join(temp, "before", "cache_baseline_benchmark_test.go"),
		harness,
		0o600,
	); err != nil {
		return err
	}
	environment, err := command(
		root,
		"go",
		"env",
		"-json",
		"GOVERSION",
		"GOOS",
		"GOARCH",
		"CGO_ENABLED",
		"GOEXPERIMENT",
		"GOFLAGS",
	)
	if err != nil {
		return err
	}
	metadata += fmt.Sprintf(
		"\nHarness SHA-256: `%x`\n\nGo environment (GOFLAGS cleared, GOWORK=off, GOTOOLCHAIN=local):\n\n```json\n%s```\n",
		sha256.Sum256(harness),
		environment,
	)
	for _, key := range []string{"GOGC", "GOMEMLIMIT", "GODEBUG", "GOMAXPROCS"} {
		metadata += fmt.Sprintf("\n%s: `%s`\n", key, os.Getenv(key))
	}
	args := []string{
		"-test.run=^$",
		"-test.bench=^BenchmarkCacheBaseline$",
		"-test.cpu=1,8",
		"-test.benchmem",
		"-test.benchtime=" + benchtime,
		"-test.count=1",
	}
	metadata += "\nBuild: `go test -c -o <temporary-binary> .`\n\nSample arguments: `" + strings.Join(
		args,
		" ",
	) + "`\n\nOrder: before/after, after/before, before/after, after/before.\n"
	for _, label := range []string{"before", "after"} {
		fmt.Printf("Building %s snapshot\n", label)
		if _, err := command(
			filepath.Join(temp, label),
			"go",
			"test",
			"-c",
			"-o",
			filepath.Join(temp, label+".test"),
			".",
		); err != nil {
			return err
		}
	}
	raw := map[string][]byte{"before": {}, "after": {}}
	for round := range 4 {
		order := []string{"before", "after"}
		if round%2 != 0 {
			order = []string{"after", "before"}
		}
		for _, label := range order {
			fmt.Printf("Round %d/4: %s\n", round+1, label)
			data, runErr := command(filepath.Join(temp, label), filepath.Join(temp, label+".test"), args...)
			raw[label] = append(raw[label], []byte(fmt.Sprintf("\n# Round %d: %s\n", round+1, label))...)
			raw[label] = append(raw[label], data...)
			if err := os.WriteFile(filepath.Join(output, label+".txt"), raw[label], 0o600); err != nil {
				return err
			}
			if runErr != nil {
				return runErr
			}
			if _, err := parseSamples(data, 1); err != nil {
				return fmt.Errorf("round %d %s: %w", round+1, label, err)
			}
		}
	}
	report, err := renderReport(raw["before"], raw["after"], metadata)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(output, "report.md"), []byte(report), 0o600); err != nil {
		return err
	}
	fmt.Println("Complete 48-case comparison:", filepath.Join(output, "report.md"))
	return nil
}

// parseSamples validates the matrix contract and retains ns/op, B/op and allocs/op, including zeros.
func parseSamples(data []byte, count int) (map[string][][3]float64, error) {
	pattern := regexp.MustCompile(
		`^BenchmarkCacheBaseline/(Get|Set|Mixed)/Keys=(1|1024)/(Default|MaxAge|GCTime|MaxEntries)(-8)?$`,
	)
	result := make(map[string][][3]float64)
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		fields := strings.Fields(string(line))
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "Benchmark") {
			continue
		}
		if len(fields) != 8 || !pattern.MatchString(fields[0]) {
			return nil, fmt.Errorf("unexpected benchmark row: %s", line)
		}
		iterations, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || iterations == 0 {
			return nil, fmt.Errorf("invalid operation count: %s", line)
		}
		var metrics [3]float64
		for i, unit := range []string{"ns/op", "B/op", "allocs/op"} {
			value, err := strconv.ParseFloat(fields[2+i*2], 64)
			invalid := err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0
			if invalid || fields[3+i*2] != unit {
				return nil, fmt.Errorf("invalid %s measurement: %s", unit, line)
			}
			metrics[i] = value
		}
		if metrics[0] == 0 {
			return nil, fmt.Errorf("zero elapsed time: %s", line)
		}
		result[fields[0]] = append(result[fields[0]], metrics)
	}
	if len(result) != 48 {
		return nil, fmt.Errorf("got %d cases, require all 48", len(result))
	}
	for name, samples := range result {
		if len(samples) != count {
			return nil, fmt.Errorf("%s has %d samples, require %d", name, len(samples), count)
		}
	}
	return result, nil
}

// metricSummary computes the midpoint median and observed range for one measurement column.
func metricSummary(samples [][3]float64, column int) (median, minimum, maximum float64) {
	values := make([]float64, len(samples))
	for i, sample := range samples {
		values[i] = sample[column]
	}
	sort.Float64s(values)
	middle := len(values) / 2
	return (values[middle-1] + values[middle]) / 2, values[0], values[len(values)-1]
}

// renderReport compares every case separately and leaves statistical interpretation to additional sampling.
func renderReport(before, after []byte, metadata string) (string, error) {
	baseline, err := parseSamples(before, 4)
	if err != nil {
		return "", fmt.Errorf("baseline: %w", err)
	}
	candidate, err := parseSamples(after, 4)
	if err != nil {
		return "", fmt.Errorf("candidate: %w", err)
	}
	names := make([]string, 0, len(baseline))
	for name := range baseline {
		names = append(names, name)
	}
	sort.Strings(names)
	var report strings.Builder
	fmt.Fprintln(&report, "# Cache matrix comparison\n\n"+metadata)
	fmt.Fprintln(&report, "Four samples per case and version; median is the mean of the middle two values.")
	fmt.Fprintln(
		&report,
		"Time values use up to six significant digits. Go truncates allocs/op to an integer; Mixed may show 0 allocs/op with nonzero B/op.",
	)
	fmt.Fprintln(
		&report,
		"Time ranges show observed minimum–maximum. Small changes and overlapping ranges require more sampling; these results do not establish statistical significance.",
	)
	fmt.Fprintln(
		&report,
		"One operation is one public Get or Set. Mixed alternates Set and Get on the same key per worker (approximately 50:50, at most one extra Set per worker).",
	)
	fmt.Fprintln(
		&report,
		"No worker suffix means 1 worker; -8 means 8 workers. Parallel ns/op measures aggregate throughput, not request latency.",
	)
	fmt.Fprintln(
		&report,
		"MaxAge and GCTime are one hour; MaxEntries is 1,024. All cases are warm, without expiry or eviction. Values are prepared integers 42 and 43.",
	)
	fmt.Fprintln(
		&report,
		"\n[Baseline samples](before.txt) · [Candidate samples](after.txt) · [Candidate changes against baseline](candidate.patch)",
	)
	fmt.Fprintln(
		&report,
		"\n| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |",
	)
	fmt.Fprintln(&report, "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
	for _, name := range names {
		left, lowLeft, highLeft := metricSummary(baseline[name], 0)
		right, lowRight, highRight := metricSummary(candidate[name], 0)
		leftBytes, _, _ := metricSummary(baseline[name], 1)
		rightBytes, _, _ := metricSummary(candidate[name], 1)
		leftAllocs, _, _ := metricSummary(baseline[name], 2)
		rightAllocs, _, _ := metricSummary(candidate[name], 2)
		fmt.Fprintf(&report, "| %s | %.6g (%.6g–%.6g) | %.6g (%.6g–%.6g) | %+.1f%% | %g | %g | %g | %g |\n",
			name, left, lowLeft, highLeft, right, lowRight, highRight, (right/left-1)*100,
			leftBytes, rightBytes, leftAllocs, rightAllocs)
	}
	return report.String(), nil
}
