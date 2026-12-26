package main

import (
	"errors"

	"github.com/mayankdev-oss/great-sage/internal/vault"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Paths come only from modal Windows dialogs. The caller can never choose
// which disk check to run or override recovery-key verification.
func (a *App) Backup(code string) (vault.Snapshot, error) {
	ctx, done, err := a.begin()
	if err != nil {
		return vault.Snapshot{}, err
	}
	defer done()
	if a.session == nil {
		return vault.Snapshot{}, vault.ErrLocked
	}
	root, err := a.pick(ctx, "Choose a backup folder on another physical disk")
	if err != nil {
		return vault.Snapshot{}, err
	}
	result, err := a.session.Backup(ctx, root, code)
	if errors.Is(err, vault.ErrLocked) {
		// Reopening the live catalog failed after freezing it for backup.
		a.session.Lock()
		a.review = reviewList{}
		a.session = nil
		a.generation = ""
		a.folder, a.code = "", ""
		runtime.EventsEmit(a.ctx, "locked")
	}
	if err != nil {
		return vault.Snapshot{}, publicError(err)
	}
	return result, nil
}

func (a *App) Restore(code string) (vault.Snapshot, error) {
	ctx, done, err := a.begin()
	if err != nil {
		return vault.Snapshot{}, err
	}
	defer done()
	if a.session != nil {
		return vault.Snapshot{}, errBusy
	}
	source, err := a.pick(ctx, "Select the FamilyVault snapshot containing complete.fv")
	if err != nil {
		return vault.Snapshot{}, err
	}
	dest, err := a.pick(ctx, "Select a new empty NTFS folder for the restored vault")
	if err != nil {
		return vault.Snapshot{}, err
	}
	result, err := vault.Restore(ctx, source, dest, code)
	if err != nil {
		return vault.Snapshot{}, publicError(err)
	}
	if ctx.Err() != nil {
		return vault.Snapshot{}, errCancel
	}
	// Restoring selects the folder but never grants a live session.
	a.folder, a.code = dest, ""
	return result, nil
}
