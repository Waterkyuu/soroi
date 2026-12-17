// Command mobile previews a paginated train timetable and optimistic bookmarks.
package main

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"
)

// railTheme keeps the timetable flat while using Fyne's default typography.
type railTheme struct {
	// Theme supplies the standard widget sizes, fonts and icons.
	fyne.Theme
}

// Color removes scroll shadows and keeps the loading bar consistent with links.
func (t railTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameShadow:
		return color.Transparent
	case theme.ColorNamePrimary:
		return ink(blue)
	default:
		return t.Theme.Color(name, variant)
	}
}

// main keeps the departure list alive while a passenger inspects a train.
func main() {
	a := app.NewWithID("org.soroi.rail")
	a.Settings().SetTheme(railTheme{Theme: theme.DefaultTheme()})
	w := a.NewWindow("Kumo Rail")
	w.SetPadded(false)
	w.Resize(fyne.NewSize(390, 780))
	j := newJourney(timetable(800*time.Millisecond), saveTrain(1100*time.Millisecond))
	defer j.client.Close()
	j.render = func() { j.show(w) }
	j.render()
	a.Lifecycle().SetOnStarted(func() {
		go func() {
			for range j.query.Updates() {
				fyne.Do(j.render)
			}
		}()
	})
	w.ShowAndRun()
}
