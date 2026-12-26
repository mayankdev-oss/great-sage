package vault

import (
	"encoding/binary"
	"errors"
	"path/filepath"

	"golang.org/x/sys/windows"
)

var ErrDisk = errors.New("choose an NTFS folder on a different physical disk with a verifiable disk number")

// IOCTL_VOLUME_GET_VOLUME_DISK_EXTENTS returns one DWORD, padding and
// DISK_EXTENT records. This pilot only accepts a single extent on x64.
// Multi-extent, inaccessible and ambiguous volumes fail closed.
func diskNumber(root string) (uint32, error) {
	volume := filepath.VolumeName(root)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(root) {
		return 0, ErrDisk
	}
	name, err := windows.UTF16PtrFromString(`\\.\` + volume)
	if err != nil {
		return 0, ErrDisk
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, ErrDisk
	}
	defer windows.CloseHandle(h)
	const getExtents = 0x00560000
	var data [32]byte
	var n uint32
	err = windows.DeviceIoControl(h, getExtents, nil, 0, &data[0], uint32(len(data)), &n, nil)
	if err != nil || n != uint32(len(data)) || binary.LittleEndian.Uint32(data[:4]) != 1 || binary.LittleEndian.Uint64(data[24:]) == 0 {
		return 0, ErrDisk
	}
	return binary.LittleEndian.Uint32(data[8:12]), nil
}

func differentDisks(a, b string) error {
	first, err := diskNumber(a)
	if err != nil {
		return ErrDisk
	}
	second, err := diskNumber(b)
	if err != nil || first == second {
		return ErrDisk
	}
	return nil
}
