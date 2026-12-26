package faces

import (
	"context"
	"image"
	"math"
	"slices"
)

type Face struct {
	Box        Box
	Confidence float64
	Vector     []float32
}

func Clear(items []Face) {
	for i := range items {
		clear(items[i].Vector)
	}
	clear(items)
}

type Analyzer interface {
	Analyze(context.Context, image.Image) ([]Face, string, error)
	Close()
}

var canonical = [5]point{{38.2946, 51.6963}, {73.5318, 51.5014}, {56.0252, 71.7366}, {41.5493, 92.3655}, {70.7299, 92.2041}}

// Fit source -> SFace by least squares with a single scale and rotation.
// Invert the fit for sampling, with zero padding outside the original.
func align(src image.Image, marks [5]point) []float32 {
	if math.Hypot(marks[0].x-marks[1].x, marks[0].y-marks[1].y) < 6 {
		return nil
	}
	var p, q point
	for i, m := range marks {
		p.x += m.x / 5
		p.y += m.y / 5
		q.x += canonical[i].x / 5
		q.y += canonical[i].y / 5
	}
	var a, b, n float64
	for i, m := range marks {
		x, y := m.x-p.x, m.y-p.y
		u, v := canonical[i].x-q.x, canonical[i].y-q.y
		a += x*u + y*v
		b += x*v - y*u
		n += x*x + y*y
	}
	a /= n
	b /= n
	det := a*a + b*b
	if !finite(det) || det < 1e-10 {
		return nil
	}
	const edge = 112
	const plane = edge * edge
	rgb := make([]float32, 3*plane)
	for y := range edge {
		for x := range edge {
			u, v := float64(x)-q.x, float64(y)-q.y
			sx := p.x + (a*u+b*v)/det
			sy := p.y + (a*v-b*u)/det
			r, g, blue := bilinear(src, sx, sy)
			i := y*edge + x
			rgb[i], rgb[i+plane], rgb[i+2*plane] = r, g, blue
		}
	}
	return rgb
}

func bilinear(src image.Image, x, y float64) (float32, float32, float32) {
	// Match the 1/32-pixel interpolation table used by OpenCV warpAffine.
	x = math.Round(x*32) / 32
	y = math.Round(y*32) / 32
	ix, iy := int(math.Floor(x)), int(math.Floor(y))
	dx, dy := x-float64(ix), y-float64(iy)
	var red, green, blue float64
	for j, wy := range [2]float64{1 - dy, dy} {
		for i, wx := range [2]float64{1 - dx, dx} {
			pt := src.Bounds().Min.Add(image.Pt(ix+i, iy+j))
			if !pt.In(src.Bounds()) {
				continue
			}
			r, g, b, _ := src.At(pt.X, pt.Y).RGBA()
			red += float64(r>>8) * wx * wy
			green += float64(g>>8) * wx * wy
			blue += float64(b>>8) * wx * wy
		}
	}
	return float32(math.Round(red)), float32(math.Round(green)), float32(math.Round(blue))
}

func normalize(v []float32) bool {
	var sum float64
	for _, f := range v {
		sum += float64(f) * float64(f)
	}
	if !finite(sum) || sum < 1e-16 {
		return false
	}
	length := math.Sqrt(sum)
	for i, f := range v {
		v[i] = float32(float64(f) / length)
	}
	return true
}

func Cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return -1
	}
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	if !finite(dot) {
		return -1
	}
	return min(1, max(-1, dot))
}

func (e *Engine) Analyze(ctx context.Context, img image.Image) ([]Face, string, error) {
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	detections, err := e.detect(img)
	if err != nil {
		return nil, "", err
	}
	if len(detections) == 0 {
		return nil, "none", nil
	}
	var out []Face
	for _, d := range detections {
		if ctx.Err() != nil {
			Clear(out)
			return nil, "", ctx.Err()
		}
		if min(d.box.W*float64(img.Bounds().Dx()), d.box.H*float64(img.Bounds().Dy())) < 20 {
			continue
		}
		pixels := align(img, d.marks)
		if pixels == nil {
			continue
		}
		err = run(e.recognizer, pixels, 112, 112, 1, func(values [][]float32) error {
			vector := values[0]
			if len(vector) != 128 || !normalize(vector) {
				return ErrInference
			}
			out = append(out, Face{d.box, d.score, slices.Clone(vector)})
			return nil
		})
		if err != nil {
			Clear(out)
			return nil, "", err
		}
	}
	if len(out) == 0 {
		return nil, "low", nil
	}
	return out, "indexed", nil
}
