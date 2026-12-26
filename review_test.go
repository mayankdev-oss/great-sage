package main

import (
	"context"
	"github.com/mayankdev-oss/great-sage/internal/vault"
	"testing"
)

func TestReviewRequiresFullFrame(t *testing.T) {
	a := App{ctx: context.Background()}
	s := a.opened(&vault.Vault{}, "2").Session
	if items, err := a.Review(s, "list", ""); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
	if _, err := a.Review(s, "add", "arbitrary"); err != errReview {
		t.Fatal(err)
	}
	a.review.photos = []vault.Photo{{ID: "u"}, {ID: "b", Day: "2025-01-01"}, {ID: "a", Day: "2021-05-02"}}
	check := func(action, id, want string) {
		t.Helper()
		items, err := a.Review(s, action, id)
		got := ""
		for _, p := range items {
			got += p.ID
		}
		if err != nil || got != want {
			t.Fatal(got, err)
		}
		if len(items) > 0 {
			items[0].ID = "tampered"
		}
	}
	check("sort", "", "abu")
	check("earlier", "u", "aub")
	check("later", "a", "uab")
	check("remove", "a", "ub")
	if _, err := a.Review(s, "earlier", "u"); err == nil {
		t.Fatal("moved past start")
	}
	a.lock(false)
	if _, err := a.Review(s, "list", ""); err != vault.ErrLocked || len(a.review.photos) != 0 {
		t.Fatal("review survived lock")
	}
}
