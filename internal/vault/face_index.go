package vault

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strconv"

	"github.com/mayankdev-oss/great-sage/internal/faces"
)

var ErrConsent = errors.New("enable local face indexing before searching")
var ErrReference = errors.New("no clear face found. Try a brighter, closer photo")
var ErrQuery = errors.New("choose a reference face first")

type FaceProgress struct {
	Enabled                                  bool
	Total, Done, Failed, NoFaces, LowQuality int
}

type recognition struct {
	engine           faces.Analyzer
	choices          map[string]faces.Face
	excluded         map[string]bool
	returned         map[string]bool
	source, selected string
}

func (r *recognition) forget() {
	for _, item := range r.choices {
		clear(item.Vector)
	}
	r.choices = nil
	r.excluded = nil
	r.returned = nil
	r.source, r.selected = "", ""
}

func (r *recognition) close() {
	r.forget()
	if r.engine != nil {
		r.engine.Close()
		r.engine = nil
	}
}

func (v *Vault) initFaces() error {
	if v.db == 0 {
		return ErrLocked
	}
	if v.faceReady {
		return nil
	}
	// No records are created solely by opening or browsing a vault.
	if err := v.db.exec("CREATE TABLE IF NOT EXISTS face_opt_in(singleton INTEGER PRIMARY KEY CHECK(singleton=1))"); err != nil {
		return err
	}
	if err := v.db.exec(`CREATE TABLE IF NOT EXISTS face_index(
 version TEXT NOT NULL, object TEXT NOT NULL REFERENCES objects(id) ON DELETE CASCADE,
 state TEXT NOT NULL, payload BLOB, PRIMARY KEY(version,object))`); err != nil {
		return err
	}
	v.faceReady = true
	return nil
}

func (v *Vault) consent() error {
	if err := v.initFaces(); err != nil {
		return err
	}
	rows, err := v.db.query("SELECT singleton FROM face_opt_in WHERE singleton=1")
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return ErrConsent
	}
	return nil
}

func (v *Vault) ensureModels() error {
	if v.rec.engine != nil {
		return nil
	}
	e, err := faces.Open()
	if err != nil {
		return err
	}
	v.rec.engine = e
	return nil
}

func (v *Vault) FaceStatus() (FaceProgress, error) {
	var p FaceProgress
	err := v.consent()
	if err != nil && err != ErrConsent {
		return p, err
	}
	p.Enabled = err == nil
	n, err := v.Count()
	if err != nil {
		return p, err
	}
	p.Total, err = strconv.Atoi(n)
	if err != nil {
		return p, ErrCatalog
	}
	if !p.Enabled {
		return p, nil
	}
	rows, err := v.db.query("SELECT state,count(*) FROM face_index WHERE version=? GROUP BY state", faces.Version())
	if err != nil {
		return p, err
	}
	for _, r := range rows {
		count, err := strconv.Atoi(r[1])
		if err != nil {
			return FaceProgress{}, ErrCatalog
		}
		p.Done += count
		switch r[0] {
		case "failed":
			p.Failed = count
		case "none":
			p.NoFaces = count
		case "low":
			p.LowQuality = count
		}
	}
	return p, nil
}

func (v *Vault) SetFaceConsent(enabled bool) (FaceProgress, error) {
	if err := v.initFaces(); err != nil {
		return FaceProgress{}, err
	}
	if enabled {
		if err := v.ensureModels(); err != nil {
			return FaceProgress{}, err
		}
		if err := v.db.exec("INSERT OR IGNORE INTO face_opt_in VALUES(1)"); err != nil {
			v.rec.close()
			return FaceProgress{}, err
		}
	} else {
		v.rec.close()
		if err := v.db.exec("PRAGMA secure_delete=ON"); err != nil {
			return FaceProgress{}, err
		}
		err := v.db.transaction(func() error {
			if err := v.db.exec("DELETE FROM face_index"); err != nil {
				return err
			}
			return v.db.exec("DELETE FROM face_opt_in")
		})
		if err != nil {
			return FaceProgress{}, err
		}
	}
	return v.FaceStatus()
}

