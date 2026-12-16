package main

import (
	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"github.com/Waterkyuu/soroi"
)

const (
	// paper fills the gutters and the cutouts along the ticket edge.
	paper = 0xf1f3f7
	// navy carries the route and primary action.
	navy = 0x102442
	// muted distinguishes captions from departure details.
	muted = 0x536682
	// white keeps the QR quiet zone clear of the illustration.
	white = 0xffffff
)

// landscape is the original illustration on the trip overview.
//
//go:embed fuji.svg
var landscape []byte

// screen renders both views from the same snapshot. A refresh error can coexist with a usable ticket.
func (j *journey) screen() fyne.CanvasObject {
	state := j.query.Snapshot()
	s := &sheet{}
	if j.ticket && state.HasData {
		s.block(navy, 0, 0, 360, 324, 0)
		back := newButton(func() {
			j.ticket = false
			j.render()
		})
		back.label = "Back to trip"
		s.text("‹", white, 10, 32, 34, 36, fyne.TextAlignCenter, false)
		s.add(back, 0, 8, 52, 54)
		s.text("Boarding pass", white, 50, 35, 184, 20, fyne.TextAlignLeading, true)
		s.text(state.Data.reference, 0xc4d9f6, 219, 35, 116, 14, fyne.TextAlignTrailing, true)
	} else {
		s.add(canvas.NewImageFromResource(fyne.NewStaticResource("fuji.svg", landscape)), 0, 0, 360, 300)
		s.block(0xf74e3c, 22, 24, 23, 23, 12)
		s.block(0xffe9c9, 22, 36, 23, 2, 0)
		s.block(0xffe9c9, 23, 40, 21, 2, 0)
		s.text("Kumo Rail", navy, 52, 34, 165, 20, fyne.TextAlignLeading, true)
		s.text("Sat, 21 Mar", navy, 217, 35, 120, 14, fyne.TextAlignTrailing, true)
	}

	top := float32(248)
	if j.ticket {
		top = 72
	}
	s.block(0xdfe4ec, 16, top+3, 328, 614-top, 23)
	s.block(white, 16, top, 328, 614-top, 23)
	if !state.HasData {
		s.text("Tokyo to Kyoto", navy, 24, 362, 312, 25, fyne.TextAlignCenter, true)
		s.text("No ticket saved yet", muted, 24, 404, 312, 16, fyne.TextAlignCenter, false)
	} else {
		if j.ticket {
			qr := canvas.NewImageFromResource(fyne.NewStaticResource("pass.png", state.Data.code))
			qr.ScaleMode = canvas.ImageScalePixels
			s.add(qr, 78, 75, 204, 204)
		}
		s.details(state)
	}

	message, label, fg, bg := notice(state, j.ticket)
	s.block(bg, 32, 544, 296, 50, 13)
	s.block(fg, 46, 565, 8, 8, 4)
	s.text(message, fg, 64, 568, 258, 13, fyne.TextAlignLeading, true)
	fill := uint32(navy)
	if state.Fetching {
		s.add(widget.NewProgressBarInfinite(), 42, 590, 276, 3)
		fill = muted
	}
	s.block(fill, 16, 634, 328, 62, 19)
	s.text(label, white, 16, 664, 328, 17, fyne.TextAlignCenter, true)
	j.action.label = label
	s.add(j.action, 16, 634, 328, 62)
	return s.content()
}

// details keeps times, seat and platform in the same places as the rider opens the code.
func (s *sheet) details(state soroi.Snapshot[booking]) {
	y := float32(288)
	s.text("Nozomi 215", navy, 36, y, 168, 17, fyne.TextAlignLeading, true)
	s.block(0xe9f0fc, 231, y-14, 93, 28, 14)
	s.text("Reserved", 0x345f9d, 231, y-1, 93, 12, fyne.TextAlignCenter, true)
	s.text("Tokyo", muted, 36, 340, 108, 16, fyne.TextAlignLeading, false)
	s.text("Kyoto", muted, 216, 340, 108, 16, fyne.TextAlignTrailing, false)
	s.text("09:03", navy, 34, 376, 111, 32, fyne.TextAlignLeading, true)
	s.text("11:15", navy, 215, 376, 111, 32, fyne.TextAlignTrailing, true)
	s.text("2h 12m", muted, 131, 355, 98, 12, fyne.TextAlignCenter, false)
	s.block(0x90a6c0, 145, 378, 70, 2, 1)
	for _, x := range []float32{142, 210} {
		s.block(0x275699, x, 374, 10, 10, 5)
		s.block(white, x+2, 376, 6, 6, 3)
	}
	for x := float32(36); x < 320; x += 10 {
		s.block(0xcdd7e2, x, 427, 5, 1, 0)
	}
	s.block(paper, 5, 417, 22, 22, 11)
	s.block(paper, 333, 417, 22, 22, 11)
	pass := state.Data
	platform, accent := "Platform", uint32(navy)
	switch {
	case state.Err != nil || state.Fetching:
		platform, accent = "Last platform", 0x934312
	case pass.previous != "":
		accent = 0x1543b0
	}
	values := []string{pass.platform, "06", "12A"}
	for i, name := range []string{platform, "Car", "Seat"} {
		x := 29 + float32(i)*102
		if i > 0 {
			accent = navy
			s.block(0xe0e6ed, x-1, 464, 1, 45, 0)
		}
		s.text(name, muted, x, 469, 98, 13, fyne.TextAlignCenter, false)
		s.text(values[i], accent, x, 500, 98, 24, fyne.TextAlignCenter, true)
	}
}

// notice distinguishes a saved ticket from a confirmed platform, including during a retry.
func notice(state soroi.Snapshot[booking], ticket bool) (string, string, uint32, uint32) {
	switch {
	case !state.HasData && state.Fetching:
		return "Finding your booking", "Loading…", 0x305e97, 0xe9f1fc
	case !state.HasData:
		return "Unable to load ticket", "Try again", 0x944214, 0xffeed6
	case state.Fetching:
		return "Checking platform…", "Refreshing…", 0x305e97, 0xe9f1fc
	case state.Err != nil:
		action := "Show ticket"
		if ticket {
			action = "Retry connection"
		}
		return "Offline · Verify platform at station", action, 0x934312, 0xffeed6
	}
	label := "Show ticket"
	if ticket {
		label = "Back to trip"
	}
	if state.Data.previous != "" {
		return "Platform changed from " + state.Data.previous + " to " + state.Data.platform, label, 0x1543b0, 0xe5eeff
	}
	return "On time · Platform confirmed", label, 0x116454, 0xe1f5ec
}
