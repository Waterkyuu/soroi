package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	paper    = style.Hex("#FFFFFF")
	ink      = style.Hex("#101114")
	muted    = style.Hex("#686B82")
	line     = style.Hex("#DEDEE5")
	wash     = style.Hex("#9497A914")
	purple   = style.Hex("#7132F5")
	hover    = style.Hex("#5741D8")
	pressed  = style.Hex("#5B1ECF")
	lavender = style.Hex("#855BFB29")
	green    = style.Hex("#026B3F")
	mint     = style.Hex("#149E6129")

	title = style.Of(
		style.FontSize(36),
		style.LineHeight(1.22),
		style.LetterSpacing(-0.5),
		style.FontWeight(style.Bold),
	)
	subheading = style.Of(title, style.FontSize(28), style.LineHeight(1.29))
	feature    = style.Of(style.FontSize(22), style.LineHeight(1.2), style.FontWeight(style.Semibold))
	body       = style.Of(style.FontSize(16), style.LineHeight(1.38))
	caption    = style.Of(style.FontSize(14), style.LineHeight(1.5), style.TextColor(muted))
	small      = style.Of(style.FontSize(12), style.LineHeight(1.33), style.TextColor(muted))

	content    = style.Of(style.Width(style.Fill), style.MaxWidth(1200), style.PaddingX(24))
	horizontal = style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(16))
	row        = style.Of(horizontal, style.Height(60), style.PaddingX(24))
	panel      = style.Of(
		style.Background(paper),
		style.BorderColor(line),
		style.BorderWidth(1),
		style.Radius(9),
	)
	card = style.Of(
		panel,
		style.Grow(1),
		style.Width(0),
		style.Padding(24),
		style.Gap(8),
	)
	badge = style.Of(
		small,
		style.FontWeight(style.Semibold),
		style.AlignSelf(style.Start),
		style.Padding(4, 8),
		style.Radius(6),
	)
	info      = style.Of(badge, style.TextColor(pressed), style.Background(lavender))
	success   = style.Of(badge, style.TextColor(green), style.Background(mint))
	secondary = style.Of(
		caption,
		style.TextColor(ink),
		style.FontWeight(style.Medium),
		style.Radius(6),
		style.Height(36),
		style.PaddingX(12),
		style.BorderWidth(0),
		style.Background(paper),
		style.Hover(style.Background(wash)),
		style.Pressed(style.Background(lavender)),
	)
	primary = style.Of(
		body,
		style.FontWeight(style.Semibold),
		style.PaddingX(20),
		style.Height(44),
		style.Radius(9),
		style.BorderWidth(0),
		style.Background(purple),
		style.TextColor(paper),
		style.Hover(style.Background(hover)),
		style.Pressed(style.Background(pressed)),
	)
)

// desktopTheme keeps native controls and keyboard focus consistent with the light canvas.
func desktopTheme() *ui.Theme {
	theme := ui.LightTheme()
	theme.Text, theme.TextMuted = ink, muted
	theme.Accent, theme.AccentHover, theme.AccentPressed = purple, hover, pressed
	return theme
}
