package main

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/mayankdev-oss/great-sage/internal/vault"
)

func TestLockedCommands(t *testing.T) {
	a := App{ctx: context.Background()}
	if _, err := a.Open("unlock", "pass", ""); err != vault.ErrLocked {
		t.Fatal(err)
	}
	if err := a.ShowRecovery(); err != vault.ErrLocked {
		t.Fatal(err)
	}
	if _, err := a.Transfer(false); err != vault.ErrLocked {
		t.Fatal(err)
	}
	if _, err := a.Transfer(true); err != vault.ErrLocked {
		t.Fatal(err)
	}
	ctx, done, err := a.begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = a.begin(); err != errBusy {
		t.Fatal("concurrent operation allowed")
	}
	done()
	if ctx.Err() != context.Canceled {
		t.Fatal("context still active")
	}
}

func TestPrivateErrorBoundary(t *testing.T) {
	original := &os.PathError{Op: "open", Path: "sensitive.jpg", Err: errors.New("data")}
	if publicError(original).Error() != "operation failed. Check folder access and available space" {
		t.Fatal("path leaked")
	}
	if publicError(context.Canceled) != errCancel {
		t.Fatal("cancel translation")
	}
}
