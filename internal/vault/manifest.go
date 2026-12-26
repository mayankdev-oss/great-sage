package vault

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

var ErrSnapshot = errors.New("snapshot is incomplete, damaged or incompatible")

const manifestLimit = 32 << 20
const snapshotHeader = "wrapped.fv"
const completionFile = "complete.fv"

// Only these logical names can appear, in order. The backup uses wrapped.fv
// instead of header.fv so it cannot be opened as a writable live vault.
type fileRecord struct {
	Name   string
	Size   int64
	SHA256 string
}

type manifest struct {
	Vault, Generation string
	Files             []fileRecord
}

func hexID(s string, n int) bool {
	if len(s) != n || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (m manifest) valid(id string) bool {
	if m.Vault != id || !hexID(id, 32) || !hexID(m.Generation, 32) || len(m.Files) < 2 {
		return false
	}
	if m.Files[0].Name != snapshotHeader || m.Files[1].Name != "catalog.db" {
		return false
	}
	for i, f := range m.Files {
		if f.Size <= 0 || !hexID(f.SHA256, 64) {
			return false
		}
		if i < 2 {
			continue
		}
		if len(f.Name) != 43 || !strings.HasPrefix(f.Name, "objects/") || !strings.HasSuffix(f.Name, ".fv") || !hexID(f.Name[8:40], 32) {
			return false
		}
		if i > 2 && f.Name <= m.Files[i-1].Name {
			return false
		}
	}
	return true
}

// The completion marker is the authenticated encrypted manifest itself.
// Its independent subkey and versioned AAD separate it from live objects.
func (m manifest) protect(master []byte) ([]byte, error) {
	if !m.valid(m.Vault) {
		return nil, ErrSnapshot
	}
	data, err := json.Marshal(m)
	if err != nil || len(data) > manifestLimit {
		return nil, ErrSnapshot
	}
	defer clear(data)
	key, err := subkey(master, "FVBack01")
	if err != nil {
		return nil, err
	}
	defer clear(key)
	aad := []byte("FamilyVault/snapshot/1/" + m.Vault)
	out := make([]byte, 24+len(data)+16)
	rand.Read(out[:24])
	if seal(out[24:], nil, data, uint64(len(data)), aad, uint64(len(aad)), 0, out[:24], key) != 0 {
		return nil, ErrNative
	}
	return out, nil
}

func openManifest(b, master []byte, id string) (manifest, error) {
	var m manifest
	if len(b) <= 40 || len(b) > manifestLimit+40 {
		return m, ErrSnapshot
	}
	key, err := subkey(master, "FVBack01")
	if err != nil {
		return m, err
	}
	defer clear(key)
	plain := make([]byte, len(b)-40)
	defer clear(plain)
	aad := []byte("FamilyVault/snapshot/1/" + id)
	if unseal(plain, nil, 0, b[24:], uint64(len(b)-24), aad, uint64(len(aad)), b[:24], key) != 0 ||
		json.Unmarshal(plain, &m) != nil || !m.valid(id) {
		return manifest{}, ErrSnapshot
	}
	return m, nil
}
