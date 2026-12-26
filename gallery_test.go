package main

import (
	"context"
	"testing"
	"time"

	"github.com/mayankdev-oss/great-sage/internal/vault"
)

func TestGallerySessionBoundary(t *testing.T) {
	a := App{ctx: context.Background()}
	deny := func(session string) {
		t.Helper()
		if _, err := a.ListPhotos(session, vault.PhotoFilter{}, ""); err != vault.ErrLocked {
			t.Fatal("stale list", err)
		}
		for _, full := range []bool{true, false} {
			if result, err := a.ReadPhoto(session, "not-an-id", full); err != vault.ErrLocked || result.Data != "" {
				t.Fatal("stale image", err)
			}
		}
	}
	deny("")
	first := a.opened(&vault.Vault{}, "1")
	a.lock(false)
	deny(first.Session)
	second := a.opened(&vault.Vault{}, "1")
	if first.Session == second.Session {
		t.Fatal("session reused")
	}
	deny(first.Session)
	a.last = time.Now().Add(-4 * time.Minute)
	before := a.last
	_, done, err := a.galleryRead(second.Session)
	if err != nil {
		t.Fatal(err)
	}
	done()
	if !a.last.Equal(before) {
		t.Fatal("gallery traffic extended idle timeout")
	}
	a.lock(false)
}
