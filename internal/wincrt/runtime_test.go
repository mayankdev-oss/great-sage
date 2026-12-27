package wincrt

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimePins(t *testing.T) {
	for _, f := range append(release.Storage, release.Inference...) {
		digest, err := hex.DecodeString(f.SHA256)
		if err != nil || len(digest) != sha256.Size || filepath.Base(f.Name) != f.Name {
			t.Fatal(f.Name)
		}
	}
	path := filepath.Join(t.TempDir(), "example.dll")
	expected := sha256.Sum256([]byte("fixture"))
	pin := hex.EncodeToString(expected[:])
	if verified(path, pin) {
		t.Fatal("accepted missing file")
	}
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if !verified(path, pin) || verified(path, release.Storage[0].SHA256) {
		t.Fatal("incorrect checksum verification")
	}
}
