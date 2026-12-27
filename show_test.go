package main

import (
	"context"
	"github.com/mayankdev-oss/great-sage/internal/vault"
	"testing"
	"time"
)

func showApp() (*App, string) {
	a := &App{ctx: context.Background(), screen: func(context.Context) (screenState, error) {
		return screenState{"Test", "layout", true}, nil
	}}
	s := a.opened(&vault.Vault{}, "3").Session
	return a, s
}

func TestShowApprovalAndDisplay(t *testing.T) {
	a, s := showApp()
	if _, err := a.PrepareShow(s); err != errShow {
		t.Fatal("empty show")
	}
	a.review.photos = []vault.Photo{{ID: "test"}}
	target, err := a.PrepareShow(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 31} {
		if _, err := a.StartShow(s, target.Ticket, n); err != errShow {
			t.Fatal("invalid speed")
		}
	}
	if _, err := a.Review(s, "sort", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.StartShow(s, target.Ticket, 5); err != errShow {
		t.Fatal("stale approval")
	}
	target, err = a.PrepareShow(s)
	if err != nil {
		t.Fatal(err)
	}
	a.screen = func(context.Context) (screenState, error) { return screenState{"Test", "changed", true}, nil }
	if frame, err := a.StartShow(s, target.Ticket, 5); err != vault.ErrLocked || frame.Image.Data != "" || a.session != nil {
		t.Fatal("screen change did not lock")
	}
}

func TestShowIsolation(t *testing.T) {
	a, s := showApp()
	now := time.Now()
	a.last = now.Add(-6 * time.Minute)
	p := &playback{started: now, stop: make(chan struct{}), ids: []string{"invalid"}, target: "layout"}
	a.play = p
	if a.expired(now) || !a.expired(now.Add(30*time.Minute)) {
		t.Fatal("active timeout")
	}
	if _, err := a.ReadPhoto(s, "invalid", true); err != vault.ErrLocked {
		t.Fatal("private read")
	}
	if _, err := a.Review(s, "list", ""); err != vault.ErrLocked {
		t.Fatal("private captions")
	}
	if _, err := a.FaceIndex(s, "status"); err != vault.ErrLocked {
		t.Fatal("face access")
	}
	if _, err := a.Transfer(true); err != vault.ErrLocked {
		t.Fatal("export allowed")
	}
	if _, err := a.Step("old", 1); err != vault.ErrLocked || a.session == nil {
		t.Fatal("stale command")
	}
	if err := a.PauseShow(s, true); err != nil || !a.expired(a.last.Add(5*time.Minute)) || a.expired(a.last.Add(4*time.Minute)) {
		t.Fatal("pause timeout")
	}
	if _, err := a.Step(s, -1); err != vault.ErrLocked || a.session != nil || a.play != nil {
		t.Fatal("failed decode did not lock")
	}
}

func TestShowWatchdog(t *testing.T) {
	a, _ := showApp()
	p := &playback{stop: make(chan struct{}), target: "unplugged"}
	a.play = p
	go a.watchShow(p)
	select {
	case <-time.After(3 * time.Second):
		t.Fatal("did not lock after monitor change")
	case <-p.stop:
	}
	a.ops.Lock()
	defer a.ops.Unlock()
	if a.play != nil || a.session != nil {
		t.Fatal("retained show")
	}
}
