package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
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

// fitLine clips by terminal columns without splitting wide characters or ANSI color sequences.
func fitLine(text string, width int) string {
	return ansi.Truncate(text, width, "") + "\x1b[0m"
}

// displayWidth measures terminal columns, including Chinese guidance and styled mascot pixels.
func displayWidth(text string) int {
	return ansi.StringWidth(text)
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

// gopher draws a hand-authored terminal sprite with flat colors and deliberate, unblended edges.
func gopher() []string {
	pixels := [...]string{
		"....................................",
		"....................................",
		".....oooo............oooo...........",
		".....occcco..........occcco.........",
		"....occoocco........occoocco........",
		"....ocooooco........ocooooco........",
		"....ocooooco........ocooooco........",
		"....occooocccccccccccocoocco........",
		".....oocccccccccccccccccocco........",
		"....occccccccccccccccccccco.........",
		"...occccccccccccccccccccccco........",
		"..ocoooccccccccccccccccccoooo.......",
		"..occooooowoccccccccowoooooco.......",
		".occcowwwooooccccccoooowwwocco......",
		".occcowwwowwoccccccowwowwwocco......",
		".occcowwoooowccccccwoooowwocco......",
		".occccowwoooocccccccoooowwocco......",
		".occcccowwwwocoooocccowwwwocco......",
		".ocwwcccoooocoooooocccoooowwco......",
		"..ocwwccccccccoooocccccccwwcorro....",
		"..owwccccccccccccccoccccccwworrrro..",
		"...ocwcccccccoocccoccccccwcorrrrrro.",
		"....occccccccccoooocccccccorrrrrrrro",
		"...oroorrrrrocooocccccorrroorrrrrro.",
		"..orrorrrrrocoyyyoccccorrrorrrrro...",
		"..oroccccccccoyyyoccccccccorrrro....",
		".orroccowwwoccoooccccowwwoodddo.....",
		".orrocowowwwoccoooooowwowooddro.....",
		".orroocccowwooccccccowowocodro......",
		".orrrooccoooccccccccccoccorrro......",
		".orrrooocccccccccooooccocorro.......",
		"..orrrocccccccooooccccccorro........",
		"...orrroooooooccooooooooro..........",
		"......oowwwwwwocccccowwwwwwoo.......",
		".....owwowwowwo.....owwowwowwo......",
		"......oooooooo.......oooooooo.......",
	}
	palette := map[byte]string{
		'o': "0;50;68",
		'c': "39;195;213",
		'w': "255;236;208",
		'r': "249;28;56",
		'd': "197;16;46",
		'y': "255;190;41",
	}
	lines := make([]string, 0, len(pixels)/2)
	for y := 0; y+1 < len(pixels); y += 2 {
		var line strings.Builder
		for x := range len(pixels[y]) {
			upper, lower := pixels[y][x], pixels[y+1][x]
			switch {
			case upper == '.' && lower == '.':
				line.WriteByte(' ')
			case upper == '.':
				fmt.Fprintf(&line, "\x1b[38;2;%sm▄\x1b[0m", palette[lower])
			case lower == '.':
				fmt.Fprintf(&line, "\x1b[38;2;%sm▀\x1b[0m", palette[upper])
			default:
				fmt.Fprintf(&line, "\x1b[38;2;%sm\x1b[48;2;%sm▀\x1b[0m", palette[upper], palette[lower])
			}
		}
		lines = append(lines, line.String())
	}
	return lines
}
