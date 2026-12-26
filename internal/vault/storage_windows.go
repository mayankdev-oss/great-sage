package vault

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

var ErrFolder = errors.New("choose a separate local NTFS folder without links or cloud sync")
var ErrEmpty = errors.New("choose an empty folder")
var ErrBusy = errors.New("vault already in use or not writable")

func inside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

func local(path string) bool {
	vol := filepath.VolumeName(path)
	if len(vol) != 2 || vol[1] != ':' || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	root, err := windows.UTF16PtrFromString(vol + "\\")
	if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return false
	}
	var fs [32]uint16
	if windows.GetVolumeInformation(root, nil, 0, nil, nil, nil, &fs[0], 32) != nil || windows.UTF16ToString(fs[:]) != "NTFS" {
		return false
	}
	for _, name := range []string{"OneDrive", "OneDriveCommercial", "OneDriveConsumer"} {
		if p := os.Getenv(name); p != "" && inside(p, path) {
			return false
		}
	}
	for p := path; p != filepath.Dir(p); p = filepath.Dir(p) {
		name, err := windows.UTF16PtrFromString(p)
		if err != nil {
			return false
		}
		a, err := windows.GetFileAttributes(name)
		const cloud = 0x40000 | 0x400000 // recall on open or data access
		if err != nil || a&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE|cloud) != 0 {
			return false
		}
	}
	return true
}

func checkRoot(path string, empty bool) error {
	if !local(path) {
		return ErrFolder
	}
	f, err := os.Open(path)
	if err != nil {
		return ErrFolder
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if err == nil && empty {
		return ErrEmpty
	}
	if err != nil && err != io.EOF {
		return ErrFolder
	}
	return nil
}

func exclusive(root string) (*os.File, error) {
	p := filepath.Join(root, "writer.lock")
	if _, err := os.Lstat(p); err == nil && !local(p) {
		return nil, ErrFolder
	}
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return nil, ErrFolder
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, ErrBusy
	}
	return os.NewFile(uintptr(h), p), nil
}

func publish(src, dst string, replace bool) error {
	a, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
	if replace {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	return windows.MoveFileEx(a, b, flags)
}
