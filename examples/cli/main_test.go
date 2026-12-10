package main

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
)

// TestParseIDs preserves order and duplicates while rejecting invalid command arguments.
func TestParseIDs(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []int
	}{
		{name: "ordered duplicates", args: []string{"103", "101", "103"}, want: []int{103, 101, 103}},
		{name: "no arguments"},
		{name: "non-numeric ID", args: []string{"101", "abc"}},
		{name: "zero ID", args: []string{"0"}},
		{name: "negative ID", args: []string{"-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids, err := parseIDs(tc.args)
			if tc.want == nil {
				if err == nil {
					t.Fatalf("parseIDs(%v) unexpectedly succeeded", tc.args)
				}
				return
			}
			if err != nil || !slices.Equal(ids, tc.want) {
				t.Fatalf("parseIDs(%v) = %v, %v; want %v", tc.args, ids, err, tc.want)
			}
		})
	}
}

// TestRunBatch observes one real loopback POST and six ordered CLI output rows.
func TestRunBatch(t *testing.T) {
	var out bytes.Buffer
	args := []string{"101", "102", "101", "103", "104", "102"}
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"POST /projects/batch  ids=[101,102,103,104]",
		"101 Atlas    active",
		"102 Beacon   in review",
		"101 Atlas    active",
		"103 Canopy   active",
		"104 Drift    planned",
		"102 Beacon   in review",
		"6 results · 4 unique IDs · 1 backend request",
	}
	if got := strings.FieldsFunc(out.String(), func(c rune) bool { return c == '\n' }); !slices.Equal(got, want) {
		t.Fatalf("batch output:\n%s\nwant:\n%s", out.String(), strings.Join(want, "\n"))
	}
}

// TestRunMissingProject keeps valid rows and reports the missing project at each input position.
func TestRunMissingProject(t *testing.T) {
	var out bytes.Buffer
	args := []string{"999", "104", "999"}
	if err := run(context.Background(), args, &out); err == nil || err.Error() != "2 project lookups failed" {
		t.Fatalf("run returned %v", err)
	}
	want := "999 project not found\n104 Drift    planned\n999 project not found\n"
	if !strings.Contains(out.String(), want) ||
		!strings.Contains(out.String(), "3 results · 2 unique IDs · 1 backend request") {
		t.Fatalf("unexpected partial batch output:\n%s", out.String())
	}
}
