package route

import (
	"context"
	"encoding/binary"
	"slices"
)

// bytesPerMS covers 24 signed 16-bit mono samples in the bundled 24 kHz track.
const bytesPerMS = 48

// analyze scans raw PCM once and stores the largest absolute amplitude in each millisecond.
func analyze(ctx context.Context, pcm []byte) ([]int, error) {
	peaks := make([]int, len(pcm)/bytesPerMS)
	for i := range peaks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		block := pcm[i*bytesPerMS : (i+1)*bytesPerMS]
		for j := 0; j < len(block); j += 2 {
			// Widen before negating so the negative full-scale sample maps to 32768.
			bits := binary.LittleEndian.Uint16(block[j:])
			sample := int(int16(bits)) // #nosec G115 -- PCM stores a signed 16-bit two’s complement pattern.
			peaks[i] = max(peaks[i], sample, -sample)
		}
	}
	return peaks, nil
}

// reduce projects a read-only window onto the display without losing narrow transients.
func reduce(window []int, bins int) []int {
	result := make([]int, bins)
	for i := range bins {
		start, end := i*len(window)/bins, (i+1)*len(window)/bins
		result[i] = slices.Max(window[start:end])
	}
	return result
}
