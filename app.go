package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/mayankdev-oss/great-sage/internal/faces"
	"github.com/mayankdev-oss/great-sage/internal/vault"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var errBusy = errors.New("another operation is in progress")
var errCancel = errors.New("cancelled")

// ops protects the session. mu protects cancellation, including while a
// native picker or a large file is open. Never wait for ops holding mu.
type App struct {
	play         *playback
	screen       func(context.Context) (screenState, error)
	notifyLocked func()
	ctx          context.Context
	ops, mu      sync.Mutex
	last         time.Time
	cancel       context.CancelFunc
	locking      int
	session      *vault.Vault
	folder, code string
	generation   string
	review       reviewList
}

func (a *App) begin() (context.Context, func(), error) {
	return a.reserve(true)
}

func (a *App) reserve(active bool) (context.Context, func(), error) {
	return a.reserveMode(active, false)
}

func (a *App) reserveMode(active, playing bool) (context.Context, func(), error) {
	if !a.ops.TryLock() {
		return nil, nil, errBusy
	}
	a.mu.Lock()
	if (a.play != nil) != playing {
		a.mu.Unlock()
		a.ops.Unlock()
		return nil, nil, vault.ErrLocked
	}
	if a.cancel != nil || a.locking != 0 {
		a.mu.Unlock()
		a.ops.Unlock()
		return nil, nil, errBusy
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	if active {
		a.last = time.Now()
	}
	a.mu.Unlock()
	return ctx, func() {
		cancel()
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
		a.ops.Unlock()
	}, nil
}

func (a *App) Activity() {
	a.mu.Lock()
	a.last = time.Now()
	a.mu.Unlock()
}

func (a *App) Lock() { a.lock(true) }

func (a *App) lock(notify bool) { a.lockShow(notify, nil) }

func (a *App) lockShow(notify bool, expected *playback) {
	a.mu.Lock()
	if expected != nil && expected != a.play {
		a.mu.Unlock()
		return
	}
	a.locking++
	if a.cancel != nil {
		a.cancel()
	}
	a.last = time.Now()
	a.mu.Unlock()
	if notify && a.notifyLocked != nil {
		a.notifyLocked()
	}
	a.ops.Lock()
	defer a.ops.Unlock()
	if a.session != nil {
		a.session.Lock()
	}
	a.review = reviewList{}
	a.session = nil
	a.generation = ""
	a.folder, a.code = "", ""
	a.mu.Lock()
	if a.play != nil {
		close(a.play.stop)
		a.play = nil
	}
	a.locking--
	a.mu.Unlock()
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.screen = playbackScreen
	a.notifyLocked = func() { runtime.EventsEmit(a.ctx, "locked") }
	a.Activity()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		wasAvailable := true
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.mu.Lock()
				idle := a.expired(time.Now())
				a.mu.Unlock()
				available := desktopAvailable()
				if idle || (!available && wasAvailable) {
					a.Lock()
				}
				wasAvailable = available
			}
		}
	}()
}

// A modal picker can outlive the session. Keep the command reserved via
// cancel but release ops so Lock can dispose the catalog and keys now.
func (a *App) dialog(ctx context.Context, show func() (string, error)) (string, error) {
	a.ops.Unlock()
	result, err := show()
	a.ops.Lock()
	if ctx.Err() != nil {
		return "", errCancel
	}
	return result, err
}

func (a *App) pick(ctx context.Context, title string) (string, error) {
	return a.dialog(ctx, func() (string, error) {
		path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title, CanCreateDirectories: true})
		if err != nil || path == "" {
			return "", errCancel
		}
		return filepath.Clean(path), nil
	})
}

// The bridge receives a label only. No command accepts a path from the page.
func (a *App) Choose() (string, error) {
	ctx, done, err := a.begin()
	if err != nil {
		return "", err
	}
	defer done()
	if a.session != nil {
		return "", errBusy
	}
	folder, err := a.pick(ctx, "Select a local vault folder")
	if err != nil || ctx.Err() != nil {
		return "", errCancel
	}
	a.folder, a.code = folder, ""
	return filepath.Base(folder), nil
}

func (a *App) ShowRecovery() error {
	ctx, done, err := a.begin()
	if err != nil {
		return err
	}
	defer done()
	if a.folder == "" || a.session != nil {
		return vault.ErrLocked
	}
	if a.code == "" {
		a.code = vault.GenerateRecovery()
	}
	options := runtime.MessageDialogOptions{
		Title: "Family Vault • Recovery key", Type: runtime.InfoDialog,
		Message: "Write this key down and store it away from this PC. Anyone with it can open the entire vault.\n\n" + a.code + "\n\nEnter it in the next step. If you lose both credentials there is no reset.",
	}
	_, err = a.dialog(ctx, func() (string, error) { return runtime.MessageDialog(a.ctx, options) })
	if err != nil || ctx.Err() != nil {
		return errCancel
	}
	return nil
}

func publicError(err error) error {
	for _, known := range []error{vault.ErrNative, vault.ErrCatalog, vault.ErrCredential, vault.ErrShort, vault.ErrConfirm, vault.ErrObject, vault.ErrLocked, vault.ErrFolder, vault.ErrBusy, vault.ErrEmpty, vault.ErrSpace, vault.ErrCollision,
		vault.ErrDisk, vault.ErrReceipt, vault.ErrSnapshot, vault.ErrPhoto, vault.ErrFilter, vault.ErrConsent, vault.ErrQuery, vault.ErrReference, faces.ErrUnavailable, faces.ErrInference} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, context.Canceled) {
		return errCancel
	}
	return errors.New("operation failed. Check folder access and available space")
}

func (a *App) Open(mode, pass, code string) (Opened, error) {
	ctx, done, err := a.begin()
	if err != nil {
		return Opened{}, err
	}
	defer done()
	if a.folder == "" || a.session != nil {
		return Opened{}, vault.ErrLocked
	}
	var v *vault.Vault
	switch mode {
	case "create":
		if a.code == "" {
			return Opened{}, vault.ErrConfirm
		}
		v, err = vault.Create(a.folder, pass, a.code, code)
	case "unlock":
		v, err = vault.Unlock(a.folder, pass)
	case "recover":
		v, err = vault.Recover(a.folder, code, pass)
	default:
		return Opened{}, vault.ErrLocked
	}
	if err != nil {
		return Opened{}, publicError(err)
	}
	n, err := v.Count()
	if ctx.Err() != nil || err != nil {
		v.Lock()
		return Opened{}, vault.ErrLocked
	}
	return a.opened(v, n), nil
}

type Result struct {
	Photos string
	Report vault.Report
}

func (a *App) Transfer(export bool) (Result, error) {
	ctx, done, err := a.begin()
	if err != nil {
		return Result{}, err
	}
	defer done()
	if a.session == nil {
		return Result{}, vault.ErrLocked
	}
	title := "Select a folder to copy into the vault"
	if export {
		title = "Export readable photos into an empty folder"
	}
	path, err := a.pick(ctx, title)
	if err != nil || ctx.Err() != nil {
		return Result{}, errCancel
	}
	var r Result
	if export {
		r.Report, err = a.session.Export(ctx, path)
	} else {
		r.Report, err = a.session.Import(ctx, path)
	}
	if err != nil {
		return Result{}, publicError(err)
	}
	r.Photos, err = a.session.Count()
	if err != nil {
		return Result{}, publicError(err)
	}
	return r, nil
}
