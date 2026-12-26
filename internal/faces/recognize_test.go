package faces

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"os/exec"
	"testing"
)

func TestVectors(t *testing.T) {
	if normalize(nil) || normalize([]float32{0, 0}) || normalize([]float32{1, float32(math.NaN())}) {
		t.Fatal("invalid vector accepted")
	}
	a := []float32{3, 4}
	if !normalize(a) || Cosine(a, a) < .99999 || Cosine(a, []float32{1}) != -1 {
		t.Fatal("normalization")
	}
}

func TestOpenCVParity(t *testing.T) {
	if os.Getenv("FV_OPENCV_TEST") != "1" {
		t.Skip("optional OpenCV comparison")
	}
	e := testEngine(t)
	// Consume public test fixtures over a pipe. No images or vectors in Git.
	data, err := exec.Command("python", "../../scripts/opencv-reference.py").Output()
	if err != nil {
		t.Fatal("OpenCV fixture generator failed", err)
	}
	defer clear(data)
	var samples []struct {
		Name  string
		PNG   []byte
		Faces []struct {
			Detection []float64
			Vector    []float32
		}
	}
	if json.Unmarshal(data, &samples) != nil || len(samples) < 3 {
		t.Fatal("invalid reference output")
	}
	for _, sample := range samples {
		t.Run(sample.Name, func(t *testing.T) {
			img, err := png.Decode(bytes.NewReader(sample.PNG))
			if err != nil {
				t.Fatal(err)
			}
			boxes, err := e.detect(img)
			if err != nil {
				t.Fatal(err)
			}
			got, _, err := e.Analyze(context.Background(), img)
			if err != nil || len(got) != len(sample.Faces) || len(got) != len(boxes) || len(got) == 0 {
				t.Fatal("different counts", len(got), len(sample.Faces), err)
			}
			defer Clear(got)
			w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
			for _, f := range sample.Faces {
				d := f.Detection
				want := Box{d[0] / w, d[1] / h, d[2] / w, d[3] / h}
				best := 0
				for i, face := range got {
					if face.Box.overlap(want) > got[best].Box.overlap(want) {
						best = i
					}
				}
				overlap := got[best].Box.overlap(want)
				similarity := Cosine(got[best].Vector, f.Vector)
				maxError := 0.
				for j, m := range boxes[best].marks {
					maxError = max(maxError, math.Hypot(m.x-d[4+j*2], m.y-d[5+j*2]))
				}
				t.Logf("IoU %.5f, cosine %.5f, max landmark delta %.3f px", overlap, similarity, maxError)
				if overlap < .95 || similarity < .99 || maxError > 1 {
					t.Fatal("reference mismatch")
				}
			}
		})
	}
}
