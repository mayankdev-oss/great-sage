package vault

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// A larger local rehearsal using only generated images. Opt in explicitly
// because each stored file and exported copy gets flushed to disk.
func TestThousandFiles(t *testing.T) {
	if os.Getenv("FV_BATCH_TEST") != "1" {
		t.Skip("set FV_BATCH_TEST=1 for disk rehearsal")
	}
	v, code := makeVault(t)
	src, dst := t.TempDir(), t.TempDir()
	expected := map[string][]byte{}
	for i := range 1000 {
		name := filepath.Join(fmt.Sprintf("album %02d", i/50), fmt.Sprintf("photo %04d.png", i))
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		var b []byte
		if i < 980 {
			img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
			value := i % 900
			img.Set(0, 0, color.NRGBA{R: byte(value), G: byte(value >> 8), A: 255})
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
			b = buf.Bytes()
			expected[name] = b
		} else {
			if i >= 990 {
				path += ".heic"
			}
			b = []byte("invalid")
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	result, err := v.Import(ctx, src)
	if err != nil || result != (Report{Verified: 900, Duplicates: 80, Skipped: 20}) {
		t.Fatal(result, err)
	}
	root := v.root
	v.Lock()
	reopened, err := Unlock(root, testPass)
	if err != nil {
		t.Fatal(err)
	}
	backup := t.TempDir()
	snapshot, err := reopened.backup(ctx, backup, code, testDisks)
	reopened.Lock()
	if err != nil || snapshot.Photos != 900 {
		t.Fatal(snapshot, err)
	}
	t.Log("verified backup of 900 encrypted objects with simulated disk independence")
	restored := t.TempDir()
	receipt, err := Restore(ctx, filepath.Join(backup, snapshot.Folder), restored, code)
	if err != nil || receipt.Photos != 900 {
		t.Fatal(receipt, err)
	}
	recovered, err := Recover(restored, code, testPass+" after restore")
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Lock()
	result, err = recovered.Export(ctx, dst)
	if err != nil || result.Verified != len(expected) {
		t.Fatal(result, err)
	}
	for name, b := range expected {
		for _, dir := range []string{src, dst} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || !bytes.Equal(b, data) {
				t.Fatal("mismatch", name)
			}
		}
	}
	t.Log("900 unique images, 80 duplicate paths, 20 skips, 980 byte-identical exports after restore and passphrase reset")
}