// One invocation owns at most one original. The single desktop command
// queue permits pause, lock or opt-out between durable checkpoints.
func (v *Vault) IndexNext(ctx context.Context) (FaceProgress, error) {
	if err := v.consent(); err != nil {
		return FaceProgress{}, err
	}
	if ctx.Err() != nil {
		return FaceProgress{}, ctx.Err()
	}
	if err := v.ensureModels(); err != nil {
		return FaceProgress{}, err
	}
	more, err := v.prepareGallery(ctx)
	if err != nil {
		return FaceProgress{}, err
	}
	if more {
		return v.FaceStatus()
	}
	rows, err := v.db.query(`SELECT id FROM objects o WHERE NOT EXISTS
 (SELECT 1 FROM face_index i WHERE i.version=? AND i.object=o.id) ORDER BY id LIMIT 1`, faces.Version())
	if err != nil {
		return FaceProgress{}, err
	}
	if len(rows) == 0 {
		return v.FaceStatus()
	}
	id := rows[0][0]
	img, _, err := v.decodePhoto(ctx, id)
	var result []faces.Face
	state := "failed"
	if err == nil {
		result, state, err = v.rec.engine.Analyze(ctx, img)
		defer faces.Clear(result)
	}
	if ctx.Err() != nil {
		return FaceProgress{}, ctx.Err()
	}
	if errors.Is(err, faces.ErrUnavailable) || errors.Is(err, ErrCatalog) {
		return FaceProgress{}, err
	}
	if err != nil {
		state = "failed"
		result = nil
	}
	if err = v.db.writeFaces(id, state, result); err != nil {
		return FaceProgress{}, err
	}
	return v.FaceStatus()
}

func (v *Vault) RetryFaces() (FaceProgress, error) {
	if err := v.consent(); err != nil {
		return FaceProgress{}, err
	}
	if err := v.db.exec("DELETE FROM face_index WHERE version=? AND state='failed'", faces.Version()); err != nil {
		return FaceProgress{}, err
	}
	return v.FaceStatus()
}

// The float32 values stay in Go and SQLCipher. Never convert vectors to
// strings or return raw index rows to the desktop bridge.
var bindFaceBlob func(statement, int32, []byte, int32, uintptr) int32
var faceBlob func(statement, int32) *byte
var faceBlobSize func(statement, int32) int32

func init() {
	sqlSymbols["sqlite3_bind_blob"] = &bindFaceBlob
	sqlSymbols["sqlite3_column_blob"] = &faceBlob
	sqlSymbols["sqlite3_column_bytes"] = &faceBlobSize
}

type storedFace struct {
	Box        faces.Box
	Confidence float64
	Vector     [128]float32
}

func (db catalog) writeFaces(id, state string, items []faces.Face) error {
	var buf bytes.Buffer
	buf.Grow(len(items) * binary.Size(storedFace{}))
	defer func() { clear(buf.Bytes()) }()
	for _, item := range items {
		var rec storedFace
		if len(item.Vector) != len(rec.Vector) {
			return faces.ErrInference
		}
		rec.Box, rec.Confidence = item.Box, item.Confidence
		copy(rec.Vector[:], item.Vector)
		err := binary.Write(&buf, binary.LittleEndian, &rec)
		clear(rec.Vector[:])
		if err != nil {
			return ErrCatalog
		}
	}
	var stmt statement
	if prepare(db, "INSERT INTO face_index(version,object,state,payload) VALUES(?,?,?,?)", -1, &stmt, 0) != 0 {
		return ErrCatalog
	}
	defer finalize(stmt)
	for i, s := range []string{faces.Version(), id, state} {
		if bindText(stmt, int32(i+1), s, -1, ^uintptr(0)) != 0 {
			return ErrCatalog
		}
	}
	if buf.Len() > 0 && bindFaceBlob(stmt, 4, buf.Bytes(), int32(buf.Len()), ^uintptr(0)) != 0 {
		return ErrCatalog
	}
	if step(stmt) != 101 {
		return ErrCatalog
	}
	return nil
}
