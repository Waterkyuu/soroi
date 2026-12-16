// Command mobile displays an issued ticket through a failed station refresh.
package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

// main keeps the booking alive across navigation and confines view changes to Fyne's event thread.
func main() {
	a := app.NewWithID("org.soroi.rail")
	w := a.NewWindow("Kumo Rail")
	w.SetPadded(false)
	w.Resize(fyne.NewSize(390, 780))
	j := newJourney(demoFeed(1300 * time.Millisecond))
	defer j.client.Close()
	j.render = func() { w.SetContent(j.screen()) }
	j.render()
	a.Lifecycle().SetOnStarted(func() {
		go func() {
			for range j.query.Updates() {
				fyne.Do(j.render)
			}
		}()
	})
	w.ShowAndRun()
}
