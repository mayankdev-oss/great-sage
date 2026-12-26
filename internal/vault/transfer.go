package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

var ErrSpace = errors.New("not enough free space for this batch and its safety reserve")
var ErrCollision = errors.New("multiple photos have the same destination name")
var errSkip = errors.New("unsupported photo")

type Report struct {
	Verified   int
	Duplicates int
	Skipped    int
	Failed     int
}

func separate(a, b string) bool { return !inside(a, b) && !inside(b, a) }

func (v *Vault) destination(root string, empty bool) error {
	if v.db == 0 {
		return ErrLocked
	}
	if !separate(root, v.root) {
		return ErrFolder
	}
	return checkRoot(root, empty)
}

func (v *Vault) space(size, reserve uint64) error {
	p, err := windows.UTF16PtrFromString(v.root)
	var free uint64
	if err != nil || windows.GetDiskFreeSpaceEx(p, &free, nil, nil) != nil || free < size+size/1024+reserve {
		return ErrSpace
	}
	return nil
}

func (v *Vault) Import(ctx context.Context, root string) (Report, error) {
	var r Report
	if err := v.destination(root, false); err != nil {
		return r, err
	}
	type item struct {
		path string
		size uint64
	}
	var files []item
	var total uint64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			r.Failed++
			return nil
		}
		if !local(path) {
			r.Skipped++
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".png", ".jpg", ".jpeg":
		default:
			r.Skipped++
			return nil
		}
		info, err := d.Info()
		if err != nil {
			r.Failed++
			return nil
		}
		if !info.Mode().IsRegular() || info.Size() > 256<<20 {
			r.Skipped++
			return nil
		}
		total += uint64(info.Size())
		files = append(files, item{path, uint64(info.Size())})
		return nil
	})
	if err != nil {
		return r, err
	}
	reserve := max(uint64(1<<30), total/20)
	if err = v.space(total, reserve); err != nil {
		return r, err
	}
	for _, f := range files {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		if err = v.space(f.size, reserve); err != nil {
			return r, err
		}
		duplicate, err := v.importOne(ctx, root, f.path, f.size)
		switch {
		case ctx.Err() != nil:
			return r, ctx.Err()
		case err == errSkip:
			r.Skipped++
		case err != nil:
			r.Failed++
			if errors.Is(err, ErrObject) || errors.Is(err, ErrCatalog) {
				return r, err
			}
		case duplicate:
			r.Duplicates++
		default:
			r.Verified++
		}
	}
	return r, nil
}

// Hold one handle denying writes and deletion from validation through commit.
func stable(path string) (*os.File, string, error) {
	if !local(path) {
		return nil, "", ErrFolder
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, "", err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, "", err
	}
	var i windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &i) != nil || i.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return nil, "", ErrFolder
	}
	return os.NewFile(uintptr(h), path), fmt.Sprintf("%08x:%08x%08x", i.VolumeSerialNumber, i.FileIndexHigh, i.FileIndexLow), nil
}

func validate(f *os.File) (string, error) {
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 20000 || cfg.Height > 20000 || cfg.Width*cfg.Height > 32_000_000 {
		return "", errSkip
	}
	if _, err = f.Seek(0, 0); err != nil {
		return "", err
	}
	if _, _, err = image.Decode(f); err != nil {
		return "", errSkip
	}
	_, err = f.Seek(0, 0)
	return format, err
}

type compare struct {
	f   *os.File
	buf []byte
}

func (c compare) Write(p []byte) (int, error) {
	b := c.buf[:len(p)]
	if _, err := io.ReadFull(c.f, b); err != nil || !bytes.Equal(p, b) {
		return 0, ErrObject
	}
	return len(p), nil
}

func (v *Vault) read(ctx context.Context, path string, o object, dst io.Writer) error {
	f, _, err := stable(path)
	if err != nil {
		return ErrObject
	}
	defer f.Close()
	return v.decrypt(ctx, o, f, dst)
}

func (v *Vault) file(id string) string { return filepath.Join(v.root, "objects", id+".fv") }

