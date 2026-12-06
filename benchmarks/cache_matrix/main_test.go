package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// matrixOutput supplies deterministic complete samples without measuring machine speed.
func matrixOutput(count int, scale float64) []byte {
	var output strings.Builder
	for round := range count {
		for _, operation := range []string{"Get", "Set", "Mixed"} {
			for _, keys := range []int{1, 1024} {
				for _, policy := range []string{"Default", "MaxAge", "GCTime", "MaxEntries"} {
					for _, suffix := range []string{"", "-8"} {
						fmt.Fprintf(
							&output,
							"BenchmarkCacheBaseline/%s/Keys=%d/%s%s 100 %.2f ns/op 0 B/op 0 allocs/op\n",
							operation,
							keys,
							policy,
							suffix,
							float64(10+round*2)*scale,
						)
					}
				}
			}
		}
	}
	return []byte(output.String())
}

// TestRenderReport checks even-sample medians and prevents incomplete comparisons from passing.
func TestRenderReport(t *testing.T) {
	before := matrixOutput(4, 1)
	after := matrixOutput(4, 2)
	report, err := renderReport(before, after, "Fixture metadata")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Fixture metadata", "13 (10–16)", "26 (20–32)", "+100.0%", "| 0 | 0 | 0 | 0 |"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q", want)
		}
	}
	if got := strings.Count(report, "| BenchmarkCacheBaseline/"); got != 48 {
		t.Fatalf("got %d report rows, want 48", got)
	}
	decimalReport, err := renderReport(matrixOutput(4, 1.1), after, "")
	if err != nil || !strings.Contains(decimalReport, "14.3 (11–17.6)") {
		t.Fatalf("decimal medians should avoid floating-point display noise: %v", err)
	}

	cases := map[string][]byte{
		"missing round": matrixOutput(3, 1),
		"extra round":   matrixOutput(5, 1),
		"missing case": []byte(strings.ReplaceAll(string(before),
			"BenchmarkCacheBaseline/Get/Keys=1/Default 100", "NotMeasured 100")),
		"unknown case": []byte(strings.ReplaceAll(string(before), "/Mixed/", "/Unknown/")),
		"wrong units":  []byte(strings.ReplaceAll(string(before), "B/op", "bytes/op")),
		"nonfinite":    []byte(strings.ReplaceAll(string(before), "10.00 ns/op", "NaN ns/op")),
		"negative":     []byte(strings.ReplaceAll(string(before), "0 B/op", "-1 B/op")),
		"zero time":    []byte(strings.ReplaceAll(string(before), "10.00 ns/op", "0 ns/op")),
		"no work":      []byte(strings.ReplaceAll(string(before), " 100 ", " 0 ")),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := renderReport(before, data, ""); err == nil {
				t.Fatal("invalid measurements accepted")
			}
		})
	}
}

// TestRunComparison exercises Git snapshots, shared harnesses, real benchmark binaries and saved evidence.
func TestRunComparison(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.name", "Matrix Test"},
		{"config", "user.email", "matrix@example.com"},
		{"config", "core.hooksPath", "/dev/null"},
	} {
		if _, err := command(root, "git", args...); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"go.mod": "module matrixfixture\n\ngo 1.22\n",
		"cache_baseline_benchmark_test.go": "package matrixfixture\nimport \"testing\"\n" +
			"func BenchmarkCacheBaseline(b *testing.B) { b.Fatal(\"old harness must be replaced\") }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "test: baseline fixture"}} {
		if _, err := command(root, "git", args...); err != nil {
			t.Fatal(err)
		}
	}
	harness := `package matrixfixture
import "testing"
func BenchmarkCacheBaseline(b *testing.B) {
 for _, op := range []string{"Get", "Set", "Mixed"} {
  for _, keys := range []string{"1", "1024"} {
   for _, policy := range []string{"Default", "MaxAge", "GCTime", "MaxEntries"} {
    b.Run(op+"/Keys="+keys+"/"+policy, func(b *testing.B) {
     b.ReportAllocs()
     for i := 0; i < b.N; i++ { _ = i }
     b.ReportMetric(10, "ns/op")
    })
   }
  }
 }
}
`
	path := filepath.Join(root, "cache_baseline_benchmark_test.go")
	if err := os.WriteFile(path, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := command(root, "git", "add", "cache_baseline_benchmark_test.go"); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "results")
	if err := runComparison(root, "HEAD", output, "1x"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"before.txt", "after.txt", "report.md", "candidate.patch"} {
		data, err := os.ReadFile(filepath.Join(output, name))
		if err != nil || len(data) == 0 {
			t.Fatalf("missing evidence %s: %v", name, err)
		}
	}
	if err := runComparison(root, "HEAD", output, "1x"); err == nil {
		t.Fatal("existing results would be overwritten")
	}
	if err := os.WriteFile(path, []byte(harness+"\n// Unstaged change.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runComparison(root, "HEAD", filepath.Join(root, "unstaged"), "1x"); err == nil {
		t.Fatal("unstaged source accepted")
	}
	if err := os.WriteFile(path, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	untracked := filepath.Join(root, "new.go")
	if err := os.WriteFile(untracked, []byte("package matrixfixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runComparison(root, "HEAD", filepath.Join(root, "untracked"), "1x"); err == nil {
		t.Fatal("new untracked source accepted")
	}
	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}
	// A failed public assertion must preserve its raw output and mark the report incomplete.
	failing := strings.Replace(harness, "b.ReportMetric(10, \"ns/op\")", "b.Fatal(\"fixture failure\")", 1)
	if err := os.WriteFile(path, []byte(failing), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := command(root, "git", "add", "cache_baseline_benchmark_test.go"); err != nil {
		t.Fatal(err)
	}
	failedOutput := filepath.Join(root, "failed")
	if err := runComparison(root, "HEAD", failedOutput, "1x"); err == nil {
		t.Fatal("failed benchmark accepted")
	}
	failedReport, err := os.ReadFile(filepath.Join(failedOutput, "report.md"))
	if err != nil || !strings.Contains(string(failedReport), "# Incomplete cache matrix comparison") {
		t.Fatalf("failed comparison was not identified: %v", err)
	}
	failedSamples, err := os.ReadFile(filepath.Join(failedOutput, "before.txt"))
	if err != nil || !strings.Contains(string(failedSamples), "fixture failure") {
		t.Fatalf("failed samples were not preserved: %v", err)
	}
}
