package vault

import (
	"context"
	"os"
	"path/filepath"
)

// Restore reads only authenticated entries and never opens the backup for
// writing. The new folder becomes a vault only when header.fv is published.
// An interruption can leave ciphertext, but cannot publish a partial vault.
func Restore(ctx context.Context, source, destination, code string) (Snapshot, error) {
	if err := Initialize(); err != nil {
		return Snapshot{}, err
	}
	if !separate(source, destination) {
		return Snapshot{}, ErrFolder
	}
	if err := checkRoot(source, false); err != nil {
		return Snapshot{}, err
	}
	if err := checkRoot(destination, true); err != nil {
		return Snapshot{}, err
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	marker, err := readMarker(filepath.Join(source, completionFile))
	if err != nil {
		return Snapshot{}, err
	}
	id, master, err := openRecovery(source, snapshotHeader, code)
	if err != nil {
		return Snapshot{}, err
	}
	defer clear(master)
	m, err := openManifest(marker, master, id)
	if err != nil {
		return Snapshot{}, err
	}
	if err = ctx.Err(); err != nil {
		return Snapshot{}, err
	}

	// Reserve the empty folder against other vault commands before the first copy.
	writer, err := exclusive(destination)
	if err != nil {
		return Snapshot{}, err
	}
	defer writer.Close()
	if err = os.Mkdir(filepath.Join(destination, "objects"), 0700); err != nil {
		return Snapshot{}, err
	}
	buf := make([]byte, chunkSize)
	for _, want := range m.Files {
		if err = ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		path := filepath.Join(source, want.Name)
		got, err := copyRecord(ctx, path, destination, want.Name, buf, want.Size)
		if err != nil {
			return Snapshot{}, err
		}
		if got != want {
			return Snapshot{}, ErrSnapshot
		}
	}
	if err = m.verify(ctx, destination, code, nil); err != nil {
		return Snapshot{}, err
	}
	if err = ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if err = publish(filepath.Join(destination, snapshotHeader), filepath.Join(destination, "header.fv"), false); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{filepath.Base(destination), len(m.Files) - 2}, nil
}
