package faces

import (
	"image"
	"testing"
)

func TestSuppression(t *testing.T) {
	b := Box{.1, .1, .25, .4}
	kept := suppress([]detection{{score: .84, box: b}, {score: .94, box: Box{.12, .11, .25, .4}}, {score: .88, box: Box{.7, .3, .1, .2}}})
	if len(kept) != 2 || kept[0].score != .94 || kept[1].score != .88 {
		t.Fatal("overlapping detections survived")
	}
}

func TestBlankFrames(t *testing.T) {
	e := testEngine(t)
	for _, size := range []image.Point{{X: 35, Y: 40}, {X: 800, Y: 470}, {X: 350, Y: 600}} {
		got, err := e.detect(image.NewRGBA(image.Rect(0, 0, size.X, size.Y)))
		if err != nil || len(got) != 0 {
			t.Fatal("expected no faces", err)
		}
	}
}
