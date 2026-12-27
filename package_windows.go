package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mayankdev-oss/great-sage/internal/faces"
	"github.com/mayankdev-oss/great-sage/internal/vault"
	"github.com/wailsapp/go-webview2/webviewloader"
)

func webViewReady() bool {
	version, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	return err == nil && version != "" && version != "0.0.0.0"
}

type packageFile struct {
	Name   string
	Bytes  int64
	SHA256 string
}

func fileMatches(dir string, item packageFile) bool {
	if !filepath.IsLocal(item.Name) || filepath.Base(item.Name) != item.Name || item.Bytes <= 0 {
		return false
	}
	path := filepath.Join(dir, item.Name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != item.Bytes {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	digest := sha256.New()
	n, err := io.Copy(digest, f)
	return err == nil && n == item.Bytes && strings.EqualFold(hex.EncodeToString(digest.Sum(nil)), item.SHA256)
}

// The installer pins the manifest separately from the extracted files.
// This checks consistency, not publisher identity.
func verifyFiles(dir, pin string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "release.json"))
	sum := sha256.Sum256(data)
	if err != nil || !strings.EqualFold(pin, hex.EncodeToString(sum[:])) {
		return false
	}
	var manifest struct{ Files []packageFile }
	if json.Unmarshal(data, &manifest) != nil {
		return false
	}
	seen := make(map[string]bool)
	for _, file := range manifest.Files {
		key := strings.ToLower(file.Name)
		if seen[key] || !fileMatches(dir, file) {
			return false
		}
		seen[key] = true
	}
	return seen["familyvault.exe"] && seen["face-assets.json"] && seen["notices.txt"]
}

// Check packaged native dependencies without opening a vault or reading photos.
func verifyPackage(pin string) int {
	exe, err := os.Executable()
	if err != nil || !verifyFiles(filepath.Dir(exe), pin) {
		return 11
	}
	if !webViewReady() {
		return 12
	}
	if vault.Initialize() != nil {
		return 13
	}
	engine, err := faces.Open()
	if err != nil {
		return 14
	}
	engine.Close()
	return 0
}
