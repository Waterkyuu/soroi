package main

import (
	"fmt"
	"math"
	"strings"
)

// paint applies the console's restrained status palette without changing the terminal background.
func paint(shade, text string) string {
	code := "151;158;170"
	switch shade {
	case "cyan":
		code = "86;205;221"
	case "green":
		code = "156;213;156"
	case "yellow":
		code = "235;198;119"
	case "red":
		code = "230;126;126"
	case "white":
		code = "218;221;226"
	case "dim":
		code = "109;118;132"
	}
	return "\x1b[38;2;" + code + "m" + text + "\x1b[39m"
}

// fitLine clips only visible glyphs while preserving this renderer's ANSI color sequences.
func fitLine(text string, width int) string {
	var output strings.Builder
	visible, escape := 0, false
	for _, char := range text {
		if char == '\x1b' {
			escape = true
		}
		if !escape {
			if visible >= width {
				break
			}
			visible++
		}
		output.WriteRune(char)
		if escape && char == 'm' {
			escape = false
		}
	}
	return output.String() + "\x1b[0m"
}

// displayWidth counts the single-column glyphs and ANSI SGR sequences emitted by this console.
func displayWidth(text string) int {
	width, escape := 0, false
	for _, char := range text {
		if char == '\x1b' {
			escape = true
		}
		if !escape {
			width++
		}
		if escape && char == 'm' {
			escape = false
		}
	}
	return width
}

// progressBar renders a clamped proportion without inventing progress for unmeasured work.
func progressBar(fraction float64, width int) string {
	filled := int(max(0, min(1, fraction)) * float64(width))
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// sparkline plots a bounded rolling history using either its observed peak or a fixed percentage scale.
func sparkline(history []float64, width int, maximum float64) string {
	if len(history) > width {
		history = history[len(history)-width:]
	}
	if maximum == 0 {
		for _, value := range history {
			maximum = max(maximum, value)
		}
	}
	levels := []rune("▁▂▃▄▅▆▇█")
	var output strings.Builder
	output.WriteString(strings.Repeat("·", width-len(history)))
	for _, value := range history {
		index := 0
		if maximum > 0 {
			index = int(math.Round(min(1, value/maximum) * 7))
		}
		output.WriteRune(levels[index])
	}
	return output.String()
}

// latencyText labels histogram bucket ceilings with explicit units.
func latencyText(micros float64) string {
	if micros >= 1000 {
		return fmt.Sprintf("%.1fms", micros/1000)
	}
	return fmt.Sprintf("%.0fus", micros)
}

// gopher draws an ordinary blue Go gopher with half-block pixels, using no image or framework dependency.
func gopher(monochrome bool) []string {
	if monochrome {
		return []string{
			"       .------------.       ",
			"    .-'   ___   ___  '-.    ",
			"   /     ( O ) ( O )   \\   ",
			"  |         .--.        |   ",
			"  |         |__|        |   ",
			"  |         | ||        |   ",
			" /|         '--'        |\\  ",
			"(_|                     |_) ",
			"  |                     |   ",
			"   \\                   /   ",
			"    '.___         ___.'     ",
			"       (__)-----(__)        ",
		}
	}
	var pixels [36][32]byte
	ellipse := func(cx, cy, rx, ry int, shade byte) {
		for y := max(0, cy-ry); y <= min(len(pixels)-1, cy+ry); y++ {
			for x := max(0, cx-rx); x <= min(len(pixels[0])-1, cx+rx); x++ {
				if (x-cx)*(x-cx)*ry*ry+(y-cy)*(y-cy)*rx*rx <= rx*rx*ry*ry {
					pixels[y][x] = shade
				}
			}
		}
	}
	// Ordered shapes keep the ears behind the body and facial features above it.
	ellipse(5, 9, 5, 5, 'c')
	ellipse(27, 9, 4, 5, 'c')
	ellipse(5, 9, 2, 2, 't')
	ellipse(27, 9, 2, 2, 't')
	ellipse(16, 20, 12, 15, 'b')
	ellipse(16, 20, 11, 14, 'c')
	ellipse(5, 25, 3, 3, 't')
	ellipse(27, 25, 3, 3, 't')
	ellipse(10, 34, 4, 1, 't')
	ellipse(22, 34, 4, 1, 't')
	ellipse(10, 12, 5, 6, 'w')
	ellipse(22, 12, 5, 6, 'w')
	ellipse(12, 13, 2, 3, 'b')
	ellipse(20, 13, 2, 3, 'b')
	ellipse(11, 12, 1, 1, 'w')
	ellipse(19, 12, 1, 1, 'w')
	ellipse(16, 20, 5, 3, 't')
	ellipse(16, 18, 2, 1, 'b')
	for y := 22; y < 27; y++ {
		for x := 13; x < 20; x++ {
			pixels[y][x] = 'w'
			if x == 16 {
				pixels[y][x] = 'b'
			}
		}
	}
	palette := map[byte]string{
		'c': "75;193;213",
		'b': "25;31;36",
		'w': "235;240;236",
		't': "213;183;139",
		0:   "23;23;23",
	}
	lines := make([]string, 0, len(pixels)/2)
	for y := 0; y+1 < len(pixels); y += 2 {
		var line strings.Builder
		for x := range pixels[y] {
			fmt.Fprintf(&line, "\x1b[38;2;%sm\x1b[48;2;%sm▀", palette[pixels[y][x]], palette[pixels[y+1][x]])
		}
		lines = append(lines, line.String()+"\x1b[0m")
	}
	return lines
}
