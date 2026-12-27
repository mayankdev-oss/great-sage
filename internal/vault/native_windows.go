//go:build amd64

package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/mayankdev-oss/great-sage/internal/wincrt"
	"golang.org/x/sys/windows"
)

var ErrNative = errors.New("required storage library missing or invalid")
var loadOnce sync.Once
var loadErr error

// Initialize loads libraries only from the application's installation directory.
func Initialize() error {
	exe, err := os.Executable()
	if err != nil {
		return ErrNative
	}
	return initialize(filepath.Dir(exe))
}

func initialize(dir string) error {
	loadOnce.Do(func() {
		loadErr = ErrNative
		if !wincrt.Storage() || !loadDLL(dir, "libsodium.dll", "96d67b19ce1d28857feff5b58f59b817ffdca723d95d7338b39b765510e06de6", sodiumSymbols) || sodiumInit() < 0 {
			return
		}
		if !loadDLL(dir, "e_sqlcipher.dll", "895c0f5203352446f159d7780021b69b280dec6347c434c7a643ad6b7d0d883b", sqlSymbols) {
			return
		}
		loadErr = nil
	})
	return loadErr
}

func loadDLL(dir, name, digest string, symbols map[string]any) bool {
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	sum := sha256.Sum256(data)
	if err != nil || hex.EncodeToString(sum[:]) != digest {
		return false
	}
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return false
	}
	for symbol, target := range symbols {
		addr, err := windows.GetProcAddress(h, symbol)
		if err != nil {
			return false
		}
		purego.RegisterFunc(target, addr)
	}
	return true
}

var (
	sodiumInit func() int32
	pwhash     func([]byte, uint64, []byte, uint64, []byte, uint64, uintptr, int32) int32
	derive     func([]byte, uintptr, uint64, []byte, []byte) int32
	seal       func([]byte, *uint64, []byte, uint64, []byte, uint64, uintptr, []byte, []byte) int32
	unseal     func([]byte, *uint64, uintptr, []byte, uint64, []byte, uint64, []byte, []byte) int32
)

var sodiumSymbols = map[string]any{
	"sodium_init":                                &sodiumInit,
	"crypto_pwhash":                              &pwhash,
	"crypto_kdf_derive_from_key":                 &derive,
	"crypto_aead_xchacha20poly1305_ietf_encrypt": &seal,
	"crypto_aead_xchacha20poly1305_ietf_decrypt": &unseal,
}
