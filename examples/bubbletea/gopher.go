package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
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

// gopherAsset retains the supplied square PNG without redrawing or modifying its pixels.
//
//go:embed gopher.png
var gopherAsset embed.FS

// gopher scales the original square canvas to half-block cells before workload measurements start.
func gopher() ([]string, error) {
	data, err := gopherAsset.ReadFile("gopher.png")
	if err != nil {
		return nil, fmt.Errorf("open mascot: %w", err)
	}
	logo, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode mascot: %w", err)
	}
	var pixels [36][36]color.RGBA
	bounds := logo.Bounds()
	for y := range pixels {
		for x := range pixels[y] {
			region := image.Rect(bounds.Min.X+x*bounds.Dx()/36, bounds.Min.Y+y*bounds.Dy()/36,
				bounds.Min.X+(x+1)*bounds.Dx()/36, bounds.Min.Y+(y+1)*bounds.Dy()/36)
			pixels[y][x] = logoPixel(logo, region)
		}
	}
	lines := make([]string, 0, len(pixels)/2)
	for y := 0; y+1 < len(pixels); y += 2 {
		var line strings.Builder
		for x, upper := range pixels[y] {
			lower := pixels[y+1][x]
			switch {
			case upper.A == 0 && lower.A == 0:
				line.WriteByte(' ')
			case upper.A == 0:
				fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%dm▄\x1b[0m", lower.R, lower.G, lower.B)
			case lower.A == 0:
				fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%dm▀\x1b[0m", upper.R, upper.G, upper.B)
			default:
				fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀\x1b[0m",
					upper.R, upper.G, upper.B, lower.R, lower.G, lower.B)
			}
		}
		lines = append(lines, line.String())
	}
	return lines, nil
}

// logoPixel averages premultiplied source pixels and blends antialiased edges onto the console's dark background.
func logoPixel(logo image.Image, region image.Rectangle) color.RGBA {
	var red, green, blue, alpha, count uint64
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			count++
			r, g, b, a := logo.At(x, y).RGBA()
			red, green, blue, alpha = red+uint64(r), green+uint64(g), blue+uint64(b), alpha+uint64(a)
		}
	}
	// Sub-byte average coverage is invisible at terminal resolution and must not paint the margin.
	if count == 0 || alpha/count < 257 {
		return color.RGBA{}
	}
	background := (65535*count - alpha) * 23 / 255
	return color.RGBA{R: uint8(min((red+background)/count/257, 255)),
		G: uint8(min((green+background)/count/257, 255)), B: uint8(min((blue+background)/count/257, 255)), A: 255}
}
