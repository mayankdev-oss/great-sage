package main

import (
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/mayankdev-oss/great-sage/internal/vault"
)

var errReview = errors.New("open the full photo before adding it to the slideshow")

// Session-only. No draft, approvals or ordering data goes into the vault.
type reviewList struct {
	ticket, layout string
	photos         []vault.Photo
	full           string
	custom         bool
}

func (r *reviewList) chronological() {
	sort.Slice(r.photos, func(i, j int) bool {
		a, b := r.photos[i], r.photos[j]
		if a.Day != b.Day {
			return a.Day != "" && (b.Day == "" || a.Day < b.Day)
		}
		x, y := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if x != y {
			return x < y
		}
		return a.ID < b.ID
	})
	r.custom = false
}

func (r *reviewList) edit(v *vault.Vault, action, id string) error {
	index := slices.IndexFunc(r.photos, func(p vault.Photo) bool { return p.ID == id })
	if action != "list" {
		r.ticket = ""
	}
	switch action {
	case "list":
	case "add":
		if id == "" || id != r.full || index >= 0 {
			return errReview
		}
		photo, err := v.ReviewInfo(id)
		if err != nil {
			return publicError(err)
		}
		r.photos = append(r.photos, photo)
		if !r.custom {
			r.chronological()
		}
	case "remove":
		if index < 0 {
			return errReview
		}
		r.photos = slices.Delete(r.photos, index, index+1)
		if len(r.photos) < 2 {
			r.custom = false
		}
	case "earlier", "later":
		target := index - 1
		if action == "later" {
			target = index + 1
		}
		if index < 0 || target < 0 || target >= len(r.photos) {
			return errReview
		}
		r.photos[index], r.photos[target] = r.photos[target], r.photos[index]
		r.custom = true
	case "sort":
		r.chronological()
	case "clear":
		*r = reviewList{}
	default:
		return errReview
	}
	return nil
}

// Only the most recent successful full-frame read is eligible. A search
// result, thumbnail or arbitrary list supplied by the page cannot add photos.
func (a *App) Review(session, action, id string) ([]vault.Photo, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return nil, err
	}
	defer done()
	if err = a.review.edit(a.session, action, id); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, vault.ErrLocked
	}
	return append([]vault.Photo{}, a.review.photos...), nil
}
