package route

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// TestFractalCache checks key isolation and expiry without waiting for a real minute.
func TestFractalCache(t *testing.T) {
	now := time.Unix(1, 0)
	client := soroi.NewClient(soroi.Options{
		StaleTime: time.Minute,
		Clock:     func() time.Time { return now },
	})
	defer client.Close()
	handler := newHandler(client)
	request := func(name string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, "/api/fractal?preset="+name, nil))
		return w
	}

	if w := request("unknown"); w.Code != http.StatusBadRequest || client.Stats().Loads != 0 {
		t.Fatal("invalid preset reached the renderer or did not return 400")
	}
	first := request("spiral")
	if _, err := png.Decode(bytes.NewReader(first.Body.Bytes())); err != nil {
		t.Fatal(err)
	}
	other := request("coral")
	if bytes.Equal(first.Body.Bytes(), other.Body.Bytes()) || other.Header().Get("X-Soroi-Loads") != "2" {
		t.Fatal("different presets must render independently")
	}
	repeat := request("spiral")
	if !bytes.Equal(first.Body.Bytes(), repeat.Body.Bytes()) || repeat.Header().Get("X-Soroi-Hits") != "1" {
		t.Fatal("expected the original cached PNG")
	}
	now = now.Add(time.Minute)
	if w := request("spiral"); w.Header().Get("X-Soroi-Loads") != "3" {
		t.Fatal("expected a new render at the freshness boundary")
	}
}

// TestCanceledRequest verifies that a disconnected caller cannot start a render.
func TestCanceledRequest(t *testing.T) {
	client := soroi.NewClient(soroi.Options{})
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/api/fractal?preset=spiral", nil)
	w := httptest.NewRecorder()
	newHandler(client)(w, r.WithContext(ctx))
	if client.Stats().Loads != 0 || w.Body.Len() != 0 {
		t.Fatal("canceled request started work or wrote a response")
	}
}
