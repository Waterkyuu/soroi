// Command search previews a live Japanese destination picker for Kumo Rail.
package main

import (
	"image/color"
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"
)

// main attaches one private query client to the lifetime of the picker.
func main() {
	a := app.NewWithID("org.soroi.rail.search")
	w := a.NewWindow("Kumo Rail · Destinations")
	w.SetPadded(false)
	w.Resize(fyne.NewSize(390, 780))
	// Fyne's desktop mobile preview uses a larger logical canvas than a phone.
	scale := float32(1)
	desktop := runtime.GOOS != "ios" && runtime.GOOS != "android"
	if desktop && fyne.CurrentDevice().IsMobile() {
		scale = 1.55
	}
	a.Settings().SetTheme(newSearchTheme(scale))
	load := places("https://geocoding-api.open-meteo.com/v1/search")
	p := newPicker(debounce(250*time.Millisecond, load), fyne.Do)
	defer p.client.Close()
	w.SetContent(p.screen())
	w.ShowAndRun()
}

// searchTheme gives native input controls the same light appearance as the timetable.
type searchTheme struct {
	// Theme provides Fyne's standard fonts and icons.
	fyne.Theme
	// scale adapts the controls to the preview's logical display size.
	scale float32
	// lineHeight matches the box used by Fyne's single-line entry.
	lineHeight float32
}

// newSearchTheme sizes the magnifier to the text line because Entry anchors it at the top padding.
func newSearchTheme(scale float32) searchTheme {
	t := searchTheme{Theme: theme.DefaultTheme(), scale: scale}
	t.lineHeight = fyne.MeasureText("M", t.Size(theme.SizeNameText), fyne.TextStyle{}).Height
	return t
}

// Color keeps active controls blue while the input stays on a neutral background.
func (t searchTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameShadow, theme.ColorNameInputBorder:
		return color.Transparent
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		return color.NRGBA{G: 102, B: 204, A: 255}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 100, G: 100, B: 104, A: 255}
	case theme.ColorNameBackground:
		return color.White
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 245, G: 245, B: 247, A: 255}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 29, G: 29, B: 31, A: 255}
	default:
		return t.Theme.Color(name, theme.VariantLight)
	}
}

// Size scales the native field and its cursor together with the surrounding text.
func (t searchTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 17 * t.scale
	case theme.SizeNameInlineIcon:
		return t.lineHeight
	case theme.SizeNameInnerPadding:
		return 10 * t.scale
	case theme.SizeNameInputRadius:
		return 15 * t.scale
	case theme.SizeNameInputBorder:
		return 0
	default:
		return t.Theme.Size(name) * t.scale
	}
}
