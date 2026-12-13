package main

import (
	"math"
	"strings"
)

// point locates one light relative to the center of the stage.
type point struct {
	// x is its horizontal position.
	x float64
	// y is its height above the center.
	y float64
	// z is its depth toward the viewer.
	z float64
}

// position gives a stable light ID a moving target in each formation.
func position(shape formation, id int, t float64) point {
	u := float64(id) / lightCount
	a := 2 * math.Pi * float64(id%200) / 200
	b := 2 * math.Pi * float64(id/200) / 50
	switch shape {
	case saturn:
		if id < 6000 {
			// Rotate a wire globe inside independently orbiting bands.
			lat := math.Pi * (float64(id/200)/29 - .5)
			r := .66 * math.Cos(lat)
			if id%2 == 0 {
				lat = a
				r = .66 * math.Cos(lat)
				a = b
			}
			return point{x: r * math.Cos(a+t), y: .66 * math.Sin(lat), z: r * math.Sin(a+t)}
		}
		r := 1.1 + .4*float64(id/200-30)/19
		return point{x: r * math.Cos(a+t), z: r * math.Sin(a+t)}
	case helix:
		angle := u*math.Pi*5 + t*2 + math.Pi*float64(id%2)
		r := .53 + .08*math.Sin(37*a)
		if id%40 < 4 {
			r *= math.Sin(21 * a)
		}
		return point{x: 3.2*u - 1.6, y: r * math.Cos(angle), z: r * math.Sin(angle)}
	case heart:
		r := (.84 + .10*math.Cos(b)) * (1 + .07*math.Sin(4*t))
		y := 13*math.Cos(a) - 5*math.Cos(2*a) - 2*math.Cos(3*a) - math.Cos(4*a)
		return point{x: r * math.Pow(math.Sin(a), 3), y: r * (y + 2) / 16, z: .24 * math.Sin(b)}
	default:
		r := 1.45 * math.Sqrt(u)
		angle := 3.4*r + t + float64(id%4)*math.Pi/2 + .07*math.Sin(53*a)
		return point{x: r * math.Cos(angle), y: .035 * math.Sin(39*a), z: r * math.Sin(angle)}
	}
}

// sky projects the lights into 2x4 Braille cells with a depth-dependent color ramp.
func (m *model) sky(width, height int) string {
	dots := make([]rune, width*height)
	depth := make([]float64, len(dots))
	bits := [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}
	t := float64(m.frame) / 24
	blend := min(1, float64(m.frame-m.changed)/24)
	blend = blend * blend * (3 - 2*blend)
	scale := math.Min(float64(width)/1.85, float64(height)*1.85)
	pitch := .33 + .12*math.Sin(.8*t)
	if m.report.shape == vortex {
		pitch += .34 * blend
	} else if m.previous == vortex {
		pitch += .34 * (1 - blend)
	}
	roll := .24 * math.Cos(.55*t)
	sinP, cosP := math.Sincos(pitch)
	sinR, cosR := math.Sincos(roll)
	for id := range m.report.synced {
		p := position(m.report.shape, id, t)
		if blend < 1 {
			from := position(m.previous, id, t)
			p.x = from.x + (p.x-from.x)*blend
			p.y = from.y + (p.y-from.y)*blend
			p.z = from.z + (p.z-from.z)*blend
		}
		y := p.y*cosP - p.z*sinP
		z := p.z*cosP + p.y*sinP
		k := scale / (1 - .10*z)
		col := width + int(k*(p.x*cosR-y*sinR))
		row := 2*height - int(k*(p.x*sinR+y*cosR))
		if col < 0 || col >= 2*width || row < 0 || row >= 4*height {
			continue
		}
		cell := row/4*width + col/2
		if dots[cell] == 0 || depth[cell] < z {
			depth[cell] = z
		}
		dots[cell] |= bits[row%4][col%2]
	}

	palette := [...]string{"54", "99", "141", "105", "75", "81", "87", "159", "195"}
	if m.report.offline {
		palette = [...]string{"94", "130", "166", "172", "208", "214", "220", "222", "230"}
	} else if m.report.shape == heart {
		palette = [...]string{"89", "125", "161", "198", "204", "205", "211", "217", "224"}
	}
	var out strings.Builder
	last := ""
	for i, dot := range dots {
		if i%width == 0 {
			if i > 0 {
				out.WriteByte('\n')
			}
			out.WriteString("  ")
		}
		if dot == 0 {
			out.WriteByte(' ')
			continue
		}
		shade := int(4 + 3*depth[i] + 1.6*math.Sin(float64(i%width)*.13+t*2))
		ink := palette[max(0, min(shade, len(palette)-1))]
		if ink != last {
			out.WriteString("\033[38;5;" + ink + "m")
			last = ink
		}
		out.WriteRune(0x2800 + dot)
	}
	out.WriteString("\033[0m")
	return out.String()
}
