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
	// black is the edge-to-edge background on the train detail screen.
	black = 0x000000
	// white is the list canvas and the text color on dark surfaces.
	white = 0xffffff
	// graphite is the primary text color on light surfaces.
	graphite = 0x1d1d1f
	// gray distinguishes secondary labels from departure times.
	gray = 0x7a7a7a
	// blue identifies available actions on white.
	blue = 0x0066cc
	// onDark makes links legible on the black detail screen.
	onDark = 0x2997ff
	// rowHeight sets the vertical rhythm of the timetable in design points.
	rowHeight = 88
)

// coast is the Kamakura seaside photograph shared by both screens.
//
//go:embed kamakura.jpg
var coast []byte

// photo crops the coastal image to the full width without distorting the train.
func (s *sheet) photo() {
	img := canvas.NewImageFromResource(fyne.NewStaticResource("kamakura.jpg", coast))
	img.FillMode = canvas.ImageFillCover
	s.add(img, 0, 144, 360, 174)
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
	s.text("Kumo Rail", graphite, 20, 24, 150, 17, fyne.TextAlignLeading, true)
	s.text("Sat, 21 Mar", 0x333333, 190, 24, 150, 14, fyne.TextAlignTrailing, false)
	s.block(0xe0e0e0, 0, 47, 360, 1, 0)
	s.text("Kamakura", graphite, 0, 82, 360, 40, fyne.TextAlignCenter, true)
	s.text("From Fujisawa on the Enoden Line", 0x333333, 0, 118, 360, 14, fyne.TextAlignCenter, false)
	s.photo()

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
	s.block(0xe0e0e0, 0, 370, 360, 1, 0)
	for i, label := range []string{"Departures", fmt.Sprintf("Saved (%d)", count)} {
		saved := i == 1
		x := float32(i) * 180
		color := uint32(gray)
		if saved == j.onlySaved {
			color = blue
			s.block(blue, x+31, 368, 118, 3, 1)
		}
		s.text(label, color, x, 344, 180, 17, fyne.TextAlignCenter, true)
		s.touch(label, x, 318, 180, 52, func() {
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
		s.block(graphite, 62, 653, 236, 44, 22)
		s.text("Couldn’t update saved trains", white, 62, 675, 236, 14, fyne.TextAlignCenter, false)
	}
	return s.content(white)
}

// touch binds the visible control to a labeled, finger-sized target.
func (s *sheet) touch(label string, x, y, width, height float32, run func()) {
	b := newButton(run)
	b.label = label
	s.add(b, x, y, width, height)
}

// times centers the arrow independently of the fallback glyph's spacing.
func (s *sheet) times(t train, rgb uint32, center, y, size float32) {
	s.text(t.at(0), rgb, center-4*size, y, 3*size, size, fyne.TextAlignTrailing, true)
	s.text("→", rgb, center-size, y, 2*size, size, fyne.TextAlignCenter, false)
	s.text(t.at(34), rgb, center+size, y, 3*size, size, fyne.TextAlignLeading, true)
}

// row separates navigation from the star's direct save action.
func (j *journey) row(s *sheet, t train, y float32, saved bool) {
	s.times(t, graphite, 100, y+30, 21)
	note := "34 min  ·  Direct"
	if j.pending != nil && j.pending.train == t {
		note = "Updating…"
	}
	s.text(note, gray, 22, y+58, 252, 14, fyne.TextAlignLeading, false)
	s.block(0xe0e0e0, 22, y+87, 316, 1, 0)
	s.touch(t.at(0)+" to Kamakura", 0, y, 284, rowHeight, func() {
		j.selected, j.saveErr = &t, nil
		j.render()
	})
	fill, label := "none", "Save train"
	if saved {
		fill, label = "#0066cc", "Remove from saved"
	}
	s.star(297, y+30, fill)
	s.touch(label, 284, y+9, 68, 70, func() { j.toggle(t) })
}

// star draws the same outline for saved and unsaved departures.
func (s *sheet) star(x, y float32, fill string) {
	icon := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">
<path d="M12 2L15 9L22.5 9.6L16.8 14.6L18.6 22L12 18L5.4 22L7.2 14.6L1.5 9.6L9 9Z"
stroke="#0066cc" stroke-width="1.6" stroke-linejoin="round" fill="` + fill + `"/></svg>`
	s.add(canvas.NewImageFromResource(fyne.NewStaticResource("star"+fill+".svg", []byte(icon))), x, y, 25, 25)
}

// details shows intermediate times for the selected departure and its current bookmark state.
func (j *journey) details(t train) fyne.CanvasObject {
	s := &sheet{}
	s.text("‹  Back", onDark, 20, 26, 110, 17, fyne.TextAlignLeading, false)
	s.touch("Back", 0, 0, 130, 56, func() {
		j.selected = nil
		j.render()
	})
	s.text("Sat, 21 Mar", 0xcccccc, 190, 26, 150, 14, fyne.TextAlignTrailing, false)
	s.times(t, white, 180, 82, 34)
	s.text("Enoden Line  ·  34 min  ·  Direct", 0xcccccc, 0, 118, 360, 14, fyne.TextAlignCenter, false)
	s.photo()
	s.text("Key stops", white, 24, 354, 310, 21, fyne.TextAlignLeading, true)
	s.block(gray, 32, 400, 2, 192, 1)
	minutes := []int{0, 11, 19, 29, 34}
	for i, station := range []string{"Fujisawa", "Enoshima", "Kamakura-kokomae", "Hase", "Kamakura"} {
		y := float32(400 + 48*i)
		end := i == 0 || i == len(minutes)-1
		s.block(white, 28, y-5, 10, 10, 5)
		if !end {
			s.block(black, 30, y-3, 6, 6, 3)
		}
		s.text(station, white, 54, y, 213, 17, fyne.TextAlignLeading, end)
		s.text(t.at(minutes[i]), white, 262, y, 74, 17, fyne.TextAlignTrailing, end)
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
		s.text("Change failed. Try again.", white, 0, 622, 360, 14, fyne.TextAlignCenter, false)
	}
	s.block(blue, 67, 641, 226, 48, 24)
	s.text(label, white, 67, 665, 226, 17, fyne.TextAlignCenter, false)
	s.touch(label, 67, 641, 226, 48, func() { j.toggle(t) })
	return s.content(black)
}
