package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// TestPlaces checks the external request contract against a local service.
func TestPlaces(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
		failed bool
	}{
		{name: "match", status: 200, body: `{"results":[{"name":"Kamakura","admin1":"Kanagawa"}]}`, want: 1},
		{name: "empty", status: 200, body: `{}`},
		{name: "invalid", status: 200, body: `{`, failed: true},
		{name: "offline", status: 503, body: `{}`, failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if q.Get("name") != "kam & a" || q.Get("countryCode") != "JP" {
					t.Errorf("unexpected search %v", q)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			got, err := places(server.URL)(context.Background(), "kam & a")
			if (err != nil) != tc.failed || len(got) != tc.want {
				t.Fatalf("places = %v, error = %v", got, err)
			}
			if tc.want > 0 && (got[0].Name != "Kamakura" || got[0].Region != "Kanagawa") {
				t.Fatalf("incorrect destination %v", got)
			}
		})
	}
}

// TestTypeAhead exercises edits, a queued response, a canceled request and a cached revisit.
func TestTypeAhead(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	started := make(chan string, 4)
	canceled := make(chan struct{})
	lookup := func(ctx context.Context, term string) ([]place, error) {
		started <- term
		if term == "kama" {
			<-ctx.Done()
			close(canceled)
			return nil, ctx.Err()
		}
		return []place{{Name: term}}, nil
	}
	queued := make(chan func(), 8)
	p := newPicker(lookup, func(fn func()) { queued <- fn })
	defer p.client.Close()
	test.Type(p.input, "K")
	if p.active != nil {
		t.Fatal("one character started a search")
	}
	p.input.SetText("Kyoto")
	if <-started != "kyoto" {
		t.Fatal("unexpected normalized term")
	}
	late := <-queued
	p.input.SetText("Kama")
	if <-started != "kama" {
		t.Fatal("missing prefix request")
	}
	p.input.SetText("Kamakura")
	<-canceled
	if <-started != "kamakura" {
		t.Fatal("missing destination request")
	}
	(<-queued)()
	late()
	if len(p.matches) != 1 || p.matches[0].Name != "kamakura" {
		t.Fatalf("stale results %v", p.matches)
	}
	test.Tap(p.input.ActionItem.(*widget.Button))
	if p.active != nil || len(p.matches) != 0 {
		t.Fatal("clear retained results")
	}
	p.input.SetText("  KYOTO ")
	if len(p.matches) != 1 || p.matches[0].Name != "kyoto" || len(started) != 0 {
		t.Fatal("cached result was not available immediately")
	}
	p.choose(p.matches[0])
	if p.input.Text != "" || p.active != nil || p.selected.Name != "kyoto" {
		t.Fatal("selection did not finish the search")
	}
}

// TestCanceledDebounce verifies that a superseded term never reaches the service.
func TestCanceledDebounce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := debounce(time.Hour, func(context.Context, string) ([]place, error) {
		t.Fatal("canceled query reached the service")
		return nil, nil
	})(ctx, "kama")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
}

// TestSearchIconAlignment checks the leading icon against the entry's text line.
func TestSearchIconAlignment(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	for _, scale := range []float32{1, 1.55} {
		th := newSearchTheme(scale)
		a.Settings().SetTheme(th)
		field := widget.NewEntry()
		field.Icon = theme.SearchIcon()
		iconHeight := th.Size(theme.SizeNameInlineIcon)
		lineHeight := field.MinSize().Height - 2*th.Size(theme.SizeNameInnerPadding)
		if diff := iconHeight - lineHeight; diff < -1 || diff > 1 {
			t.Errorf("scale %g: icon height %g, line %g", scale, iconHeight, lineHeight)
		}
	}
}

// TestRetryAndSelect follows an interrupted lookup through the visible retry button and result row.
func TestRetryAndSelect(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("Search")
	defer w.Close()
	w.SetPadded(false)
	w.Resize(fyne.NewSize(390, 780))
	calls := 0
	queued := make(chan func(), 4)
	p := newPicker(func(_ context.Context, term string) ([]place, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("offline")
		}
		return []place{{Name: "Kamakura", Region: "Kanagawa"}}, nil
	}, func(fn func()) { queued <- fn })
	defer p.client.Close()
	w.SetContent(p.screen())
	w.Show()
	p.input.SetText("Kamakura")
	(<-queued)()
	if p.active.Snapshot().Err == nil {
		t.Fatal("missing search error")
	}
	hit := a.Driver().AbsolutePositionForObject(p.results).AddXY(points(100), points(70))
	test.TapCanvas(w.Canvas(), hit)
	(<-queued)()
	if len(p.matches) != 1 {
		t.Fatal("retry missed result")
	}
	test.TapCanvas(w.Canvas(), hit)
	if p.selected.Name != "Kamakura" || p.input.Text != "" {
		t.Fatal("destination was not selected")
	}
}
