package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func makeVault(t *testing.T) (*Vault, string) {
	t.Helper()
	code := GenerateRecovery()
	v, err := Create(t.TempDir(), testPass, code, code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Lock)
	return v, code
}

func TestRecoveryAndLock(t *testing.T) {
	v, code := makeVault(t)
	root := v.root
	if _, err := Unlock(root, testPass); err != ErrBusy {
		t.Fatalf("second writer: %v", err)
	}
	if n, err := v.Count(); err != nil || n != "0" {
		t.Fatal("initial count", err)
	}
	v.Lock()
	if _, err := v.Count(); err != ErrLocked {
		t.Fatal("query after lock")
	}
	data, err := os.ReadFile(filepath.Join(root, "catalog.db"))
	if err != nil || len(data) == 0 || bytes.Contains(data, []byte("SQLite format")) || bytes.Contains(data, []byte("CREATE TABLE")) {
		t.Fatal("plaintext or missing database")
	}
	if _, err := Recover(root, code, "short"); err != ErrShort {
		t.Fatal("unsafe reset", err)
	}
	v, err = Unlock(root, testPass)
	if err != nil {
		t.Fatal(err)
	}
	v.Lock()
	v, err = Recover(root, code, testPass+" updated")
	if err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if _, err = Unlock(root, testPass); err == nil {
		t.Fatal("old password works")
	}
	v, err = Unlock(root, testPass+" updated")
	if err != nil {
		t.Fatal(err)
	}
	v.Lock()
	v, err = Recover(root, code, testPass)
	if err != nil {
		t.Fatal(err)
	}
	v.Lock()
	other, _ := makeVault(t)
	source := filepath.Join(other.root, "catalog.db")
	other.Lock()

	data, err = os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "catalog.db"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Unlock(root, testPass); err == nil {
		t.Fatal("foreign catalog accepted")
	}
}
