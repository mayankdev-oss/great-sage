package main

import (
	"context"
	"testing"

	"github.com/mayankdev-oss/great-sage/internal/vault"
)

func TestPrivateFaceCommands(t *testing.T) {
	a := App{ctx: context.Background()}
	for _, session := range []string{"", "stale"} {
		for _, action := range []string{"enable", "disable", "next", "status", "retry"} {
			if _, err := a.FaceIndex(session, action); err != vault.ErrLocked {
				t.Fatal("accepted stale face command")
			}
		}
		if _, err := a.ChooseReference(session, ""); err != vault.ErrLocked {
			t.Fatal("opened picker while locked")
		}
		if err := a.ClearReference(session); err != vault.ErrLocked {
			t.Fatal(err)
		}
		if err := a.WrongPerson(session, "x", "y"); err != vault.ErrLocked {
			t.Fatal(err)
		}
		a.opened(&vault.Vault{}, "1")
	}
}
