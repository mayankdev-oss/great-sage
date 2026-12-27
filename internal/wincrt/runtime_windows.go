// Package wincrt loads the offline build's private Visual C++ libraries in
// dependency order. Never expand the process DLL search path to include CWD.
package wincrt

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/windows"
)

//go:embed files.json
var manifest []byte

type file struct{ Name, SHA256 string }

var release struct{ Storage, Inference []file }

func init() {
	if json.Unmarshal(manifest, &release) != nil || len(release.Storage) != 1 || len(release.Inference) != 3 {
		panic("invalid runtime manifest")
	}
}

func verified(path, digest string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return false
	}
	data, err := os.ReadFile(path)
	sum := sha256.Sum256(data)
	return err == nil && hex.EncodeToString(sum[:]) == digest
}

func load(files []file) bool {
	if !bundled {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	for _, f := range files {
		path := filepath.Join(filepath.Dir(exe), f.Name)
		if !verified(path, f.SHA256) {
			return false
		}
		// Retain each module for the process lifetime. Its dependencies are
		// either already loaded or system components supplied by Windows.
		if _, err = windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
			return false
		}
	}
	return true
}

var Storage = sync.OnceValue(func() bool { return load(release.Storage) })
var Inference = sync.OnceValue(func() bool { return Storage() && load(release.Inference) })
