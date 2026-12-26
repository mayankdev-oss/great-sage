package main

import (
	"github.com/mayankdev-oss/great-sage/internal/vault"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Each "next" consumes at most one image. A pause stops scheduling these
// requests. All calls share the gallery's one-command and session guards.
func (a *App) FaceIndex(session, action string) (vault.FaceProgress, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return vault.FaceProgress{}, err
	}
	defer done()
	var p vault.FaceProgress
	switch action {
	case "status":
		p, err = a.session.FaceStatus()
	case "enable":
		p, err = a.session.SetFaceConsent(true)
	case "disable":
		p, err = a.session.SetFaceConsent(false)
	case "next":
		p, err = a.session.IndexNext(ctx)
	case "retry":
		p, err = a.session.RetryFaces()
	default:
		return vault.FaceProgress{}, vault.ErrConsent
	}
	if ctx.Err() != nil {
		return vault.FaceProgress{}, vault.ErrLocked
	}
	if err != nil {
		return vault.FaceProgress{}, publicError(err)
	}
	return p, nil
}

// Empty ID requests a native file picker. A nonempty ID must be an opaque
// vault object. The page cannot submit a filesystem path.
func (a *App) ChooseReference(session, id string) (vault.Reference, error) {
	ctx, done, err := a.galleryRead(session)
	if err != nil {
		return vault.Reference{}, err
	}
	defer done()
	state, err := a.session.FaceStatus()
	if err != nil {
		return vault.Reference{}, publicError(err)
	}
	if !state.Enabled {
		return vault.Reference{}, vault.ErrConsent
	}
	a.session.ClearReference()
	var ref vault.Reference
	if id != "" {
		ref, err = a.session.ReferencePhoto(ctx, id)
	} else {
		var path string
		path, err = a.dialog(ctx, func() (string, error) {
			return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
				Title:   "Choose a local reference photo",
				Filters: []runtime.FileFilter{{DisplayName: "JPEG or PNG", Pattern: "*.jpg;*.jpeg;*.png"}},
			})
		})
		if ctx.Err() != nil || path == "" || err != nil {
			return vault.Reference{}, errCancel
		}
		ref, err = a.session.ReferenceFile(ctx, path)
	}
	if ctx.Err() != nil {
		return vault.Reference{}, vault.ErrLocked
	}
	if err != nil {
		return vault.Reference{}, publicError(err)
	}
	return ref, nil
}

func (a *App) ClearReference(session string) error {
	_, done, err := a.galleryRead(session)
	if err != nil {
		return err
	}
	defer done()
	a.session.ClearReference()
	return nil
}

func (a *App) WrongPerson(session, handle, id string) error {
	_, done, err := a.galleryRead(session)
	if err != nil {
		return err
	}
	defer done()
	if err = a.session.WrongPerson(handle, id); err != nil {
		return publicError(err)
	}
	return nil
}
