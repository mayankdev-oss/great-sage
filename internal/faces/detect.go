package faces

import (
	"image"
	"math"
	"sort"

	"golang.org/x/image/draw"
)

const detectorEdge = 640
const minConfidence = .8
const maxFaces = 64

// Box uses fractions of the oriented photo, independent of preview size.
type Box struct{ X, Y, W, H float64 }
type point struct{ x, y float64 }
type detection struct {
	box   Box
	marks [5]point // original, oriented pixels
	score float64
}

func finite(x float64) bool   { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func clamp(x float64) float64 { return min(1, max(0, x)) }

func (a Box) overlap(b Box) float64 {
	w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h / (a.W*a.H + b.W*b.H - w*h)
}

// Resize once without stretching. The dynamic detector accepts any
// multiple of 32. Padding occupies only the bottom and right edges.
func (e *Engine) detect(src image.Image) ([]detection, error) {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, ErrInference
	}
	scale := min(1., detectorEdge/float64(max(width, height)))
	w, h := max(1, int(math.Round(float64(width)*scale))), max(1, int(math.Round(float64(height)*scale)))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	defer clear(img.Pix)
	draw.ApproxBiLinear.Scale(img, img.Bounds(), src, bounds, draw.Src, nil)
	pw, ph := (w+31)&^31, (h+31)&^31
	plane := pw * ph
	data := make([]float32, 3*plane)
	for y := range h {
		for x := range w {
			i, j := y*pw+x, y*img.Stride+x*4
			data[i], data[i+plane], data[i+2*plane] = float32(img.Pix[j+2]), float32(img.Pix[j+1]), float32(img.Pix[j])
		}
	}
	var candidates []detection
	err := run(e.detector, data, pw, ph, 12, func(out [][]float32) error {
		for level, stride := range []int{8, 16, 32} {
			cols := pw / stride
			count := cols * (ph / stride)
			cls, obj, rect, marks := out[level], out[level+3], out[level+6], out[level+9]
			if len(cls) != count || len(obj) != count || len(rect) != count*4 || len(marks) != count*10 {
				return ErrInference
			}
			for i := range count {
				score := math.Sqrt(clamp(float64(cls[i])) * clamp(float64(obj[i])))
				if !finite(score) || score < minConfidence {
					continue
				}
				x, y, s := float64(i%cols), float64(i/cols), float64(stride)
				box := rect[i*4:]
				cx, cy := (x+float64(box[0]))*s, (y+float64(box[1]))*s
				bw, bh := math.Exp(float64(box[2]))*s, math.Exp(float64(box[3]))*s
				if !finite(cx+cy+bw+bh) || cx < 0 || cy < 0 || cx >= float64(w) || cy >= float64(h) {
					continue
				}
				x0, y0 := clamp((cx-bw/2)/float64(w)), clamp((cy-bh/2)/float64(h))
				x1, y1 := clamp((cx+bw/2)/float64(w)), clamp((cy+bh/2)/float64(h))
				if x1 <= x0 || y1 <= y0 {
					continue
				}
				d := detection{box: Box{x0, y0, x1 - x0, y1 - y0}, score: score}
				valid := true
				for j := range d.marks {
					u := (x + float64(marks[i*10+j*2])) * s / float64(w)
					v := (y + float64(marks[i*10+j*2+1])) * s / float64(h)
					if !finite(u+v) || u < 0 || v < 0 || u > 1 || v > 1 {
						valid = false
						break
					}
					d.marks[j] = point{u * float64(width), v * float64(height)}
				}
				if valid {
					candidates = append(candidates, d)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return suppress(candidates), nil
}

func suppress(candidates []detection) []detection {
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	var kept []detection
outer:
	for _, d := range candidates {
		for _, other := range kept {
			if d.box.overlap(other.box) > .3 {
				continue outer
			}
		}
		kept = append(kept, d)
		if len(kept) == maxFaces {
			break
		}
	}
	return kept
}
