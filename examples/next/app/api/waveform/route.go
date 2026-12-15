package route

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/Waterkyuu/soroi"
)

// recording is an original mono PCM track with a canonical 44-byte WAV header.
//
//go:embed afterglow-v1.wav
var recording []byte

// serveWaveform shares the analysis cache for the lifetime of the Next.js Go process.
var serveWaveform = newHandler(soroi.NewClient(soroi.Options{StaleTime: time.Hour}), analyze)

// GET serves waveform views, playback and non-destructive WAV exports for the editor.
func GET(w http.ResponseWriter, r *http.Request) {
	serveWaveform(w, r)
}

// view combines a requested waveform with cumulative counters for this Go process.
type view struct {
	// Duration is the full track length in milliseconds.
	Duration int `json:"duration"`
	// Peaks contains one absolute amplitude per requested display bin.
	Peaks []int `json:"peaks"`
	// Scans counts successful full-track analyses.
	Scans uint64 `json:"scans"`
	// Hits counts views that reused a fresh analysis.
	Hits uint64 `json:"hits"`
	// Merged counts views that joined an in-flight scan.
	Merged uint64 `json:"merged"`
}

// newHandler binds the full-track loader independently of each request's display range.
func newHandler(client *soroi.Client, scan func(context.Context, []byte) ([]int, error)) http.HandlerFunc {
	pcm := recording[44:]
	duration := len(pcm) / bytesPerMS
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		number := func(key string, fallback int) int {
			if !q.Has(key) {
				return fallback
			}
			n, err := strconv.Atoi(q.Get(key))
			if err != nil {
				return -1
			}
			return n
		}
		start, end := number("start", 0), number("end", duration)
		outside := start < 0 || end > duration
		if outside || start >= end {
			http.Error(w, "invalid millisecond range", http.StatusBadRequest)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		switch q.Get("format") {
		case "wav":
			serveAudio(w, r, pcm[start*bytesPerMS:end*bytesPerMS])
			return
		case "":
		default:
			http.Error(w, "unsupported format", http.StatusBadRequest)
			return
		}
		bins := number("bins", min(512, end-start))
		if bins < 1 || bins > min(1024, end-start) {
			http.Error(w, "invalid bin count", http.StatusBadRequest)
			return
		}
		peaks, err := soroi.Fetch(
			r.Context(),
			client,
			"afterglow-v1",
			func(ctx context.Context) ([]int, error) { return scan(ctx, pcm) },
		)
		if err != nil {
			if r.Context().Err() == nil {
				http.Error(w, "analysis failed", http.StatusInternalServerError)
			}
			return
		}
		stats := client.Stats()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(view{
			Duration: duration,
			Peaks:    reduce(peaks[start:end], bins),
			Scans:    stats.LoadSuccesses,
			Hits:     stats.CacheHits,
			Merged:   stats.MergedRequests,
		})
	}
}

// serveAudio preserves the original samples and adjusts both WAV lengths for a trimmed clip.
func serveAudio(w http.ResponseWriter, r *http.Request, pcm []byte) {
	data := recording
	if len(pcm) != len(recording)-44 {
		data = make([]byte, 44+len(pcm))
		copy(data, recording[:44])
		copy(data[44:], pcm)
		size := uint32(len(pcm)) // #nosec G115 -- A clip is bounded by the 1,152,000-byte embedded PCM.
		binary.LittleEndian.PutUint32(data[4:], size+36)
		binary.LittleEndian.PutUint32(data[40:], size)
	}
	w.Header().Set("Content-Type", "audio/wav")
	http.ServeContent(
		w,
		r,
		"afterglow.wav",
		time.Time{},
		bytes.NewReader(data),
	)
}
