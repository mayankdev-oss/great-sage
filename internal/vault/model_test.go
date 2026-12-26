package vault

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mayankdev-oss/great-sage/internal/faces"
)

// Opt-in test on synthetic variants of a single publicly distributed
// fixture. This checks retrieval mechanics, not different-person accuracy.
func TestOfflinePersonSearch(t *testing.T) {
	if os.Getenv("FV_OPENCV_TEST") != "1" || os.Getenv("FV_FACE_TEST") != "1" {
		t.Skip("optional packaged models")
	}
	fixtures, err := exec.Command("python", "../../scripts/opencv-reference.py").Output()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(fixtures)
	var samples []struct {
		Name string
		PNG  []byte
	}
	if json.Unmarshal(fixtures, &samples) != nil || len(samples) != 3 {
		t.Fatal("reference data")
	}
	v, code := makeVault(t)
	src := t.TempDir()
	ctx := context.Background()
	for _, s := range samples {
		if err = os.WriteFile(filepath.Join(src, s.Name+".png"), s.PNG, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := v.Import(ctx, src); err != nil || r.Verified != 3 {
		t.Fatal(r, err)
	}
	dir, err := filepath.Abs("../../native")
	if err != nil {
		t.Fatal(err)
	}
	v.rec.engine, err = faces.OpenDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.SetFaceConsent(true); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		progress, err := v.IndexNext(ctx)
		if err != nil || progress.Done != i || progress.Failed != 0 {
			t.Fatal(progress, err)
		}
	}
	ref, err := v.ReferenceFile(ctx, filepath.Join(src, "group.png"))
	if err != nil || len(ref.Choices) != 2 {
		t.Fatal("group choices", err)
	}
	q := PhotoFilter{Face: ref.Choices[0].Handle, IncludeUndated: true}
	p, err := v.ListPhotos(ctx, q, "")
	if err != nil || p.Total != 2 {
		t.Fatal("expected portrait and dim", p, err)
	}
	if err = v.WrongPerson(q.Face, p.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	p, err = v.ListPhotos(ctx, q, "")
	if err != nil || p.Total != 1 {
		t.Fatal("rejection", err)
	}
	next, err := v.ReferencePhoto(ctx, p.Items[0].ID)
	if err != nil || len(next.Choices) != 1 {
		t.Fatal("vault query", err)
	}
	q.Face = next.Choices[0].Handle
	p, err = v.ListPhotos(ctx, q, "")
	if err != nil || p.Total != 2 {
		t.Fatal("new query", err, p)
	}
	backup := t.TempDir()
	snapshot, err := v.backup(ctx, backup, code, testDisks)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.SetFaceConsent(false); err != nil {
		t.Fatal(err)
	}
	restored := t.TempDir()
	if _, err = Restore(ctx, filepath.Join(backup, snapshot.Folder), restored, code); err != nil {
		t.Fatal(err)
	}
	other, err := Unlock(restored, testPass)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Lock()
	if progress, err := other.FaceStatus(); err != nil || progress.Done != 3 {
		t.Fatal("snapshot did not retain its index", progress, err)
	}
	if _, err = other.SetFaceConsent(false); err != nil {
		t.Fatal(err)
	}
	if report, err := other.Export(ctx, t.TempDir()); err != nil || report.Verified != 3 {
		t.Fatal("opt-out export", err)
	}
}
