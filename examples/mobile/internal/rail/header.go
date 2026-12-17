package rail

import (
	"image/color"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
)

// SideInset is the horizontal margin in phone layout points.
const SideInset = 20

// Scale compensates for the larger logical canvas in Fyne's desktop mobile preview.
func Scale() float32 {
	if runtime.GOOS != "ios" && runtime.GOOS != "android" && fyne.CurrentDevice().IsMobile() {
		return 1.55
	}
	return 1
}

// Header shows the route photo below the brand or a page-specific navigation control.
func Header(caption string, back fyne.CanvasObject) fyne.CanvasObject {
	scale := Scale()
	ink := color.NRGBA{R: 29, G: 29, B: 31, A: 255}
	side := SideInset * scale
	var leading fyne.CanvasObject
	if back == nil {
		mark := canvas.NewImageFromResource(Mark)
		mark.SetMinSize(fyne.NewSquareSize(24 * scale))
		title := canvas.NewText("Kumo Rail", ink)
		title.TextSize = 17 * scale
		title.TextStyle.Bold = true
		brand := container.New(layout.NewCustomPaddedHBoxLayout(4*scale), mark, title)
		leading = container.New(layout.NewCustomPaddedLayout(14*scale, 14*scale, side, 0), brand)
	} else {
		// Include the margins in the hit target so the entire left edge responds to a tap.
		label := canvas.NewText("‹  Back", color.NRGBA{G: 102, B: 204, A: 255})
		label.TextSize = 17 * scale
		target := canvas.NewRectangle(color.Transparent)
		target.SetMinSize(fyne.NewSize(120*scale, 52*scale))
		leading = container.NewStack(target, container.New(layout.NewCustomPaddedLayout(0, 0, side, 0), label), back)
	}
	label := canvas.NewText(caption, ink)
	label.TextSize = 14 * scale
	bar := container.NewHBox(leading, layout.NewSpacer(), label)
	nav := container.New(layout.NewCustomPaddedLayout(0, 0, 0, side), bar)
	coast := canvas.NewImageFromResource(Coast)
	coast.FillMode = canvas.ImageFillCover
	coast.SetMinSize(fyne.NewSize(1, 140*scale))
	return container.New(layout.NewCustomPaddedVBoxLayout(0), nav, coast)
}
