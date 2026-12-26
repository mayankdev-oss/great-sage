package vault

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mayankdev-oss/great-sage/internal/faces"
)

func TestPrivateQuery(t *testing.T) {
	v, _, data := sampleVault(t)
	m := &mockAnalyzer{}
	v.rec.engine = m
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "external.png")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ReferenceFile(ctx, path); err != ErrConsent {
		t.Fatal("missing consent")
	}
	if _, err := v.SetFaceConsent(true); err != nil {
		t.Fatal(err)
	}
	if _, err := v.IndexNext(ctx); err != nil {
		t.Fatal(err)
	}
	ref, err := v.ReferenceFile(ctx, path)
	if err != nil || len(ref.Choices) != 1 {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(ref)
	if strings.Contains(string(wire), "Vector") || strings.Contains(string(wire), "external.png") {
		t.Fatal("private data in response")
	}
	q := PhotoFilter{Face: ref.Choices[0].Handle, IncludeUndated: true}
	page, err := v.ListPhotos(ctx, q, "")
	if err != nil || page.Total != 0 {
		t.Fatal("returned identical reference", err)
	}
	saved := v.rec.choices[q.Face].Vector
	m.state = "none"
	if _, err = v.ReferenceFile(ctx, path); err != ErrReference || saved[0] != 0 {
		t.Fatal("replacement retained old query")
	}
	if _, err = v.ListPhotos(ctx, q, ""); err != ErrQuery {
		t.Fatal("stale handle")
	}
}

func TestRankAndCorrect(t *testing.T) {
	v, _ := makeVault(t)
	ctx := context.Background()
	v.rec.engine = &mockAnalyzer{}
	if _, err := v.SetFaceConsent(true); err != nil {
		t.Fatal(err)
	}
	for i, day := range []string{"2020-05-01", "2020-05-02", "", "2020-05-03"} {
		id := strings.Repeat(string(rune('a'+i)), 32)
		if err := v.db.exec("INSERT INTO objects VALUES(?,?,'1','png')", id, id+id); err != nil {
			t.Fatal(err)
		}
		if err := v.db.saveMetadata(id, id+".png", metadata{day, 1}); err != nil {
			t.Fatal(err)
		}
		other := fixtureFace(1)
		best := fixtureFace(0)
		best.Box.X = .45
		score := []float32{.6, .95, .8, .1}[i]
		best.Vector[0] = score
		best.Vector[1] = float32(math.Sqrt(float64(1 - score*score)))
		if err := v.db.writeFaces(id, "indexed", []faces.Face{other, best}); err != nil {
			t.Fatal(err)
		}
	}
	v.rec.choices = map[string]faces.Face{"test": fixtureFace(0)}
	q := PhotoFilter{IncludeUndated: true, Face: "test"}
	check := func(want string) {
		t.Helper()
		p, err := v.ListPhotos(ctx, q, "")
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, item := range p.Items {
			got += item.ID[:1]
			if item.Match == nil || item.Match.X != .45 {
				t.Fatal("wrong highlighted face")
			}
		}
		if got != want {
			t.Fatal(got, want)
		}
	}
	check("bca")
	if err := v.WrongPerson("test", strings.Repeat("b", 32)); err != nil {
		t.Fatal(err)
	}
	check("ca")
	q.IncludeUndated = false
	q.From = "2020-05-01"
	q.To = q.From
	check("a")
	q.UndatedOnly = true
	check("c")
	if _, err := v.SetFaceConsent(false); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ListPhotos(ctx, q, ""); err != ErrConsent {
		t.Fatal("search survived opt-out")
	}
}

func TestRejectInvalidStoredVectors(t *testing.T) {
	v, _, _ := sampleVault(t)
	ctx := context.Background()
	v.rec.engine = &mockAnalyzer{}
	page, err := v.ListPhotos(ctx, PhotoFilter{IncludeUndated: true}, "")
	if err != nil || page.Total != 1 {
		t.Fatal(err)
	}
	for _, x := range []float32{2, 0, float32(math.NaN()), float32(math.Inf(1))} {
		if _, err := v.SetFaceConsent(true); err != nil {
			t.Fatal(err)
		}
		v.rec.choices = map[string]faces.Face{"test": fixtureFace(0)}
		bad := fixtureFace(0)
		bad.Vector[0] = x
		if err := v.db.writeFaces(page.Items[0].ID, "indexed", []faces.Face{bad}); err != nil {
			t.Fatal(err)
		}
		if _, err := v.ListPhotos(ctx, PhotoFilter{Face: "test", IncludeUndated: true}, ""); err != ErrCatalog {
			t.Fatal("invalid embedding accepted", err)
		}
		if _, err := v.SetFaceConsent(false); err != nil {
			t.Fatal(err)
		}
		v.rec.engine = &mockAnalyzer{}
	}
}
