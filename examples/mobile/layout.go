package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/Waterkyuu/soroi/examples/mobile/internal/rail"
)

// button gives the full width of the action a single touch target.
type button struct {
	// BaseWidget provides Fyne's position, sizing and visibility behavior.
	widget.BaseWidget
	// pressed is the navigation or timetable action owned by the journey.
	pressed func()
	// label is also announced to assistive technologies.
	label string
}

// newButton binds a control to a journey action for the life of the window.
func newButton(pressed func()) *button {
	b := &button{pressed: pressed}
	b.ExtendBaseWidget(b)
	return b
}

// CreateRenderer leaves the background and caption to the surrounding screen layout.
func (b *button) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

// Tapped handles a single press anywhere inside the control.
func (b *button) Tapped(*fyne.PointEvent) { b.pressed() }

// AccessibilityLabel announces the action currently shown on the layout.
func (b *button) AccessibilityLabel() string { return b.label }

// AccessibilityRole identifies this touch target as a button to screen readers.
func (b *button) AccessibilityRole() fyne.AccessibleRole { return fyne.AccessibleRoleButton }

// sheet lays out a 360 by 504 point timetable below the route photo.
type sheet struct {
	// listHeight is nonzero for the scrolling list, whose content may extend below the screen.
	listHeight float32
	// zoom matches list rows to the outer viewport's type scale.
	zoom float32
	// items are ordered from the background up to the touch targets.
	items []fyne.CanvasObject
	// bounds are the original positions and sizes, independent of orientation changes.
	bounds []frame
}

// frame keeps one element's unscaled dimensions and typography.
type frame struct {
	// origin is the top left corner on the screen.
	origin fyne.Position
	// size is the unscaled area reserved for the element.
	size fyne.Size
	// detail scales the type size or corner radius with the sheet.
	detail float32
}

// add records the geometry once so repeated resizing never accumulates rounding errors.
func (s *sheet) add(obj fyne.CanvasObject, x, y, width, height float32) {
	box := frame{origin: fyne.NewPos(x, y), size: fyne.NewSize(width, height)}
	switch v := obj.(type) {
	case *canvas.Text:
		box.detail = v.TextSize
	case *canvas.Rectangle:
		box.detail = v.CornerRadius
	}
	s.items = append(s.items, obj)
	s.bounds = append(s.bounds, box)
}

// MinSize exposes the full list height to the scroll container.
func (s *sheet) MinSize([]fyne.CanvasObject) fyne.Size {
	if s.listHeight > 0 {
		return fyne.NewSize(1, s.listHeight*s.zoom)
	}
	return fyne.NewSize(180, 252)
}

// Layout fits the rows to the available height while keeping the header's side margins.
func (s *sheet) Layout(items []fyne.CanvasObject, size fyne.Size) {
	inset := rail.SideInset * rail.Scale()
	if size.Width <= 2*inset {
		return
	}
	stretch := (size.Width - 2*inset) / (360 - 2*rail.SideInset)
	scale := min(stretch, size.Height/504)
	if s.listHeight > 0 {
		scale = s.zoom
	}
	for i, obj := range items {
		b := s.bounds[i]
		switch v := obj.(type) {
		case *canvas.Text:
			v.TextSize = b.detail * scale
		case *canvas.Rectangle:
			v.CornerRadius = b.detail * scale
		case *container.Scroll:
			rows := v.Content.(*fyne.Container).Layout.(*sheet)
			rows.zoom = scale
		}
		x := inset + (b.origin.X-rail.SideInset)*stretch
		width := b.size.Width * stretch
		switch b.size.Width {
		case 360:
			x, width = 0, size.Width
		case b.size.Height:
			// Keep the stars and stop markers square on wider screens.
			x += (width - b.size.Width*scale) / 2
			width = b.size.Width * scale
		}
		obj.Move(fyne.NewPos(x, b.origin.Y*scale))
		obj.Resize(fyne.NewSize(width, b.size.Height*scale))
	}
}

// ink converts a design color into opaque canvas paint.
func ink(rgb uint32) color.RGBA {
	return color.RGBA{R: byte(rgb >> 16 & 0xff), G: byte(rgb >> 8 & 0xff), B: byte(rgb & 0xff), A: 255}
}

// block paints a solid rounded area of the screen.
func (s *sheet) block(rgb uint32, x, y, width, height, radius float32) {
	r := canvas.NewRectangle(ink(rgb))
	r.CornerRadius = radius
	s.add(r, x, y, width, height)
}

// text aligns one line by its vertical center on the layout.
func (s *sheet) text(value string, rgb uint32, x, mid, width, size float32, align fyne.TextAlign, bold bool) {
	t := canvas.NewText(value, ink(rgb))
	t.TextStyle.Bold = bold
	t.TextSize = size
	t.Alignment = align
	s.add(t, x, mid-t.TextSize, width, 2*t.TextSize)
}

// content keeps a single white canvas behind every screen, including the safe area.
func (s *sheet) content(header fyne.CanvasObject) fyne.CanvasObject {
	body := container.New(s, s.items...)
	return container.NewStack(canvas.NewRectangle(ink(white)), container.NewBorder(header, nil, nil, nil, body))
}