func (v *Vault) importOne(ctx context.Context, root, path string, size uint64) (bool, error) {
	src, identity, err := stable(path)
	if err != nil {
		return false, err
	}
	defer src.Close()
	stat, err := src.Stat()
	if err != nil || uint64(stat.Size()) != size {
		return false, ErrFolder
	}
	format, err := validate(src)
	if err != nil {
		return false, err
	}
	info := readMetadata(src, format)
	if _, err = src.Seek(0, 0); err != nil {
		return false, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false, ErrFolder
	}
	id := make([]byte, 16)
	rand.Read(id)
	o := object{id: hex.EncodeToString(id), format: format}
	dest := v.file(o.id)
	tmp := dest + ".partial"
	staged, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp)
	if err = v.encrypt(ctx, &o, src, staged); err == nil {
		err = staged.Sync()
	}
	if e := staged.Close(); err == nil {
		err = e
	}
	if err != nil {
		return false, err
	}
	cmp := compare{src, make([]byte, chunkSize)}
	defer clear(cmp.buf)
	verify := func(p string) error {
		if _, err := src.Seek(0, 0); err != nil {
			return err
		}
		return v.read(ctx, p, o, cmp)
	}
	if err = verify(tmp); err != nil {
		return false, err
	}
	rows, err := v.db.query("SELECT id, bytes, format FROM objects WHERE digest=?", o.digest)
	if err != nil {
		return false, err
	}
	length := strconv.FormatInt(o.size, 10)
	if len(rows) > 0 {
		o.id = rows[0][0]
		if rows[0][1] != length || rows[0][2] != format {
			return false, ErrObject
		}
		if err = verify(v.file(o.id)); err != nil {
			return false, err
		}
		return true, v.addSource(path, rel, identity, o.id)
	}
	// Persist intent before the same-volume rename. Recovery can finish the
	// transaction from ciphertext alone, even if the source goes offline.
	err = v.db.exec("INSERT INTO pending VALUES(?,?,?,?,?,?,?)", o.id, o.digest, length, format, path, rel, identity)
	if err != nil {
		return false, err
	}
	if err = publish(tmp, dest, false); err != nil {
		return false, ErrObject
	}
	return false, v.commit(o, path, rel, identity, &info)
}

func (v *Vault) addSource(path, rel, identity, id string) error {
	return v.db.exec("INSERT OR IGNORE INTO sources VALUES(?,?,?,?)", path, rel, identity, id)
}

func (v *Vault) commit(o object, path, rel, identity string, info *metadata) error {
	return v.db.transaction(func() error {
		if err := v.db.exec("INSERT INTO objects VALUES(?,?,?,?)", o.id, o.digest, strconv.FormatInt(o.size, 10), o.format); err != nil {
			return err
		}
		if err := v.addSource(path, rel, identity, o.id); err != nil {
			return err
		}
		if info != nil {
			if err := v.db.saveMetadata(o.id, rel, *info); err != nil {
				return err
			}
		}
		return v.db.exec("DELETE FROM pending WHERE id=?", o.id)
	})
}

func (v *Vault) reconcile() error {
	rows, err := v.db.query("SELECT id,digest,bytes,format,path,relative,identity FROM pending")
	if err != nil {
		return err
	}
	for _, r := range rows {
		size, err := strconv.ParseInt(r[2], 10, 64)
		if err != nil {
			return ErrCatalog
		}
		o := object{r[0], r[3], r[1], size}
		dest := v.file(o.id)
		path := dest
		if _, err = os.Lstat(dest); os.IsNotExist(err) {
			path = dest + ".partial"
			if _, err = os.Lstat(path); os.IsNotExist(err) {
				if err = v.db.exec("DELETE FROM pending WHERE id=?", o.id); err != nil {
					return err
				}
				continue
			}
		}
		if err = v.read(context.Background(), path, o, io.Discard); err != nil {
			return err
		}
		if path != dest && publish(path, dest, false) != nil {
			return ErrObject
		}
		if err = v.commit(o, r[4], r[5], r[6], nil); err != nil {
			return err
		}
	}
	return nil
}

func (v *Vault) Export(ctx context.Context, root string) (Report, error) {
	var report Report
	if err := v.destination(root, true); err != nil {
		return report, err
	}
	rows, err := v.db.query("SELECT relative,id,format,digest,bytes,path FROM sources JOIN objects ON object=id ORDER BY relative")
	if err != nil {
		return report, err
	}
	seen := map[string]bool{}
	for _, r := range rows {
		rel := r[0]
		if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || strings.Contains(rel, ":") || !separate(root, filepath.Dir(r[5])) {
			return report, ErrFolder
		}
		k := strings.ToUpper(rel)
		if seen[k] {
			return report, ErrCollision
		}
		seen[k] = true
	}
	for _, r := range rows {
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		size, err := strconv.ParseInt(r[4], 10, 64)
		if err != nil {
			return report, ErrCatalog
		}
		o := object{r[1], r[2], r[3], size}
		if err = v.exportOne(ctx, o, filepath.Join(root, r[0])); err != nil {
			report.Failed++
			return report, err
		}
		report.Verified++
	}
	return report, nil
}

func (v *Vault) exportOne(ctx context.Context, o object, dest string) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if !local(dir) {
		return ErrFolder
	}
	f, err := os.CreateTemp(dir, "export-*.partial")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = v.read(ctx, v.file(o.id), o, f); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return publish(f.Name(), dest, false)
}
