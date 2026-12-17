package main

import (
	_ "embed"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	// white is the shared canvas and the foreground of the primary action.
	white = 0xffffff
	// graphite is the primary text color on light surfaces.
	graphite = 0x1d1d1f
	// gray distinguishes secondary labels from departure times.
	gray = 0x7a7a7a
	// blue identifies available actions on white.
	blue = 0x0066cc
	// parchment groups the two timetable filters.
	parchment = 0xf5f5f7
	// hairline separates adjacent rows on white.
	hairline = 0xe0e0e0
	// rowHeight sets the vertical rhythm of the timetable in design points.
	rowHeight = 88
)

// coast is the Kamakura seaside photograph shared by both screens.
//
//go:embed kamakura.jpg
var coast []byte

// header fixes the route photo and date in place across navigation.
func (j *journey) header(s *sheet) {
	if j.selected == nil {
		icon := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">
<path fill="#1d1d1f" d="M3 6Q3 1 12 1T21 6V15Q21 18 17.5 19L21 23H18L16.2 21H7.8L6 23H3L6.5 19Q3 18 3 15Z"/>
<path fill="#fff" d="M5 6H11V12H5ZM13 6H19V12H13ZM9 3H15V4H9Z"/>
<circle cx="7" cy="15.5" r="1.3" fill="#fff"/><circle cx="17" cy="15.5" r="1.3" fill="#fff"/></svg>`
		s.add(canvas.NewImageFromResource(fyne.NewStaticResource("rail.svg", []byte(icon))), 18, 14, 24, 24)
		s.text("Kumo Rail", graphite, 49, 26, 130, 17, fyne.TextAlignLeading, true)
	} else {
		s.text("‹", blue, 18, 23, 18, 32, fyne.TextAlignLeading, false)
		s.text("Back", blue, 37, 26, 90, 17, fyne.TextAlignLeading, false)
		s.touch("Back", 0, 0, 120, 52, func() {
			j.selected = nil
			j.render()
		})
	}
	s.text("Sat, 21 Mar", graphite, 190, 26, 150, 14, fyne.TextAlignTrailing, false)

	img := canvas.NewImageFromResource(fyne.NewStaticResource("kamakura.jpg", coast))
	img.FillMode = canvas.ImageFillCover
	s.add(img, 0, 52, 360, 164)
}

// show restores the list offset before listening for user scrolls, so navigation cannot trigger a page load.
func (j *journey) show(w fyne.Window) {
	if j.selected != nil {
		w.SetContent(j.details(*j.selected))
		return
	}
	w.SetContent(j.departures())
	if j.onlySaved {
		return
	}
	list := j.scroll
	zoom := list.Size().Width / 360
	list.ScrollToOffset(fyne.NewPos(0, j.offset*zoom))
	list.OnScrolled = func(pos fyne.Position) {
		scale := list.Size().Width / 360
		if scale <= 0 {
			return
		}
		j.offset = pos.Y / scale
		remaining := list.Content.MinSize().Height - pos.Y - list.Size().Height
		if remaining <= 16*scale && j.query.Snapshot().Err == nil {
			j.more()
		}
	}
}

// departures filters the pages in memory so the Saved tab never needs its own timetable fetch.
func (j *journey) departures() fyne.CanvasObject {
	s := &sheet{}
	j.header(s)
	s.text("Kamakura", graphite, 20, 249, 320, 34, fyne.TextAlignLeading, true)
	s.text("From Fujisawa  ·  Enoden Line", 0x333333, 21, 283, 318, 15, fyne.TextAlignLeading, false)

	state := j.query.Snapshot()
	rows := &sheet{zoom: 1}
	var height float32
	var count int
	for _, p := range state.Data.Pages {
		for _, t := range p.trains {
			saved := j.saved(t)
			if saved {
				count++
			} else if j.onlySaved {
				continue
			}
			j.row(rows, t, height, saved)
			height += rowHeight
		}
	}
	s.block(parchment, 20, 313, 320, 44, 22)
	for i, label := range []string{"Departures", fmt.Sprintf("Saved (%d)", count)} {
		saved := i == 1
		x := 20 + float32(i)*160
		active := saved == j.onlySaved
		if active {
			s.block(hairline, x+3, 316, 154, 38, 19)
			s.block(white, x+4, 317, 152, 36, 18)
		}
		s.text(label, graphite, x, 335, 160, 15, fyne.TextAlignCenter, active)
		s.touch(label, x, 313, 160, 44, func() {
			j.onlySaved, j.saveErr = saved, nil
			j.render()
		})
	}

	switch {
	case j.onlySaved && count == 0:
		rows.text("No saved trains", graphite, 0, 116, 360, 21, fyne.TextAlignCenter, true)
		rows.text("Tap a star to save a departure.", gray, 0, 149, 360, 14, fyne.TextAlignCenter, false)
	case j.onlySaved:
	case state.Fetching:
		rows.text("Loading trains…", gray, 0, height+22, 360, 14, fyne.TextAlignCenter, false)
		rows.add(widget.NewProgressBarInfinite(), 115, height+39, 130, 3)
	case state.Err != nil || state.HasNextPage:
		label := "Later trains"
		if state.Err != nil {
			label = "Retry"
		}
		rows.text(label, blue, 0, height+24, 360, 14, fyne.TextAlignCenter, false)
		rows.touch(label, 0, height, 360, 48, j.more)
	default:
		rows.text("End of timetable", gray, 0, height+24, 360, 14, fyne.TextAlignCenter, false)
	}
	rows.listHeight = height + 52
	j.scroll = container.NewVScroll(container.New(rows, rows.items...))
	s.add(j.scroll, 0, 371, 360, 349)
	if j.saveErr != nil {
		s.block(parchment, 62, 653, 236, 44, 22)
		s.text("Couldn’t update saved trains", graphite, 62, 675, 236, 14, fyne.TextAlignCenter, false)
	}
	return s.content()
}

// touch binds the visible control to a labeled, finger-sized target.
func (s *sheet) touch(label string, x, y, width, height float32, run func()) {
	b := newButton(run)
	b.label = label
	s.add(b, x, y, width, height)
}

// route aligns the two station names with the times above them.
func (j *journey) route(s *sheet, t train, y float32) {
	size, right := float32(24), float32(268)
	if j.selected != nil {
		size, right = 34, 340
	}
	s.text(t.at(0), graphite, 20, y, 110, size, fyne.TextAlignLeading, true)
	s.text(t.at(34), graphite, right-110, y, 110, size, fyne.TextAlignTrailing, true)
	s.text("Fujisawa", gray, 21, y+27, 100, 14, fyne.TextAlignLeading, false)
	s.text("Kamakura", gray, right-100, y+27, 100, 14, fyne.TextAlignTrailing, false)
	center := (20 + right) / 2
	duration := "34 min"
	if j.selected == nil && j.pending != nil && j.pending.train == t {
		duration = "Updating…"
	}
	s.text(duration, 0x333333, center-42, y-4, 84, 12, fyne.TextAlignCenter, false)
	s.block(0xcccccc, center-32, y+10, 64, 1, 0)
	for _, x := range []float32{center - 32, center + 32} {
		s.block(gray, x-2.5, y+8, 5, 5, 2.5)
	}
}

// row separates navigation from the star's direct save action.
func (j *journey) row(s *sheet, t train, y float32, saved bool) {
	j.route(s, t, y+30)
	s.block(hairline, 20, y+87, 320, 0.7, 0)
	s.touch(t.at(0)+" to Kamakura", 0, y, 284, rowHeight, func() {
		j.selected, j.saveErr = &t, nil
		j.render()
	})
	fill, label := "none", "Save train"
	if saved {
		fill, label = "#0066cc", "Remove from saved"
	}
	s.star(306, y+31, fill)
	s.touch(label, 284, y+9, 68, 70, func() { j.toggle(t) })
}

// star draws the same outline for saved and unsaved departures.
func (s *sheet) star(x, y float32, fill string) {
	icon := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">
<path d="M12 2L15 9L22.5 9.6L16.8 14.6L18.6 22L12 18L5.4 22L7.2 14.6L1.5 9.6L9 9Z"
stroke="#0066cc" stroke-width="2" stroke-linejoin="round" fill="` + fill + `"/></svg>`
	s.add(canvas.NewImageFromResource(fyne.NewStaticResource("star"+fill+".svg", []byte(icon))), x, y, 25, 25)
}

// details shows intermediate times for the selected departure and its current bookmark state.
func (j *journey) details(t train) fyne.CanvasObject {
	s := &sheet{}
	j.header(s)
	j.route(s, t, 258)
	s.block(hairline, 20, 316, 320, 0.7, 0)
	s.text("Key stops", graphite, 20, 351, 160, 21, fyne.TextAlignLeading, true)
	s.text("Enoden Line", gray, 180, 351, 160, 14, fyne.TextAlignTrailing, false)
	s.block(0xcccccc, 28, 398, 2, 192, 1)
	minutes := []int{0, 11, 19, 29, 34}
	for i, station := range []string{"Fujisawa", "Enoshima", "Kamakura-kokomae", "Hase", "Kamakura"} {
		y := float32(398 + 48*i)
		end := i == 0 || i == len(minutes)-1
		if end {
			s.block(graphite, 23, y-6, 12, 12, 6)
		} else {
			s.block(gray, 24, y-5, 10, 10, 5)
			s.block(white, 26, y-3, 6, 6, 3)
		}
		s.text(station, graphite, 48, y, 215, 17, fyne.TextAlignLeading, end)
		s.text(t.at(minutes[i]), graphite, 266, y, 74, 17, fyne.TextAlignTrailing, end)
	}
	label := "Save train"
	if j.saved(t) {
		label = "Remove from saved"
	}
	if j.pending != nil && j.pending.train == t {
		label = "Removing…"
		if j.saved(t) {
			label = "Saved · Syncing…"
		}
	}
	if j.saveErr != nil {
		s.text("Change failed. Try again.", graphite, 0, 622, 360, 14, fyne.TextAlignCenter, false)
	}
	s.block(blue, 20, 640, 320, 50, 25)
	s.text(label, white, 20, 665, 320, 17, fyne.TextAlignCenter, false)
	s.touch(label, 20, 640, 320, 50, func() { j.toggle(t) })
	return s.content()
}
