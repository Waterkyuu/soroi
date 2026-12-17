package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Waterkyuu/soroi/examples/mobile/internal/rail"
)

// points expresses spacing in the same units as the native entry text.
func points(n float32) float32 { return n * theme.TextSize() / 17 }

// inset keeps the search field and headings aligned with the timetable.
func inset(o fyne.CanvasObject, top, bottom float32) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(points(top), points(bottom), points(20), points(20)), o)
}

// heading creates short fixed captions using Fyne's built-in font.
func heading(value string, size float32) *canvas.Text {
	t := canvas.NewText(value, theme.Color(theme.ColorNameForeground))
	t.TextSize = points(size)
	t.TextStyle.Bold = size >= 17
	return t
}

// screen keeps a stable native entry above an independently scrollable result list.
func (p *picker) screen() fyne.CanvasObject {
	mark := canvas.NewImageFromResource(rail.Mark)
	mark.SetMinSize(fyne.NewSquareSize(points(24)))
	brand := container.NewHBox(mark, heading("Kumo Rail", 17), layout.NewSpacer(), heading("Japan", 14))
	coast := canvas.NewImageFromResource(rail.Coast)
	coast.FillMode = canvas.ImageFillCover
	coast.SetMinSize(fyne.NewSize(1, points(140)))
	top := container.New(layout.NewCustomPaddedVBoxLayout(0),
		inset(brand, 14, 14), coast,
		inset(heading("Where to?", 34), 14, 12),
		inset(p.input, 0, 0),
	)
	source := heading("Places by Open-Meteo · GeoNames", 12)
	source.Alignment = fyne.TextAlignCenter
	source.Color = theme.Color(theme.ColorNamePlaceHolder)
	return container.NewBorder(top, inset(source, 6, 10), nil, nil, p.results)
}

// draw reads only the active query, including a fresh cached result on the first paint.
func (p *picker) draw() {
	list := container.New(layout.NewCustomPaddedVBoxLayout(0))
	p.matches = nil
	if p.active == nil {
		if p.selected.Name != "" {
			list.Add(inset(heading("Your destination", 17), 20, 4))
			list.Add(p.row(p.selected, true))
		}
		title := "Suggested destinations"
		if p.term != "" {
			title = "Enter at least two characters"
		}
		list.Add(inset(heading(title, 17), 20, 4))
		for _, city := range []place{
			{Name: "Tokyo", Region: "Tokyo"},
			{Name: "Kyoto", Region: "Kyoto"},
			{Name: "Osaka", Region: "Osaka"},
			{Name: "Sapporo", Region: "Hokkaido"},
		} {
			if city != p.selected {
				list.Add(p.row(city, false))
			}
		}
	} else {
		state := p.active.Snapshot()
		p.matches = state.Data
		switch {
		case state.Err != nil:
			list.Add(inset(heading("Couldn’t load places", 17), 20, 4))
			retry := widget.NewButton("Try again", func() {
				p.search(p.term)
			})
			list.Add(inset(retry, 8, 8))
		case state.Fetching:
			list.Add(inset(heading("Searching…", 17), 20, 4))
		case len(p.matches) == 0:
			list.Add(inset(heading("No places found", 17), 20, 4))
			list.Add(inset(heading("Try another city or a shorter name.", 14), 4, 4))
		default:
			list.Add(inset(heading("Search results", 17), 20, 4))
			for _, city := range p.matches {
				list.Add(p.row(city, city == p.selected))
			}
		}
	}
	p.results.Content = list
	p.results.ScrollToTop()
	p.results.Refresh()
}

// row presents the prefecture with its city and keeps the entire row tappable.
func (p *picker) row(city place, selected bool) fyne.CanvasObject {
	// pin distinguishes a location from a route or station.
	const pin = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">
<path fill="#0066cc" d="M12 1a8.5 8.5 0 0 1 8.5 8.5C20.5 15 12 23 12 23S3.5 15 3.5 9.5A8.5 8.5 0 0 1 12 1"/>
<circle cx="12" cy="9.5" r="3.5" fill="white"/></svg>`
	icon := canvas.NewImageFromResource(fyne.NewStaticResource("pin.svg", []byte(pin)))
	icon.SetMinSize(fyne.NewSquareSize(points(22)))
	badge := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	badge.CornerRadius = points(21)
	badge.SetMinSize(fyne.NewSquareSize(points(42)))
	leading := container.NewStack(badge, container.NewCenter(icon))
	name := widget.NewLabelWithStyle(city.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	name.Truncation = fyne.TextTruncateEllipsis
	description := "Japan"
	if city.Region != "" {
		description = city.Region + " · Japan"
	}
	region := heading(description, 14)
	region.Color = theme.Color(theme.ColorNamePlaceHolder)
	caption := container.New(layout.NewCustomPaddedLayout(0, points(9), points(10), 0), region)
	lines := container.New(layout.NewCustomPaddedVBoxLayout(-points(9)), name, caption)
	arrow := widget.NewIcon(theme.NavigateNextIcon())
	if selected {
		arrow.SetResource(theme.ConfirmIcon())
	}
	content := container.NewBorder(nil, nil, container.NewCenter(leading), container.NewCenter(arrow), lines)
	hit := widget.NewButton("", func() { p.choose(city) })
	hit.Importance = widget.LowImportance
	row := container.NewStack(inset(content, 6, 6), hit)
	return container.NewBorder(nil, inset(widget.NewSeparator(), 0, 0), nil, nil, row)
}
