package main

import (
	"strings"
	"testing"
)

// TestGopherPreservesSquareLogo checks the embedded canvas and transparent margin.
func TestGopherPreservesSquareLogo(t *testing.T) {
	lines, err := gopher()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 18 {
		t.Fatalf("square logo must occupy 36 columns by 18 half-block rows, got %d rows", len(lines))
	}
	for _, line := range lines {
		if displayWidth(line) != 36 {
			t.Fatalf("logo canvas changed width: %d", displayWidth(line))
		}
	}
	if strings.TrimSpace(lines[0]) != "" {
		t.Fatal("transparent top margin was painted over")
	}
	if !strings.Contains(strings.Join(lines, ""), "▀") {
		t.Fatal("original image did not produce colored half-block pixels")
	}
}
