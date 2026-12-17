package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TestField protects the terminal from control sequences and measures wide characters in columns.
func TestField(t *testing.T) {
	text := Field("a\x1b[31m\n東京 in CI", 8)
	if strings.ContainsAny(text, "\x1b\n") || ansi.StringWidth(text) != 8 {
		t.Fatalf("%q", text)
	}
}

// TestScreenBounds checks that compact and tall screens keep the controls and never wrap a row.
func TestScreenBounds(t *testing.T) {
	for _, w := range []int{80, 96, 150} {
		p := Page{
			Width:  w,
			Height: 24,
			Title:  "Actions",
			Cursor: 5,
			Rows:   []string{"a", "b", "c", "d", "e", "focused"},
			Keys:   "quit",
		}
		text := ansi.Strip(p.View().Content)
		if !strings.Contains(text, "focused") || !strings.Contains(text, "quit") ||
			strings.Count(text, "\n") >= p.Height {
			t.Fatal(text)
		}
		for line := range strings.SplitSeq(text, "\n") {
			if ansi.StringWidth(line) > w {
				t.Fatalf("wrapped at %d: %q", w, line)
			}
		}
	}
}
