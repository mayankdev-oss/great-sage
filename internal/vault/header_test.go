package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := filepath.Abs("../../native")
	if err != nil || initialize(dir) != nil {
		panic("run scripts/native.ps1 first")
	}
	os.Exit(m.Run())
}

const testPass = "a long disposable password é"

func TestSlots(t *testing.T) {
	code := GenerateRecovery()
	if _, _, err := newHeader(testPass, code, ""); err != ErrConfirm {
		t.Fatal("missing re-entry accepted")
	}
	if _, _, err := newHeader("short", code, code); err != ErrShort {
		t.Fatal("short passphrase")
	}
	h, master, err := newHeader(testPass, code, code)
	if err != nil {
		t.Fatal(err)
	}
	h, err = parseHeader(encode(h))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		s               string
		recovery, valid bool
	}{
		{"a long disposable password e\u0301", false, true}, {code, true, true},
		{testPass + "!", false, false}, {GenerateRecovery(), true, false}, {code[:40], true, false},
	} {
		got, err := h.open(c.s, c.recovery)
		if (err == nil) != c.valid || bytes.Equal(got, master) != c.valid {
			t.Fatal("unexpected unlock result")
		}
	}
	h.Fields.Password.Box[0] ^= 1
	if _, err = h.open(code, true); err == nil {
		t.Fatal("unused slot was altered")
	}
	h.Fields.Profile.MiB = 1 << 30
	if _, err = h.open(testPass, false); err == nil {
		t.Fatal("unsafe cost accepted")
	}
}
