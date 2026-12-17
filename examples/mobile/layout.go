package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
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

// sheet lays out a 360 by 720 point phone screen within the available safe area.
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
	return fyne.NewSize(180, 360)
}

// Layout centers the controls and lets the photograph span the whole window.
func (s *sheet) Layout(items []fyne.CanvasObject, size fyne.Size) {
	scale := min(size.Width/360, size.Height/720)
	left, top := (size.Width-360*scale)/2, (size.Height-720*scale)/2
	if s.listHeight > 0 {
		scale, left, top = s.zoom, 0, 0
	}
	for i, obj := range items {
		b := s.bounds[i]
		switch v := obj.(type) {
		case *canvas.Text:
			v.TextSize = b.detail * scale
		case *canvas.Rectangle:
			v.CornerRadius = b.detail * scale
		}
		if scroll, ok := obj.(*container.Scroll); ok {
			rows := scroll.Content.(*fyne.Container).Layout.(*sheet)
			rows.zoom = scale
		} else if b.size.Width == 360 {
			obj.Move(fyne.NewPos(0, top+b.origin.Y*scale))
			obj.Resize(fyne.NewSize(size.Width, b.size.Height*scale))
			continue
		}
		obj.Move(fyne.NewPos(left+b.origin.X*scale, top+b.origin.Y*scale))
		obj.Resize(fyne.NewSize(b.size.Width*scale, b.size.Height*scale))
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

// content extends the chosen background to the edges of the display.
func (s *sheet) content(background uint32) fyne.CanvasObject {
	return container.NewStack(canvas.NewRectangle(ink(background)), container.New(s, s.items...))
}
