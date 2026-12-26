package vault

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mayankdev-oss/great-sage/internal/faces"
)

const galleryPageSize = 24

var ErrFilter = errors.New("choose a valid capture date range")
var ErrPhoto = errors.New("photo unavailable in this vault")

type PhotoFilter struct {
	Face                        string
	From, To                    string
	IncludeUndated, UndatedOnly bool
}

type Photo struct {
	ID, Name, Day string
	Match         *faces.Box
}

type PhotoPage struct {
	Items     []Photo
	Next      string
	Total     int
	Preparing bool
}

func (q PhotoFilter) validate() error {
	for _, s := range []string{q.From, q.To} {
		if s == "" {
			continue
		}
		t, err := time.Parse(time.DateOnly, s)
		if err != nil || t.Year() == 0 {
			return ErrFilter
		}
	}
	if q.To != "" && q.From > q.To {
		return ErrFilter
	}
	return nil
}

// All input is authenticated before any bytes are handed to an image parser.
func (v *Vault) original(ctx context.Context, o object) ([]byte, error) {
	if v.db == 0 {
		return nil, ErrLocked
	}
	if !hexID(o.id, 32) || o.size <= 0 || o.size > 256<<20 {
		return nil, ErrPhoto
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b := bytes.NewBuffer(make([]byte, 0, o.size))
	if err := v.read(ctx, v.file(o.id), o, b); err != nil {
		clear(b.Bytes())
		return nil, err
	}
	return b.Bytes(), nil
}

// Upgrade older vaults and recovered journal entries in small batches.
// Only the encrypted object is needed. Original folders can be offline.
func (v *Vault) prepareGallery(ctx context.Context) (bool, error) {
	rows, err := v.db.query(`SELECT o.id,o.format,o.digest,o.bytes,
 (SELECT min(relative) FROM sources WHERE object=o.id)
 FROM objects o LEFT JOIN photo_info p ON o.id=p.object
 WHERE p.object IS NULL ORDER BY o.id LIMIT 17`)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	err = v.db.transaction(func() error {
		for _, r := range rows[:min(16, len(rows))] {
			n, err := strconv.ParseInt(r[3], 10, 64)
			if err != nil || r[4] == "" {
				return ErrCatalog
			}
			data, err := v.original(ctx, object{r[0], r[1], r[2], n})
			if errors.Is(err, ErrObject) {
				// One damaged legacy object must not prevent browsing other photos.
				// Never cache a date or display image from unauthenticated bytes.
				if err = v.db.exec("INSERT INTO photo_info VALUES(?,?,'','unavailable',1)", r[0], filepath.Base(r[4])); err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			m := readMetadata(bytes.NewReader(data), r[1])
			clear(data)
			if err = ctx.Err(); err != nil {
				return err
			}
			if err = v.db.saveMetadata(r[0], r[4], m); err != nil {
				return err
			}
		}
		return nil
	})
	return len(rows) > 16, err
}

func (v *Vault) ListPhotos(ctx context.Context, q PhotoFilter, after string) (PhotoPage, error) {
	page := PhotoPage{Items: []Photo{}}
	if v.db == 0 {
		return page, ErrLocked
	}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	if err := q.validate(); err != nil {
		return page, err
	}
	if after != "" && !hexID(after, 32) {
		return page, ErrPhoto
	}
	more, err := v.prepareGallery(ctx)
	if err != nil || more {
		page.Preparing = more
		return page, err
	}

	where := "day<>'' AND (?1='' OR day>=?1) AND (?2='' OR day<=?2)"
	args := []string{q.From, q.To}
	if q.UndatedOnly {
		where = "day=''"
		args = nil
	} else if q.IncludeUndated {
		where = "(" + where + " OR day='')"
	}
	if q.Face != "" {
		return v.ranked(ctx, q, after, where, args)
	}
	count, err := v.db.query("SELECT count(*) FROM photo_info WHERE "+where, args...)
	if err != nil {
		return page, err
	}
	page.Total, err = strconv.Atoi(count[0][0])
	if err != nil {
		return page, ErrCatalog
	}

	// Resolve the cursor within the same filter. The client never supplies
	// a path, sort key, arbitrary offset or unbounded page size.
	if after != "" {
		cursor, err := v.db.query("SELECT day,name FROM photo_info WHERE "+where+" AND object=?", append(args, after)...)
		if err != nil {
			return page, err
		}
		if len(cursor) != 1 {
			return page, ErrPhoto
		}
		day, name := cursor[0][0], cursor[0][1]
		where += " AND (day<? OR (day=? AND (name COLLATE NOCASE,object)>(?,?)))"
		args = append(args, day, day, name, after)
	}
	rows, err := v.db.query("SELECT object,name,day FROM photo_info WHERE "+where+
		" ORDER BY day DESC,name COLLATE NOCASE,object LIMIT "+strconv.Itoa(galleryPageSize+1), args...)
	if err != nil {
		return page, err
	}
	for _, r := range rows[:min(galleryPageSize, len(rows))] {
		page.Items = append(page.Items, Photo{ID: r[0], Name: r[1], Day: r[2]})
	}
	if len(rows) > galleryPageSize {
		page.Next = page.Items[galleryPageSize-1].ID
	}
	return page, ctx.Err()
}

// ReviewInfo resolves private captions from the catalog. Face matches and
// paths are never part of a playback frame.
func (v *Vault) ReviewInfo(id string) (Photo, error) {
	if v.db == 0 {
		return Photo{}, ErrLocked
	}
	if !hexID(id, 32) {
		return Photo{}, ErrPhoto
	}
	rows, err := v.db.query("SELECT name,day FROM photo_info WHERE object=?", id)
	if err != nil || len(rows) != 1 {
		return Photo{}, ErrPhoto
	}
	return Photo{ID: id, Name: rows[0][0], Day: rows[0][1]}, nil
}
