package main

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Waterkyuu/soroi"
)

// picker owns the search field and its single active destination query on the UI thread.
type picker struct {
	// client belongs exclusively to this picker, so canceling a key cannot interrupt another screen.
	client *soroi.Client
	// load supplies matches for an uncached term.
	load lookup
	// dispatch returns asynchronous completions to the UI thread.
	dispatch func(func())
	// term is the normalized cache key of the current input.
	term string
	// active identifies the current search even if a previous term is typed again.
	active *soroi.QueryHandle[[]place]
	// matches contains the visible results for the current input.
	matches []place
	// selected retains the chosen destination until the next selection.
	selected place
	// input keeps keyboard focus while the result list changes.
	input *widget.Entry
	// results scrolls independently of the search field.
	results *container.Scroll
}

// newPicker bounds retention for the many short-lived prefixes a user may type.
func newPicker(load lookup, dispatch func(func())) *picker {
	p := &picker{
		client: soroi.NewClient(soroi.Options{
			StaleTime:  5 * time.Minute,
			GCTime:     10 * time.Minute,
			MaxEntries: 64,
			Timeout:    8 * time.Second,
		}),
		load:     load,
		dispatch: dispatch,
		input:    widget.NewEntry(),
		results:  container.NewVScroll(container.NewVBox()),
	}
	p.input.Icon = theme.SearchIcon()
	p.input.OnChanged = p.change
	clear := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { p.input.SetText("") })
	clear.Importance = widget.LowImportance
	clear.Hide()
	p.input.ActionItem = clear
	p.input.SetPlaceHolder("Search cities in Japan")
	p.draw()
	return p
}

// change replaces the subscription immediately, including when the input is cleared.
func (p *picker) change(value string) {
	term := strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		p.input.ActionItem.Hide()
	} else {
		p.input.ActionItem.Show()
	}
	if p.term == term {
		return
	}
	p.search(term)
}

// search starts a new query for an edit or a retry of the current term.
func (p *picker) search(term string) {
	if p.active != nil {
		p.active.Close()
		// Closing a subscription alone leaves the shared loader running.
		_ = p.client.Cancel(p.term)
		p.active = nil
	}
	p.term = term
	if utf8.RuneCountInString(term) < 2 {
		p.draw()
		return
	}
	query := soroi.Query(p.client, term, func(ctx context.Context) ([]place, error) {
		return p.load(ctx, term)
	})
	p.active = query
	p.draw()
	go func() {
		for state := range query.Updates() {
			if state.Fetching {
				continue
			}
			p.dispatch(func() {
				// A completed request can already be queued when the user edits again.
				if p.active == query {
					p.draw()
				}
			})
			return
		}
	}()
}

// choose keeps the selected place visible after clearing the search.
func (p *picker) choose(city place) {
	p.selected = city
	if p.term == "" {
		p.input.SetText("")
		p.draw()
		return
	}
	p.input.SetText("")
}
