package vault

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// This test adapter substitutes disk topology only. The desktop entry point
// always calls differentDisks. All crypto, checks, writes and flushes are real.
func testDisks(string, string) error { return nil }

func sampleVault(t *testing.T) (*Vault, string, []byte) {
	t.Helper()
	v, code := makeVault(t)
	src := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(src, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"photo.png", "nested/copy.png"} {
		if err := os.WriteFile(filepath.Join(src, name), buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := v.Import(context.Background(), src); err != nil || r.Verified != 1 || r.Duplicates != 1 {
		t.Fatal(r, err)
	}
	return v, code, buf.Bytes()
}

func TestSnapshot(t *testing.T) {
	v, code, _ := sampleVault(t)
	root := t.TempDir()
	ctx := context.Background()
	if _, err := v.Backup(ctx, root, code); err != ErrDisk {
		t.Fatal("accepted same disk", err)
	}
	if _, err := v.backup(ctx, root, GenerateRecovery(), testDisks); err != ErrCredential {
		t.Fatal("wrong recovery", err)
	}
	if dirs, _ := os.ReadDir(root); len(dirs) != 0 {
		t.Fatal("wrote before preflight")
	}
	for range 2 {
		s, err := v.backup(ctx, root, code, testDisks)
		if err != nil || s.Photos != 1 {
			t.Fatal(s, err)
		}
		path := filepath.Join(root, s.Folder)
		if _, err = os.Stat(filepath.Join(path, completionFile)); err != nil {
			t.Fatal(err)
		}
		if _, err = Unlock(path, testPass); err == nil {
			t.Fatal("snapshot opened for writing")
		}
	}
	receipts, err := v.db.query("SELECT DISTINCT generation FROM backup_coverage")
	if err != nil || len(receipts) != 2 {
		t.Fatal("missing coverage", err)
	}
	if dirs, _ := os.ReadDir(root); len(dirs) != 2 {
		t.Fatal("overwrote snapshot")
	}
}

func TestFailedBackup(t *testing.T) {
	v, code, _ := sampleVault(t)
	ctx := context.Background()
	root := t.TempDir()
	checks := 0
	_, err := v.backup(ctx, root, code, func(string, string) error {
		checks++
		if checks > 1 {
			return ErrDisk
		}
		return nil
	})
	if err != ErrDisk {
		t.Fatal(err)
	}
	entries, err := v.db.inventory()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(v.file(entries[0].id), 27); err != nil {
		t.Fatal(err)
	}
	if _, err = v.backup(ctx, root, code, testDisks); !errors.Is(err, ErrObject) {
		t.Fatal(err)
	}
	if count, err := v.Count(); err != nil || count != "1" {
		t.Fatal("catalog not reopened", err)
	}
	dirs, _ := os.ReadDir(root)
	if len(dirs) != 2 {
		t.Fatal("missing test attempts")
	}
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(root, dir.Name(), completionFile)); !os.IsNotExist(err) {
			t.Fatal("marked incomplete copy as verified")
		}
	}
}
