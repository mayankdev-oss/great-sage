package vault

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

var ErrReceipt = errors.New("snapshot verified, but the local backup receipt could not be saved")

type Snapshot struct {
	Folder string
	Photos int
}

// Backup is serialized with all other session commands. Recheck physical
// independence before publishing, in case a drive was unplugged or remapped.
func (v *Vault) Backup(ctx context.Context, root, code string) (Snapshot, error) {
	return v.backup(ctx, root, code, differentDisks)
}

func (v *Vault) backup(ctx context.Context, root, code string, checkDisk func(string, string) error) (Snapshot, error) {
	if err := v.destination(root, false); err != nil {
		return Snapshot{}, err
	}
	if err := checkDisk(v.root, root); err != nil {
		return Snapshot{}, err
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	id, master, err := openRecovery(v.root, "header.fv", code)
	if err != nil {
		return Snapshot{}, err
	}
	defer clear(master)
	key, err := subkey(master, "FVObj001")
	if err != nil {
		return Snapshot{}, err
	}
	defer clear(key)
	if id != v.id || !hmac.Equal(key, v.objectKey) {
		return Snapshot{}, ErrCredential
	}
	if err = v.db.checkSources(root); err != nil {
		return Snapshot{}, err
	}
	entries, err := v.db.inventory()
	if err != nil {
		return Snapshot{}, err
	}
	// DELETE journals are used in the live catalog. Finish any WAL checkpoint
	// and close SQLite before copying, retaining the exclusive writer handle.
	if v.db.exec("PRAGMA wal_checkpoint(TRUNCATE)") != nil || closeDB(v.db) != 0 {
		return Snapshot{}, ErrCatalog
	}
	v.db = 0
	generation := make([]byte, 16)
	rand.Read(generation)
	m := manifest{Vault: id, Generation: hex.EncodeToString(generation)}
	folder := "FamilyVault-" + time.Now().UTC().Format("20060102-150405") + "-" + m.Generation[:8]
	path := filepath.Join(root, folder)
	err = v.stage(ctx, path, code, &m, entries)
	var reopenErr error
	v.db, reopenErr = openCatalog(filepath.Join(v.root, "catalog.db"), master, id, false)
	if reopenErr != nil {
		v.Lock()
		return Snapshot{}, ErrLocked
	}
	if err != nil {
		return Snapshot{}, err
	}
	if err = checkDisk(v.root, root); err != nil {
		return Snapshot{}, err
	}
	if err = m.complete(ctx, path, master); err != nil {
		return Snapshot{}, err
	}
	if err = v.db.recordCoverage(m.Generation); err != nil {
		return Snapshot{}, ErrReceipt
	}
	return Snapshot{folder, len(entries)}, nil
}

func (db catalog) checkSources(root string) error {
	rows, err := db.query("SELECT DISTINCT path,relative FROM sources")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if !filepath.IsLocal(r[1]) || filepath.Clean(r[1]) != r[1] {
			return ErrCatalog
		}
		source := r[0]
		for rel := r[1]; rel != "."; rel = filepath.Dir(rel) {
			source = filepath.Dir(source)
		}
		if !separate(root, source) {
			return ErrFolder
		}
	}
	return nil
}

func (v *Vault) stage(ctx context.Context, path, code string, m *manifest, entries []object) error {
	if err := os.Mkdir(path, 0700); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(path, "objects"), 0700); err != nil {
		return err
	}
	names := []string{snapshotHeader, "catalog.db"}
	for _, o := range entries {
		names = append(names, "objects/"+o.id+".fv")
	}
	buf := make([]byte, chunkSize)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		source := name
		if name == snapshotHeader {
			source = "header.fv"
		}
		record, err := copyRecord(ctx, filepath.Join(v.root, source), path, name, buf, -1)
		if err != nil {
			return err
		}
		m.Files = append(m.Files, record)
	}
	return m.verify(ctx, path, code, entries)
}

func (m manifest) complete(ctx context.Context, path string, master []byte) error {
	data, err := m.protect(master)
	if err != nil {
		return err
	}
	tmp := filepath.Join(path, "complete.partial")
	if err = writeNew(tmp, func(w io.Writer) error { _, e := w.Write(data); return e }); err != nil {
		return err
	}
	b, err := readMarker(tmp)
	if err != nil || !bytes.Equal(b, data) {
		return ErrSnapshot
	}
	if _, err = openManifest(b, master, m.Vault); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return publish(tmp, filepath.Join(path, completionFile), false)
}

func readMarker(path string) ([]byte, error) {
	f, _, err := stable(path)
	if err != nil {
		return nil, ErrSnapshot
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, manifestLimit+41))
	if err != nil || len(b) > manifestLimit+40 {
		return nil, ErrSnapshot
	}
	return b, nil
}

func (db catalog) recordCoverage(generation string) error {
	return db.transaction(func() error {
		if err := db.exec("CREATE TABLE IF NOT EXISTS backup_coverage(generation TEXT, object TEXT REFERENCES objects(id), digest TEXT NOT NULL, PRIMARY KEY(generation,object))"); err != nil {
			return err
		}
		return db.exec("INSERT INTO backup_coverage SELECT ?,id,digest FROM objects", generation)
	})
}
