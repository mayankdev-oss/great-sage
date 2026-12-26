package vault

import (
	"crypto/hmac"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

var ErrLocked = errors.New("vault is locked")

// A session has one owner. The desktop service serializes all operations.
type Vault struct {
	root, id  string
	writer    *os.File
	db        catalog
	objectKey []byte
	rec       recognition
	faceReady bool
}

func (v *Vault) Lock() {
	v.rec.close()
	if v.db != 0 {
		closeDB(v.db)
	}
	clear(v.objectKey)
	if v.writer != nil {
		v.writer.Close()
	}
	*v = Vault{}
}
func (v *Vault) Count() (string, error) {
	rows, err := v.db.query("SELECT count(*) FROM objects")
	if err != nil {
		return "", err
	}
	return rows[0][0], nil
}

func readHeader(path string) (header, error) {
	if !local(path) {
		return header{}, ErrCredential
	}
	f, err := os.Open(path)
	if err != nil {
		return header{}, ErrCredential
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(binary.Size(header{})+1)))
	if err != nil {
		return header{}, ErrCredential
	}
	return parseHeader(b)
}

func saveHeader(root string, h header, pass string, master []byte, replace bool) error {
	f, err := os.CreateTemp(root, "header-*.partial")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(encode(h)); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	check, err := readHeader(f.Name())
	if err != nil {
		return err
	}
	got, err := check.open(pass, false)
	defer clear(got)
	if err != nil || !hmac.Equal(master, got) {
		return ErrCredential
	}
	return publish(f.Name(), filepath.Join(root, "header.fv"), replace)
}

func Create(root, pass, code, confirmation string) (*Vault, error) {
	return start(root, pass, code, confirmation, true, false)
}
func Unlock(root, pass string) (*Vault, error) {
	return start(root, pass, "", "", false, false)
}
func Recover(root, code, newPass string) (*Vault, error) {
	return start(root, newPass, code, "", false, true)
}

func start(root, pass, code, confirmation string, create, recovering bool) (*Vault, error) {
	if err := Initialize(); err != nil {
		return nil, err
	}
	if err := checkRoot(root, create); err != nil {
		return nil, err
	}
	var h header
	var master []byte
	var err error
	if create {
		h, master, err = newHeader(pass, code, confirmation)
	} else {
		h, err = readHeader(filepath.Join(root, "header.fv"))
		if err == nil {
			if recovering {
				master, err = h.open(code, true)
			} else {
				master, err = h.open(pass, false)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	defer clear(master)
	v := &Vault{root: root, id: hex.EncodeToString(h.Fields.Profile.ID[:])}
	v.writer, err = exclusive(root)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			v.Lock()
		}
	}()
	dbPath := filepath.Join(root, "catalog.db")
	objects := filepath.Join(root, "objects")
	if create {
		if err = os.Mkdir(objects, 0700); err != nil {
			return nil, err
		}
		if _, err = os.Lstat(dbPath); !os.IsNotExist(err) {
			return nil, ErrEmpty
		}
	} else {
		// A concurrent recovery may have replaced the header before we took the lock.
		current, err := readHeader(filepath.Join(root, "header.fv"))
		if err != nil || h != current {
			return nil, ErrCredential
		}
		if !local(dbPath) || !local(objects) {
			return nil, ErrFolder
		}
	}
	v.db, err = openCatalog(dbPath, master, v.id, create)
	if err != nil {
		return nil, err
	}
	v.objectKey, err = subkey(master, "FVObj001")
	if err != nil {
		return nil, err
	}
	if recovering {
		if err = h.changePassword(master, pass); err != nil {
			return nil, err
		}
	}
	if create || recovering {
		if err = saveHeader(root, h, pass, master, recovering); err != nil {
			return nil, err
		}
	}
	if err = v.reconcile(); err != nil {
		return nil, err
	}
	ok = true
	return v, nil
}
