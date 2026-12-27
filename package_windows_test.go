package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPackageVerification(t *testing.T) {
	dir := t.TempDir()
	var files []packageFile
	for _, name := range []string{"FamilyVault.exe", "face-assets.json", "NOTICES.txt", "model.onnx"} {
		data := []byte(name)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(data)
		files = append(files, packageFile{name, int64(len(data)), hex.EncodeToString(hash[:])})
	}
	manifest, _ := json.Marshal(map[string]any{"files": files})
	if err := os.WriteFile(filepath.Join(dir, "release.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(manifest)
	pin := hex.EncodeToString(sum[:])
	if !verifyFiles(dir, pin) || verifyFiles(dir, "bad") {
		t.Fatal("manifest pin")
	}
	if err := os.WriteFile(filepath.Join(dir, "model.onnx"), []byte("model.onnX"), 0600); err != nil {
		t.Fatal(err)
	}
	if verifyFiles(dir, pin) {
		t.Fatal("model corruption missed")
	}
	if err := os.Remove(filepath.Join(dir, "model.onnx")); err != nil {
		t.Fatal(err)
	}
	if verifyFiles(dir, pin) {
		t.Fatal("missing model")
	}
}
