package route

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Waterkyuu/soroi"
)

// TestPeakIndex exercises negative full scale, quiet samples and uneven viewport buckets.
func TestPeakIndex(t *testing.T) {
	pcm := make([]byte, 5*bytesPerMS)
	for i, v := range []int16{-123, 2048, -32768, 0, 77} {
		binary.LittleEndian.PutUint16(pcm[(i+1)*bytesPerMS-2:], uint16(v))
	}
	peaks, err := analyze(context.Background(), pcm)
	if err != nil || !slices.Equal(peaks, []int{123, 2048, 32768, 0, 77}) {
		t.Fatal(peaks, err)
	}
	if got := reduce(peaks, 2); !slices.Equal(got, []int{2048, 32768}) {
		t.Fatal(got)
	}
	if got := reduce(peaks[1:4], 3); !slices.Equal(got, []int{2048, 32768, 0}) {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := analyze(ctx, pcm); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// readView runs a separate HTTP request for each editor viewport.
func readView(h http.Handler, params string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/waveform?"+params, nil))
	return w
}

// TestSharedAnalysis holds the first scan until the second viewport joins it.
func TestSharedAnalysis(t *testing.T) {
	client := soroi.NewClient(soroi.Options{StaleTime: time.Minute})
	defer client.Close()
	events, err := client.SubscribeEvents(soroi.EventOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	h := newHandler(client, func(ctx context.Context, pcm []byte) ([]int, error) {
		select {
		case <-gate:
			return analyze(ctx, pcm)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	responses := make(chan *httptest.ResponseRecorder, 2)
	go func() { responses <- readView(h, "bins=96") }()
	go func() { responses <- readView(h, "start=3500&end=6500&bins=320") }()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-events.Events():
			if e.Kind != soroi.EventLoadJoined {
				continue
			}
		case <-deadline:
			t.Fatal("detail and overview did not share work")
		}
		break
	}
	release()
	sizes := []int{}
	for range 2 {
		select {
		case w := <-responses:
			var v view
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
			sizes = append(sizes, len(v.Peaks))
		case <-deadline:
			t.Fatal("viewport did not complete")
		}
	}
	slices.Sort(sizes)
	if !slices.Equal(sizes, []int{96, 320}) {
		t.Fatal(sizes)
	}
	w := readView(h, "start=100&end=1100&bins=10")
	var v view
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	shared := v.Scans == 1 && v.Merged == 1
	if !shared || v.Hits != 1 {
		t.Fatalf("unexpected counters: %+v", v)
	}
}

// TestAudioRange checks that WAV playback and clip export use the source samples without computing peaks.
func TestAudioRange(t *testing.T) {
	c := soroi.NewClient(soroi.Options{})
	defer c.Close()
	h := newHandler(c, analyze)
	full := readView(h, "format=wav")
	clip := readView(h, "format=wav&start=1250&end=3000")
	if full.Code != 200 || full.Body.Len() != 44+24000*bytesPerMS {
		t.Fatal(full.Code, full.Body.Len())
	}
	if clip.Code != 200 || clip.Header().Get("Content-Type") != "audio/wav" {
		t.Fatal(clip.Code, clip.Header())
	}
	data := clip.Body.Bytes()
	if len(data) != 44+1750*bytesPerMS || int(binary.LittleEndian.Uint32(data[40:])) != len(data)-44 {
		t.Fatal(len(data))
	}
	if !slices.Equal(data[44:], full.Body.Bytes()[44+1250*bytesPerMS:44+3000*bytesPerMS]) {
		t.Fatal("export changed the selection")
	}
	if c.Stats().Loads != 0 {
		t.Fatal("playback started a peak scan")
	}
}

// TestInvalidView rejects empty, reversed or oversized windows before touching the cache.
func TestInvalidView(t *testing.T) {
	c := soroi.NewClient(soroi.Options{})
	defer c.Close()
	h := newHandler(c, analyze)
	for _, params := range []string{
		"start=-1", "start=3&end=3", "end=24001", "bins=0", "bins=1025", "bins=no",
		"format=wav&start=50&end=30", "format=mp3", "end=5&bins=6",
	} {
		if w := readView(h, params); w.Code != 400 {
			t.Errorf("%s gave HTTP %d", params, w.Code)
		}
	}
	if c.Stats().Loads != 0 {
		t.Fatal("invalid input started a scan")
	}
}

// TestScanFailure distinguishes a canceled HTTP caller from a failed analysis.
func TestScanFailure(t *testing.T) {
	c := soroi.NewClient(soroi.Options{})
	defer c.Close()
	h := newHandler(c, func(context.Context, []byte) ([]int, error) {
		return nil, errors.New("invalid audio")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/waveform", nil).WithContext(ctx))
	if w.Body.Len() != 0 || c.Stats().Loads != 0 {
		t.Fatal("canceled caller started work or received data")
	}
	if response := readView(h, "bins=128"); response.Code != http.StatusInternalServerError {
		t.Fatal(response.Code)
	}
}
