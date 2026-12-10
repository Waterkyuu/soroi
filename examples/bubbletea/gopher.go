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

// gopher draws the reference mascot as a detailed, hand-authored grid of terminal quadrants.
func gopher() []string {
	pixels := [...]string{
		"................................................................................................",
		"................................................................................................",
		"..........ooooooooooo............................ooooooooooo....................................",
		".......ooooocccccccooooo......................ooooocccccccooooo.................................",
		".....oooocccccccccccccoooo...................ooocccccccccccccoooo...............................",
		"....oooccccccoooooccccccooo................oooccccccoooooccccccooo..............................",
		"....oocccccooooooooocccccoo................oocccccooooooooocccccoo..............................",
		"...oooccccoooooooooooccccooooooooooooooooooooccccoooooooooooccccooo.............................",
		"...oooccccoooooooooooooooocccccccccccccccccoooooooooooooooooccccooo.............................",
		"...oooccccoooooooooooccccccccccccccccccccccccccccoooooooooooccccooo.............................",
		"....oooccccoooooooccccccccccccccccccccccccccccccccccooooooocccccoo..............................",
		".....ooocccooooccccccccccccccccccccccccccccccccccccccccoooccccooo...............................",
		"......oooooooccccccccccccccccccccccccccccccccccccccccccccooocooo................................",
		"........ooocccccccccccccccccccccccccccccccccccccccccccccccoooo..................................",
		".......ooccccccooooccccccccccccccccccccccccccccccccoooocccccooo.................................",
		".....ooocccccccowwwooooooooccccccccccccccccooooooowwwwoccccccooo................................",
		".....oocccccccoowwwwwwoooooooooccccccccooooowooowwwwwwooccccccooo...............................",
		"....ooccccccccowwwwwwwooowwooocccccccccoooowwooowwwwwwoocccccccoo...............................",
		"...oooccccccccowwwwwwwooooooooccccccccccoooooooowwwwwwoccccccccooo..............................",
		"...ooccccccccccowwwwwwwooooooccooooooocccoooooowwwwwwoocccccccccoo..............................",
		"...oocccwwwwwwccoowwwwwwwoocccccooooocccccoowwwwwwwoocccwwwwwcccoo..............................",
		"...oocccccccccwwcccooooocccccccccccccccccccccooooocccwwcccccccccoo..............................",
		"...ooccccwwwwwwwcccccccccccccccccccccccccoocccccccccccwwwwwwccccoo..............................",
		"....oocccccccccccccccccccccccccooooooooocccccccccccccccccccccccooo......ooooooooooo.............",
		".....oooccccccccccccccccccccccccccccccccccccccccccccccccccccccooo....oooorrrrrrrrroooooo........",
		"......ooooccccccccccccccccccccccccccccccccccccccccccccccccccooo....ooorrrrrrrrrrrrrrrrroooo.....",
		"........oooooocccccccccccccccccccccccccccccccccccccccccccoooo....ooorrrrrrrrrrrrrrrrrrroooooo...",
		"............ooorrrroooooccccccccooooocccccccccoooooooooooo....oooorrrrrrrrrrrrrrrrroooooo...o...",
		"..........oorrrrrrrrrrrrroooooooyyyyyoocooooorrrrrrrrrrrroooooorrrrrrrrrrrrrrrrrrooo............",
		".........oooooooooooorrrrrrrrroyyyyyyyorrrrrrrrrrrooooooooorrrrrrrrrrrrrrrrrrrrrooo.............",
		"........oddoooooccooooooooooooooyyyyyoooooooooooooooooooorrrrrrrrrrrrrrrrrrrrrrooo..............",
		".......oddroooocooooowwwwwoocccccooocccccoowwwwwooooccoooorrrrrrrrrrrrrrrrrrrrdoo...............",
		"......oddrooocooowwooowwwwwwwooooooooocoooowwwwooowooccooodrrrrrrrrrrrrrrrdddddoo...............",
		".....oodrrooocoooowwwwwwwooooooccccccccccoooowwwwwwooocooodddddddrrdddddddddddoo................",
		"....oodrrroooccooooooooooooccccccccccoooocccccooooocoocoooordddddddddddddddrrroo................",
		"....oodrrrooooccccooooocccccccccccoooccooooccccccccooccoooorrrrrrrrrrrrrrrrrrooo................",
		"...oodrrrrroooocccccccccccccccoooooocccccccoooooooooccoocoorrrrrrrrrrrrrrrrrroo.................",
		"...oodrrrrrooccoocccccccooooocccccccooooccccccccccccooocoorrrrrrrrrrrrrrrrrroo..................",
		"...oodrrrrrrooccccooooocccccccccccccccccooooooooooooccccoorrrrrrrrrrrrrrrrooo...................",
		"....oodrrrrrrooccccccccccccccccccccccccccccccccccccccccoorrrrrrrrrrrrrooooo.....................",
		".....ooooddoooooooccccccccccccccccccccccccccccccccccoooorrrrrrooooooooo.........................",
		"...........ooooooooooooocccccccccccccccccccccccooooooooooooooooo................................",
		".........ooowowwwowwwwwoooooooooooooooooooooooowwwwwowwwwowoo...................................",
		"........ooowowwwowwwwwwwwoo................oowwwwwwwwwowwwowoo..................................",
		".........ooooooooooooooooo..................ooooooooooooooooo...................................",
		"................................................................................................",
		"................................................................................................",
		"................................................................................................",
	}
	palette := map[byte]string{
		'o': "0;42;60",
		'c': "39;195;213",
		'w': "255;236;208",
		'r': "249;28;56",
		'd': "197;16;46",
		'y': "255;190;41",
	}
	lines := make([]string, 0, len(pixels)/2)
	for y := 0; y+1 < len(pixels); y += 2 {
		var line strings.Builder
		for x := 0; x+1 < len(pixels[y]); x += 2 {
			line.WriteString(
				gopherCell([4]byte{pixels[y][x], pixels[y][x+1], pixels[y+1][x], pixels[y+1][x+1]}, palette),
			)
		}
		lines = append(lines, line.String())
	}
	return lines
}

// gopherCell preserves four contour samples with one quadrant glyph and the two most frequent flat colors.
func gopherCell(samples [4]byte, palette map[byte]string) string {
	counts := make(map[byte]int, 4)
	for _, shade := range samples {
		counts[shade]++
	}
	foreground := byte('.')
	for _, shade := range samples {
		if shade != '.' && (foreground == '.' || counts[shade] > counts[foreground]) {
			foreground = shade
		}
	}
	if foreground == '.' {
		return " "
	}
	// Solid cells use the background so font metrics cannot leave seams between blocks.
	if counts[foreground] == len(samples) {
		return fmt.Sprintf("\x1b[48;2;%sm \x1b[0m", palette[foreground])
	}
	background := byte('.')
	if counts['.'] == 0 {
		for _, shade := range samples {
			if shade != foreground && counts[shade] > counts[background] {
				background = shade
			}
		}
	}
	mask := 0
	for index, shade := range samples {
		if shade == foreground {
			mask |= 1 << index
		}
	}
	quadrants := []rune(" ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█")
	cell := fmt.Sprintf("\x1b[38;2;%sm", palette[foreground])
	if background != '.' {
		cell += fmt.Sprintf("\x1b[48;2;%sm", palette[background])
	}
	return cell + string(quadrants[mask]) + "\x1b[0m"
}
