package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"io"
	"math"
	"sort"
	"unsafe"

	"github.com/mayankdev-oss/great-sage/internal/faces"
)

// Experimental baseline only. Calibrate on held-out household photos
// before making claims about relatives or different ages.
const minimumCosine = .363

type Choice struct {
	Handle string
	Box    faces.Box
}

type Reference struct {
	Image   DisplayImage
	Choices []Choice
}

func (v *Vault) ClearReference() {
	v.rec.forget()
}

// A native picker supplies this path. No name, bytes or vector from an
// external reference is added to the catalog or to backups.
func (v *Vault) ReferenceFile(ctx context.Context, path string) (Reference, error) {
	v.ClearReference()
	if err := v.consent(); err != nil {
		return Reference{}, err
	}
	if inside(v.root, path) {
		return Reference{}, ErrFolder
	}
	f, _, err := stable(path)
	if err != nil {
		return Reference{}, ErrPhoto
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || stat.Size() <= 0 || stat.Size() > 256<<20 {
		return Reference{}, ErrPhoto
	}
	data := make([]byte, stat.Size())
	defer clear(data)
	if _, err = io.ReadFull(jobReader{ctx, f}, data); err != nil {
		return Reference{}, ErrPhoto
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !validDimensions(cfg) || (format != "jpeg" && format != "png") {
		return Reference{}, ErrPhoto
	}
	meta := readMetadata(bytes.NewReader(data), format)
	img, _, err := image.Decode(jobReader{ctx, bytes.NewReader(data)})
	if err != nil {
		return Reference{}, ErrPhoto
	}
	sum := sha256.Sum256(data)
	return v.reference(ctx, orient(img, meta.orientation), hex.EncodeToString(sum[:]))
}

func (v *Vault) ReferencePhoto(ctx context.Context, id string) (Reference, error) {
	v.ClearReference()
	if err := v.consent(); err != nil {
		return Reference{}, err
	}
	img, _, err := v.decodePhoto(ctx, id)
	if err != nil {
		return Reference{}, err
	}
	rows, err := v.db.query("SELECT digest FROM objects WHERE id=?", id)
	if err != nil || len(rows) != 1 {
		return Reference{}, ErrPhoto
	}
	return v.reference(ctx, img, rows[0][0])
}

func (v *Vault) reference(ctx context.Context, img image.Image, digest string) (Reference, error) {
	if err := v.ensureModels(); err != nil {
		return Reference{}, err
	}
	found, _, err := v.rec.engine.Analyze(ctx, img)
	if err != nil {
		return Reference{}, err
	}
	defer faces.Clear(found)
	if len(found) == 0 {
		return Reference{}, ErrReference
	}
	preview, err := display(ctx, thumbnail(img), false, false)
	if err != nil {
		return Reference{}, err
	}
	if ctx.Err() != nil {
		return Reference{}, ctx.Err()
	}
	ref := Reference{Image: preview}
	v.rec.choices = make(map[string]faces.Face)
	v.rec.source = digest
	for i, item := range found {
		var random [16]byte
		rand.Read(random[:])
		handle := hex.EncodeToString(random[:])
		v.rec.choices[handle] = item
		found[i].Vector = nil // owned by recognition until replacement or lock
		ref.Choices = append(ref.Choices, Choice{handle, item.Box})
	}
	return ref, nil
}

func (v *Vault) WrongPerson(handle, id string) error {
	if err := v.consent(); err != nil {
		return err
	}
	if handle == "" || v.rec.selected != handle || !v.rec.returned[id] {
		return ErrQuery
	}
	v.rec.excluded[id] = true
	return nil
}

type hit struct {
	photo Photo
	score float64
}

// Read one SQLCipher blob at a time. No borrowed pointer survives step().
func matchRow(stmt statement, vector []float32) (faces.Box, float64, error) {
	n := int(faceBlobSize(stmt, 3))
	data := faceBlob(stmt, 3)
	size := binary.Size(storedFace{})
	if data == nil || n <= 0 || n%size != 0 || n > 64*size {
		return faces.Box{}, 0, ErrCatalog
	}
	payload := unsafe.Slice(data, n)
	var best faces.Box
	score := -1.
	var rec storedFace
	defer clear(rec.Vector[:])
	for len(payload) > 0 {
		if _, err := binary.Decode(payload[:size], binary.LittleEndian, &rec); err != nil {
			return faces.Box{}, 0, ErrCatalog
		}
		b := rec.Box
		if !(b.X >= 0 && b.Y >= 0 && b.W > 0 && b.H > 0 && b.X+b.W <= 1.00001 && b.Y+b.H <= 1.00001) {
			return faces.Box{}, 0, ErrCatalog
		}
		// Cosine clamps its result, so validate the raw squared length first.
		var norm float64
		for _, x := range rec.Vector {
			norm += float64(x) * float64(x)
		}
		if math.IsNaN(norm) || math.Abs(norm-1) > .001 {
			return faces.Box{}, 0, ErrCatalog
		}
		if value := faces.Cosine(vector, rec.Vector[:]); value > score {
			score = value
			best = b
		}
		payload = payload[size:]
	}
	return best, score, nil
}

func (v *Vault) ranked(ctx context.Context, q PhotoFilter, after, where string, args []string) (PhotoPage, error) {
	page := PhotoPage{Items: []Photo{}}
	if err := v.consent(); err != nil {
		return page, err
	}
	query, ok := v.rec.choices[q.Face]
	if !ok {
		return page, ErrQuery
	}
	if v.rec.selected != q.Face {
		v.rec.selected = q.Face
		v.rec.excluded = map[string]bool{}
		v.rec.returned = make(map[string]bool)
	}
	sql := `SELECT p.object,p.name,p.day,i.payload
 FROM face_index i JOIN photo_info p ON p.object=i.object JOIN objects o ON o.id=i.object
 WHERE (` + where + `) AND i.version=? AND i.state='indexed' AND o.digest<>?`
	var stmt statement
	if prepare(v.db, sql, -1, &stmt, 0) != 0 {
		return page, ErrCatalog
	}
	defer finalize(stmt)
	for j, s := range append(args, faces.Version(), v.rec.source) {
		if bindText(stmt, int32(j+1), s, -1, ^uintptr(0)) != 0 {
			return page, ErrCatalog
		}
	}
	var hits []hit
	for {
		if ctx.Err() != nil {
			return page, ctx.Err()
		}
		status := step(stmt)
		if status == 101 {
			break
		}
		if status != 100 {
			return page, ErrCatalog
		}
		id := columnText(stmt, 0)
		if v.rec.excluded[id] {
			continue
		}
		box, score, err := matchRow(stmt, query.Vector)
		if err != nil {
			return page, err
		}
		if score >= minimumCosine {
			p := Photo{ID: id, Name: columnText(stmt, 1), Day: columnText(stmt, 2), Match: &box}
			hits = append(hits, hit{p, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].photo.ID < hits[j].photo.ID
	})
	start := 0
	if after != "" {
		for start < len(hits) && hits[start].photo.ID != after {
			start++
		}
		if start == len(hits) {
			return page, ErrPhoto
		}
		start++
	}
	page.Total = len(hits)
	for _, h := range hits[start:min(start+galleryPageSize, len(hits))] {
		page.Items = append(page.Items, h.photo)
		v.rec.returned[h.photo.ID] = true
	}
	if start+len(page.Items) < len(hits) {
		page.Next = page.Items[len(page.Items)-1].ID
	}
	return page, ctx.Err()
}
