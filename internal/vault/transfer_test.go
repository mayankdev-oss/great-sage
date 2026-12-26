package vault

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTransfer(t *testing.T) {
	v, _ := makeVault(t)
	src, dst := t.TempDir(), t.TempDir()
	ctx := context.Background()
	if err := os.Mkdir(filepath.Join(src, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 13))
	var p, j bytes.Buffer
	png.Encode(&p, img)
	jpeg.Encode(&j, img, nil)
	j.WriteString("preserve trailing bytes")
	fixtures := map[string][]byte{"it's.jpg": j.Bytes(), "nested/photo.png": p.Bytes(), "duplicate.png": p.Bytes()}
	for name, b := range fixtures {
		if err := os.WriteFile(filepath.Join(src, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(src, "malformed.png"), []byte("no"), 0600)
	os.WriteFile(filepath.Join(src, "unsupported.heic"), []byte("no"), 0600)
	if _, err := v.Import(ctx, v.root); err != ErrFolder {
		t.Fatal("self import")
	}
	report, err := v.Import(ctx, src)
	if err != nil || report != (Report{Verified: 2, Duplicates: 1, Skipped: 2}) {
		t.Fatal(report, err)
	}
	report, err = v.Import(ctx, src)
	if err != nil || report.Duplicates != 3 {
		t.Fatal(report, err)
	}
	root := v.root
	// Simulate interruption between object rename and the catalog transaction.
	for _, q := range []string{
		"INSERT INTO pending SELECT id,digest,bytes,format,path,relative,identity FROM sources JOIN objects ON object=id WHERE format='jpeg'",
		"DELETE FROM sources WHERE object IN (SELECT id FROM pending)",
		"DELETE FROM objects WHERE format='jpeg'",
	} {
		if err = v.db.exec(q); err != nil {
			t.Fatal(err)
		}
	}
	v.Lock()
	v, err = Unlock(root, testPass)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Lock()
	if r, err := v.Export(ctx, dst); err != nil || r.Verified != 3 {
		t.Fatal(r, err)
	}
	if _, err := v.Export(ctx, dst); err != ErrEmpty {
		t.Fatal("overwriting output")
	}
	for name, want := range fixtures {
		for _, dir := range []string{src, dst} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || !bytes.Equal(b, want) {
				t.Fatal("bytes changed", err)
			}
		}
	}
	ids, _ := v.db.query("SELECT id FROM objects")
	for _, row := range ids {
		os.Truncate(v.file(row[0]), 30)
	}
	empty := t.TempDir()
	if _, err := v.Export(ctx, empty); !errors.Is(err, ErrObject) {
		t.Fatal("corrupt export")
	}
	if files, _ := os.ReadDir(empty); len(files) != 0 {
		t.Fatal("partial file left behind")
	}
}
