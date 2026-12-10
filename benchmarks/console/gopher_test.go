package main

import (
	"strings"
	"testing"
)

// TestGopherPreservesSquareLogo checks the hand-drawn terminal canvas and empty margin.
func TestGopherPreservesSquareLogo(t *testing.T) {
	lines := gopher()
	if len(lines) != 24 {
		t.Fatalf("square logo must occupy 48 columns by 24 quadrant rows, got %d rows", len(lines))
	}
	for _, line := range lines {
		if displayWidth(line) != 48 {
			t.Fatalf("logo canvas changed width: %d", displayWidth(line))
		}
	}
	if strings.TrimSpace(lines[0]) != "" {
		t.Fatal("transparent top margin was painted over")
	}
	if !strings.Contains(strings.Join(lines, ""), "▘") {
		t.Fatal("terminal sprite did not produce colored quadrant characters")
	}
}

// TestGopherCellKeepsContourQuadrants checks that edges occupy the intended parts of a terminal cell.
func TestGopherCellKeepsContourQuadrants(t *testing.T) {
	palette := map[byte]string{'c': "39;195;213", 'o': "0;42;60"}
	for _, test := range []struct {
		// samples lists the top-left, top-right, bottom-left, and bottom-right colors.
		samples [4]byte
		// glyph is the visible quadrant shape after removing color escapes.
		glyph string
		// background distinguishes a solid second color from an empty margin.
		background bool
	}{
		{[4]byte{'.', '.', '.', '.'}, " ", false},
		{[4]byte{'c', '.', '.', '.'}, "▘", false},
		{[4]byte{'.', '.', '.', 'c'}, "▗", false},
		{[4]byte{'c', 'o', 'c', 'o'}, "▌", true},
		{[4]byte{'o', 'o', 'c', 'c'}, "▀", true},
	} {
		cell := gopherCell(test.samples, palette)
		if displayWidth(cell) != 1 || !strings.Contains(cell, test.glyph) {
			t.Fatalf("contour %q produced the wrong quadrant: %q", test.samples, cell)
		}
		if strings.Contains(cell, "\x1b[48;") != test.background {
			t.Fatalf("contour %q painted the wrong cell background", test.samples)
		}
	}
}
