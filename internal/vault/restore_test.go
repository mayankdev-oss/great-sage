package vault

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func snapshotFixture(t *testing.T) (string, string, []byte) {
	t.Helper()
	v, code, data := sampleVault(t)
	root := t.TempDir()
	result, err := v.backup(context.Background(), root, code, testDisks)
	if err != nil {
		t.Fatal(err)
	}
	v.Lock()
	return filepath.Join(root, result.Folder), code, data
}

func snapshotBytes(t *testing.T, path string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = sha256.Sum256(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRestore(t *testing.T) {
	src, code, original := snapshotFixture(t)
	before := snapshotBytes(t, src)
	dst := t.TempDir()
	ctx := context.Background()
	if _, err := Restore(ctx, src, src, code); err != ErrFolder {
		t.Fatal("overlap", err)
	}
	if _, err := Restore(ctx, src, dst, GenerateRecovery()); err != ErrCredential {
		t.Fatal("wrong secret", err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Restore(cancelCtx, src, dst, code); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation", err)
	}
	if files, _ := os.ReadDir(dst); len(files) != 0 {
		t.Fatal("preflight wrote files")
	}
	result, err := Restore(ctx, src, dst, code)
	if err != nil || result.Photos != 1 {
		t.Fatal(result, err)
	}
	if _, err = Restore(ctx, src, dst, code); err != ErrEmpty {
		t.Fatal("existing destination", err)
	}
	live, err := Unlock(dst, testPass)
	if err != nil {
		t.Fatal(err)
	}
	live.Lock()
	live, err = Recover(dst, code, testPass+" replacement")
	if err != nil {
		t.Fatal(err)
	}
	defer live.Lock()
	out := t.TempDir()
	if report, err := live.Export(ctx, out); err != nil || report.Verified != 2 {
		t.Fatal(report, err)
	}
	for _, name := range []string{"photo.png", "nested/copy.png"} {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil || !bytes.Equal(data, original) {
			t.Fatal("bad export", err)
		}
	}
	if !maps.Equal(before, snapshotBytes(t, src)) {
		t.Fatal("restore mutated snapshot")
	}
}

func TestRejectDamagedSnapshot(t *testing.T) {
	src, code, _ := snapshotFixture(t)
	objects, err := os.ReadDir(filepath.Join(src, "objects"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{completionFile, snapshotHeader, "catalog.db", filepath.Join("objects", objects[0].Name())} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(src, name)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)/2] ^= 1
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			dst := t.TempDir()
			if _, err = Restore(context.Background(), src, dst, code); err == nil {
				t.Fatal("damaged file accepted")
			}
			if _, err = os.Stat(filepath.Join(dst, "header.fv")); !os.IsNotExist(err) {
				t.Fatal("published partial restore")
			}
			data[len(data)/2] ^= 1
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
	if err = os.Remove(filepath.Join(src, completionFile)); err != nil {
		t.Fatal(err)
	}
	if _, err = Restore(context.Background(), src, t.TempDir(), code); err != ErrSnapshot {
		t.Fatal("missing marker", err)
	}
}
