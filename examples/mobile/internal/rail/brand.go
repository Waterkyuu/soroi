// Package rail provides the shared Kumo Rail artwork for the mobile examples.
package rail

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

// coast embeds the seafront so the header also works without a connection.
//
//go:embed kamakura.jpg
var coast []byte

// Coast is the panoramic image of the Enoden line.
var Coast = fyne.NewStaticResource("kamakura.jpg", coast)

// mark is the train symbol next to the application name.
const mark = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24">
<path fill="#1d1d1f" d="M3 6Q3 1 12 1T21 6V15Q21 18 17.5 19L21 23H18L16.2 21H7.8L6 23H3L6.5 19Q3 18 3 15Z"/>
<path fill="#fff" d="M5 6H11V12H5ZM13 6H19V12H13ZM9 3H15V4H9Z"/>
<circle cx="7" cy="15.5" r="1.3" fill="#fff"/><circle cx="17" cy="15.5" r="1.3" fill="#fff"/></svg>`

// Mark is the monochrome Kumo Rail logo on a transparent background.
var Mark = fyne.NewStaticResource("rail.svg", []byte(mark))
