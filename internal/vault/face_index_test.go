package vault

import (
	"context"
	"image"
	"testing"

	"github.com/mayankdev-oss/great-sage/internal/faces"
)

type mockAnalyzer struct {
	calls  int
	closed bool
	cancel context.CancelFunc
	state  string
}

func (m *mockAnalyzer) Close() { m.closed = true }
func (m *mockAnalyzer) Analyze(ctx context.Context, img image.Image) ([]faces.Face, string, error) {
	m.calls++
	if m.cancel != nil {
		m.cancel()
	}
	if m.state == "failed" {
		return nil, "", faces.ErrInference
	}
	if m.state != "" {
		return nil, m.state, nil
	}
	return []faces.Face{fixtureFace(0)}, "indexed", nil
}

func fixtureFace(axis int) faces.Face {
	v := make([]float32, 128)
	v[axis] = 1
	return faces.Face{Box: faces.Box{X: .1, Y: .2, W: .3, H: .4}, Confidence: .91, Vector: v}
}

func TestConsentCheckpointAndPurge(t *testing.T) {
	v, _, _ := sampleVault(t)
	analyzer := &mockAnalyzer{}
	v.rec.engine = analyzer
	ctx := context.Background()
	if _, err := v.IndexNext(ctx); err != ErrConsent || analyzer.calls != 0 {
		t.Fatal("processed before consent")
	}
	if status, err := v.SetFaceConsent(true); err != nil || !status.Enabled || status.Total != 1 {
		t.Fatal(status, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	analyzer.cancel = cancel
	if _, err := v.IndexNext(cancelled); err != context.Canceled {
		t.Fatal("late result")
	}
	if p, _ := v.FaceStatus(); p.Done != 0 {
		t.Fatal("cancel persisted")
	}
	analyzer.cancel = nil
	if p, err := v.IndexNext(ctx); err != nil || p.Done != 1 || p.Failed != 0 {
		t.Fatal(p, err)
	}
	if _, err := v.IndexNext(ctx); err != nil || analyzer.calls != 2 {
		t.Fatal("reindexed completed object")
	}
	root := v.root
	v.Lock()
	if !analyzer.closed {
		t.Fatal("session retained")
	}
	live, err := Unlock(root, testPass)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Lock()
	if p, err := live.FaceStatus(); err != nil || p.Done != 1 || !p.Enabled {
		t.Fatal(p, err)
	}
	if p, err := live.SetFaceConsent(false); err != nil || p.Enabled || p.Done != 0 {
		t.Fatal(p, err)
	}
	if rows, err := live.db.query("SELECT object FROM face_index"); err != nil || len(rows) != 0 {
		t.Fatal("retained vectors")
	}
	if n, err := live.Count(); err != nil || n != "1" {
		t.Fatal("opt-out lost originals")
	}
	if _, err := live.IndexNext(ctx); err != ErrConsent {
		t.Fatal("opt-out ignored")
	}
}

func TestFaceStatesAndRetry(t *testing.T) {
	v, _, _ := sampleVault(t)
	for _, state := range []string{"failed", "none", "low"} {
		m := &mockAnalyzer{state: state}
		v.rec.engine = m
		if _, err := v.SetFaceConsent(true); err != nil {
			t.Fatal(err)
		}
		p, err := v.IndexNext(context.Background())
		if err != nil || p.Done != 1 || p.Failed+p.NoFaces+p.LowQuality != 1 {
			t.Fatal(state, p, err)
		}
		if state == "failed" {
			if p, err = v.RetryFaces(); err != nil || p.Done != 0 {
				t.Fatal("retry failed")
			}
		}
		if _, err := v.SetFaceConsent(false); err != nil {
			t.Fatal(err)
		}
	}
}
