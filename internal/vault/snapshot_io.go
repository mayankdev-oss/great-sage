package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// Inventory order is part of the snapshot format. Do not include uncommitted
// objects or trust paths obtained from the filesystem as archive members.
func (db catalog) inventory() ([]object, error) {
	pending, err := db.query("SELECT 1 FROM pending LIMIT 1")
	if err != nil || len(pending) != 0 {
		return nil, ErrCatalog
	}
	rows, err := db.query("SELECT id,format,digest,bytes FROM objects ORDER BY id")
	if err != nil {
		return nil, err
	}
	out := make([]object, len(rows))
	for i, r := range rows {
		n, err := strconv.ParseInt(r[3], 10, 64)
		if err != nil || n <= 0 || !hexID(r[0], 32) || !hexID(r[2], 64) || (r[1] != "jpeg" && r[1] != "png") {
			return nil, ErrCatalog
		}
		out[i] = object{r[0], r[1], r[2], n}
	}
	return out, nil
}

func (db catalog) integrity() error {
	rows, err := db.query("PRAGMA integrity_check")
	if err != nil || len(rows) != 1 || rows[0][0] != "ok" {
		return ErrCatalog
	}
	for _, q := range []string{"PRAGMA cipher_integrity_check", "PRAGMA foreign_key_check"} {
		rows, err = db.query(q)
		if err != nil || len(rows) != 0 {
			return ErrCatalog
		}
	}
	return nil
}

type jobReader struct {
	ctx context.Context
	r   io.Reader
}

func (j jobReader) Read(b []byte) (int, error) {
	if err := j.ctx.Err(); err != nil {
		return 0, err
	}
	return j.r.Read(b)
}

// Every write targets a new file. Incomplete output is never published.
func writeNew(path string, write func(io.Writer) error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = write(f); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

func fingerprint(ctx context.Context, path, name string, dst io.Writer, buf []byte, expectedSize int64) (fileRecord, error) {
	f, _, err := stable(path)
	if err != nil {
		return fileRecord{}, ErrSnapshot
	}
	defer f.Close()
	if expectedSize >= 0 {
		stat, err := f.Stat()
		if err != nil || stat.Size() != expectedSize {
			return fileRecord{}, ErrSnapshot
		}
	}
	h := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(dst, h), jobReader{ctx, f}, buf)
	if err != nil {
		return fileRecord{}, err
	}
	return fileRecord{name, n, hex.EncodeToString(h.Sum(nil))}, nil
}

// The live header has a different name to prevent accidental mutation of
// snapshots through Unlock. Restore also uses wrapped.fv until verification.
func copyRecord(ctx context.Context, src, dst, name string, buf []byte, expectedSize int64) (fileRecord, error) {
	var record fileRecord
	path := filepath.Join(dst, name)
	if !local(filepath.Dir(path)) {
		return record, ErrFolder
	}
	err := writeNew(path, func(w io.Writer) error {
		var err error
		record, err = fingerprint(ctx, src, name, w, buf, expectedSize)
		return err
	})
	return record, err
}

func openRecovery(root, name, code string) (string, []byte, error) {
	h, err := readHeader(filepath.Join(root, name))
	if err != nil {
		return "", nil, err
	}
	master, err := h.open(code, true)
	if err != nil {
		return "", nil, err
	}
	return hex.EncodeToString(h.Fields.Profile.ID[:]), master, nil
}

func (m manifest) verify(ctx context.Context, root, code string, expected []object) error {
	id, master, err := openRecovery(root, snapshotHeader, code)
	if err != nil {
		return err
	}
	defer clear(master)
	if !m.valid(id) {
		return ErrSnapshot
	}
	buf := make([]byte, chunkSize)
	for _, want := range m.Files[:2] {
		got, err := fingerprint(ctx, filepath.Join(root, want.Name), want.Name, io.Discard, buf, want.Size)
		if err != nil {
			return err
		}
		if got != want {
			return ErrSnapshot
		}
	}
	db, err := connectCatalog(filepath.Join(root, "catalog.db"), master, id, readOnly)
	if err != nil {
		return err
	}
	defer closeDB(db)
	if err = db.integrity(); err != nil {
		return err
	}
	if err = db.checkSources(root); err != nil {
		return err
	}
	entries, err := db.inventory()
	if err != nil {
		return err
	}
	if len(entries) != len(m.Files)-2 || (expected != nil && !slices.Equal(entries, expected)) {
		return ErrSnapshot
	}
	key, err := subkey(master, "FVObj001")
	if err != nil {
		return err
	}
	defer clear(key)
	v := Vault{root: root, id: id, objectKey: key}
	for i, o := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = v.verifyObject(ctx, o, m.Files[i+2]); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (v *Vault) verifyObject(ctx context.Context, o object, want fileRecord) error {
	if want.Name != "objects/"+o.id+".fv" {
		return ErrSnapshot
	}
	f, _, err := stable(v.file(o.id))
	if err != nil {
		return ErrSnapshot
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() != want.Size {
		return ErrSnapshot
	}
	hash := sha256.New()
	// decrypt checks FINAL, EOF, plaintext count and catalog digest. TeeReader
	// simultaneously authenticates the exact ciphertext recorded at copy time.
	if err = v.decrypt(ctx, o, io.TeeReader(f, hash), io.Discard); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != want.SHA256 {
		return ErrSnapshot
	}
	return nil
}
