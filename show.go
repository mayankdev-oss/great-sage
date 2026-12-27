package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/mayankdev-oss/great-sage/internal/vault"
)

var errScreen = errors.New("check the current display and confirm it again")
var errShow = errors.New("review the slideshow and confirm the display before playing")

type ShowTarget struct{ Ticket, Label string }
type ShowFrame struct {
	Image                  vault.DisplayImage
	Number, Total, Seconds int
}

// target, started and stop are immutable. paused is protected by mu.
// Only the serialized playback commands can touch the frame cursor.
type playback struct {
	target            string
	started           time.Time
	stop              chan struct{}
	paused            bool
	position, seconds int
	ids               []string
}

func (a *App) expired(now time.Time) bool {
	if p := a.play; p != nil {
		if now.Sub(p.started) >= 30*time.Minute {
			return true
		}
		if !p.paused {
			return false
		}
	}
	return now.Sub(a.last) >= 5*time.Minute
}

func (a *App) PrepareShow(session string) (ShowTarget, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return ShowTarget{}, err
	}
	defer done()
	a.review.ticket = ""
	if len(a.review.photos) == 0 {
		return ShowTarget{}, errShow
	}
	screen, err := a.screen(a.ctx)
	if err != nil || screen.layout == "" || ctx.Err() != nil {
		return ShowTarget{}, errScreen
	}
	var seed [16]byte
	rand.Read(seed[:])
	a.review.ticket = hex.EncodeToString(seed[:])
	a.review.layout = screen.layout
	return ShowTarget{a.review.ticket, screen.label}, nil
}

func (a *App) matches(p *playback) bool {
	s, err := a.screen(a.ctx)
	return err == nil && s.fullscreen && s.layout == p.target
}

func (a *App) watchShow(p *playback) {
	tick := time.NewTicker(350 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-a.ctx.Done():
			return
		case <-tick.C:
			if !a.matches(p) {
				a.lockShow(true, p)
				return
			}
		}
	}
}

// The frontend has already unmounted the private workspace and gone
// fullscreen. The ticket binds this confirmation to the reviewed order
// and Windows display layout. No IDs can be supplied at playback time.
func (a *App) StartShow(session, ticket string, seconds int) (ShowFrame, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return ShowFrame{}, err
	}
	r := &a.review
	if ticket == "" || ticket != r.ticket || len(r.photos) == 0 || seconds < 2 || seconds > 30 {
		done()
		return ShowFrame{}, errShow
	}
	p := &playback{target: r.layout, seconds: seconds, stop: make(chan struct{}), started: time.Now()}
	for _, item := range r.photos {
		p.ids = append(p.ids, item.ID)
	}
	a.session.ClearReference()
	a.review = reviewList{}
	a.mu.Lock()
	if ctx.Err() != nil {
		a.mu.Unlock()
		done()
		return ShowFrame{}, vault.ErrLocked
	}
	a.play = p
	a.mu.Unlock()
	go a.watchShow(p)
	return a.readSlide(ctx, done, p)
}

func (a *App) showCommand(session string) (context.Context, func(), *playback, error) {
	ctx, done, err := a.reserveMode(false, true)
	if err != nil {
		return nil, nil, nil, err
	}
	if session == "" || a.generation != session || a.session == nil {
		done()
		return nil, nil, nil, vault.ErrLocked
	}
	return ctx, done, a.play, nil
}

func (a *App) Step(session string, direction int) (ShowFrame, error) {
	ctx, done, p, err := a.showCommand(session)
	if err != nil {
		return ShowFrame{}, err
	}
	if direction != 1 && direction != -1 {
		done()
		a.lockShow(true, p)
		return ShowFrame{}, errShow
	}
	p.position = max(0, p.position+direction)
	return a.readSlide(ctx, done, p)
}

func (a *App) readSlide(ctx context.Context, done func(), p *playback) (ShowFrame, error) {
	// Release ops before the lock path disposes the session. Never return
	// the previous slide, a placeholder or metadata on an error.
	var frame ShowFrame
	defer func() {
		done()
		if frame.Number == 0 {
			a.lockShow(true, p)
		}
	}()
	if p.position >= len(p.ids) || !a.matches(p) {
		return ShowFrame{}, vault.ErrLocked
	}
	img, err := a.session.ReadPhoto(ctx, p.ids[p.position], true)
	if err != nil || !a.matches(p) || time.Since(p.started) >= 30*time.Minute || ctx.Err() != nil {
		return ShowFrame{}, vault.ErrLocked
	}
	frame = ShowFrame{img, p.position + 1, len(p.ids), p.seconds}
	return frame, nil
}

func (a *App) PauseShow(session string, paused bool) error {
	ctx, done, p, err := a.showCommand(session)
	if err != nil {
		return err
	}
	defer done()
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return vault.ErrLocked
	}
	p.paused = paused
	a.last = time.Now()
	return nil
}
