package main

import "github.com/egoist/mygo/ui"

// The ribbon and diagrams are local vectors so the example works offline at any display scale.
var (
	ribbon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 32 34">
		<defs>
			<linearGradient id="ribbonFold" x2="1" y2="1">
				<stop stop-color="#7132F5"/><stop offset="1" stop-color="#5B1ECF"/>
			</linearGradient>
		</defs>
		<path fill="#5741D8" d="M4 14Q4 19 15 21T25 27Q32 17 19 14T7 8Z"/>
		<path fill="url(#ribbonFold)" d="M5 17C1 3 20 8 30 1C24 15 9 9 5 17M27 17C31 31 12 26 2 33C8 19 23 25 27 17"/>
	</svg>`))

	pagesArt = diagram(`
		<rect x="67" y="18" width="76" height="60" rx="8" fill="currentColor" opacity=".16"/>
		<rect x="57" y="28" width="76" height="60" rx="8" fill="currentColor" opacity=".32"/>
		<rect fill="#FFFFFF" x="47" y="38" width="76" height="60" rx="8"/>
		<path d="M47 53H123M57 45h1m5 0h1m5 0h1"/>
		<path stroke-width="5" d="M59 64h1m-1 11h1m-1 11h1"/>
		<path opacity=".55" stroke-width="3" d="M70 64h38M70 75h28M70 86h32"/>
		<circle cx="120" cy="87" r="15" fill="#7132F5" stroke="none"/>
		<path stroke="#FFFFFF" stroke-width="2.5" d="M113 87l5 5 9-10"/>`)

	refreshArt = diagram(`
		<circle cx="90" cy="58" r="44" fill="currentColor" opacity=".10"/>
		<path stroke-width="4" d="M47 59a43 43 0 0 1 75-30m-1-14 2 15-15 1
			M133 57a43 43 0 0 1-75 30m1 14-2-15 15-1"/>
		<path fill="#FFFFFF" d="M78 32h18l14 14v31q0 6-6 6H76q-6 0-6-6V38q0-6 8-6Z"/>
		<path d="M96 33v10q0 4 4 4h9"/>
		<path stroke-width="3" d="M81 62l6 6 12-13"/>`)

	mergeArt = diagram(`
		<path stroke-width="2.5" d="M46 24h11c25 0 12 34 37 34H46m0 34h11c25 0 12-34 37-34h23m-7-7 7 7-7 7"/>
		<g fill="#FFFFFF">
			<rect x="25" y="13" width="26" height="22" rx="5"/>
			<rect x="25" y="47" width="26" height="22" rx="5"/>
			<rect x="25" y="81" width="26" height="22" rx="5"/>
			<path d="M122 44v28a18 7 0 0 0 36 0V44Z"/>
		</g>
		<path d="M26 21h24M26 55h24M26 89h24M122 58a18 7 0 0 0 36 0"/>
		<ellipse cx="140" cy="44" rx="18" ry="7" fill="currentColor" fill-opacity=".24"/>
		<circle cx="90" cy="58" r="5" fill="currentColor"/>`)

	arrowRight = icon("M4 12h16m-7-7 7 7-7 7")
	arrowLeft  = icon("M20 12H4m7-7-7 7 7 7")
	database   = icon("M3 6a9 4 0 1 0 18 0 9 4 0 1 0-18 0v12a9 4 0 0 0 18 0V6M3 12a9 4 0 0 0 18 0")
)

// diagram shares the illustration scale and stroke geometry across the three examples.
func diagram(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 180 116" fill="none" stroke="currentColor"
		stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
		` + shapes + `</svg>`))
}

// icon gives the toolbar and actions a consistent stroke at small sizes.
func icon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
		stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}
