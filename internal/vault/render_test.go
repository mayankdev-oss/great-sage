package vault

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderPhoto(t *testing.T) {
	ctx := context.Background()
	v, _ := makeVault(t)
	src := t.TempDir()
	for _, format := range []string{"jpeg", "png"} {
		b := galleryImage(format, "2020:06:01", 6)
		if err := os.WriteFile(filepath.Join(src, "test."+format), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := v.Import(ctx, src); err != nil || r.Verified != 2 {
		t.Fatal(r, err)
	}
	page, err := v.ListPhotos(ctx, PhotoFilter{}, "")
	if err != nil || len(page.Items) != 2 {
		t.Fatal(err, page)
	}
	for _, p := range page.Items {
		for _, full := range []bool{false, true} {
			result, err := v.ReadPhoto(ctx, p.ID, full)
			if err != nil {
				t.Fatal(err)
			}
			data, err := base64.StdEncoding.DecodeString(result.Data)
			if err != nil || bytes.Contains(data, []byte("2020:06:01")) {
				t.Fatal("unstripped EXIF")
			}
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 64 {
				t.Fatal("wrong orientation", err)
			}
			r, g, _, _ := img.At(2, 2).RGBA()
			if r > 10000 || g < 50000 {
				t.Fatal("rotation reversed")
			}
		}
	}
	id := page.Items[0].ID
	for _, bad := range []string{"../header.fv", strings.Repeat("a", 32), id + ".fv"} {
		if result, err := v.ReadPhoto(ctx, bad, true); err != ErrPhoto || result.Data != "" {
			t.Fatal("unauthorized id")
		}
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := v.ReadPhoto(cancelCtx, id, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.Truncate(v.file(id), 40); err != nil {
		t.Fatal(err)
	}
	if result, err := v.ReadPhoto(ctx, id, false); err != ErrObject || result.Data != "" {
		t.Fatal("damaged ciphertext exposed")
	}
	v.Lock()
	if _, err := v.ReadPhoto(ctx, id, true); err != ErrLocked {
		t.Fatal("read while locked")
	}
}

func TestPreviewDimensions(t *testing.T) {
	for _, b := range []image.Rectangle{image.Rect(0, 0, 1920, 1080), image.Rect(0, 0, 1, 4000), image.Rect(0, 0, 3, 2)} {
		thumb := thumbnail(image.NewRGBA(b))
		if max(thumb.Bounds().Dx(), thumb.Bounds().Dy()) > previewEdge || thumb.Bounds().Empty() {
			t.Fatal(thumb.Bounds())
		}
	}
}
