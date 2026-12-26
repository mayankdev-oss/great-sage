package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/mayankdev-oss/great-sage/internal/vault"
)

type Opened struct {
	Photos  string
	Session string
}

func (a *App) opened(v *vault.Vault, count string) Opened {
	var seed [16]byte
	rand.Read(seed[:])
	a.review = reviewList{}
	a.generation = hex.EncodeToString(seed[:])
	a.session = v
	a.code = ""
	return Opened{count, a.generation}
}

// A late command from an old view must fail even after reopening the
// same vault. Passive thumbnail traffic is not owner activity.
func (a *App) galleryRead(session string) (context.Context, func(), error) {
	ctx, done, err := a.reserve(false)
	if err != nil {
		return nil, nil, err
	}
	if a.session == nil || session == "" || a.generation != session {
		done()
		return nil, nil, vault.ErrLocked
	}
	return ctx, done, nil
}

func (a *App) ListPhotos(session string, q vault.PhotoFilter, after string) (vault.PhotoPage, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return vault.PhotoPage{}, err
	}
	defer done()
	result, err := a.session.ListPhotos(ctx, q, after)
	if ctx.Err() != nil {
		return vault.PhotoPage{}, vault.ErrLocked
	}
	if err != nil {
		return vault.PhotoPage{}, publicError(err)
	}
	return result, nil
}

func (a *App) ReadPhoto(session, id string, full bool) (vault.DisplayImage, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return vault.DisplayImage{}, err
	}
	defer done()
	if full {
		a.review.full = ""
	}
	result, err := a.session.ReadPhoto(ctx, id, full)
	if ctx.Err() != nil {
		return vault.DisplayImage{}, vault.ErrLocked
	}
	if err != nil {
		return vault.DisplayImage{}, publicError(err)
	}
	if full {
		a.review.full = id
	}
	return result, nil
}
