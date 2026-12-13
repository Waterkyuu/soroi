package route

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// render colors each point by how quickly the orbit z² + c escapes a radius of two.
func render(ctx context.Context, c complex128) ([]byte, error) {
	const (
		// width sets the horizontal resolution in pixels.
		width = 1080
		// height frames the image around the origin.
		height = 840
		// scale maps one pixel to a step on the complex plane.
		scale = 3.6 / width
	)
	img := image.NewRGBA(image.Rect(
		0,
		0,
		width,
		height,
	))
	palette := []color.RGBA{
		{R: 23, G: 20, B: 41, A: 255},
		{R: 41, G: 33, B: 77, A: 255},
		{R: 72, G: 52, B: 137, A: 255},
		{R: 120, G: 90, B: 219, A: 255},
		{R: 173, G: 152, B: 255, A: 255},
		{R: 245, G: 216, B: 252, A: 255},
		{R: 255, G: 173, B: 113, A: 255},
		{R: 249, G: 99, B: 84, A: 255},
	}
	for y := range height {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := range width {
			z := complex(float64(x-width/2)*scale, float64(height/2-y)*scale)
			n := 0
			for n < 128 && real(z)*real(z)+imag(z)*imag(z) <= 4 {
				z = z*z + c
				n++
			}
			img.SetRGBA(x, y, palette[n/2%len(palette)])
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode fractal: %w", err)
	}
	return buf.Bytes(), nil
}
