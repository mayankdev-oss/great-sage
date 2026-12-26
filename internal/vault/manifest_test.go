package vault

import (
	"bytes"
	"crypto/rand"
	"reflect"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	master := make([]byte, 32)
	rand.Read(master)
	hash := strings.Repeat("a", 64)
	m := manifest{Vault: hash[:32], Generation: strings.Repeat("b", 32), Files: []fileRecord{
		{snapshotHeader, 1, hash}, {"catalog.db", 10, hash}, {"objects/" + hash[:32] + ".fv", 50, hash},
	}}
	b, err := m.protect(master)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(m.Generation)) {
		t.Fatal("exposed generation")
	}
	got, err := openManifest(b, master, m.Vault)
	if err != nil || !reflect.DeepEqual(got, m) {
		t.Fatal("manifest roundtrip", err)
	}
	if _, err = openManifest(b, master, m.Generation); err == nil {
		t.Fatal("wrong vault")
	}
	if _, err = openManifest(b, make([]byte, 32), m.Vault); err == nil {
		t.Fatal("wrong master")
	}
	for _, bad := range [][]byte{b[:40], b[:len(b)-1], append(bytes.Clone(b), 0)} {
		if _, err = openManifest(bad, master, m.Vault); err == nil {
			t.Fatal("invalid length")
		}
	}
	b[31] ^= 1
	if _, err = openManifest(b, master, m.Vault); err == nil {
		t.Fatal("altered ciphertext")
	}
	m.Files = append(m.Files, m.Files[2])
	if m.valid(m.Vault) {
		t.Fatal("duplicate object")
	}
	m.Files = m.Files[:3]
	for _, s := range []string{"../header.fv", "objects/../x.fv", "objects/" + strings.Repeat(".", 32) + ".fv", "C:/Windows"} {
		m.Files[2].Name = s
		if m.valid(m.Vault) {
			t.Fatal("invalid object name")
		}
	}
}

func TestDiskGuard(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	if n, err := diskNumber(a); err != nil {
		t.Log("unknown volume must fail closed")
	} else {
		t.Log("Windows returned disk number", n)
	}
	if differentDisks(a, b) != ErrDisk || differentDisks(a, "relative") != ErrDisk {
		t.Fatal("unproven independence")
	}
}
