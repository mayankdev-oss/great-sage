package vault

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Two IFDs with orientation, an Exif pointer and DateTimeOriginal.
func fixtureExif(date string, orientation uint16) []byte {
	var b bytes.Buffer
	b.WriteString("II")
	put := func(n any) { binary.Write(&b, binary.LittleEndian, n) }
	put(uint16(42))
	put(uint32(8))
	put(uint16(2))
	put(uint16(0x0112))
	put(uint16(3))
	put(uint32(1))
	put(uint32(orientation))
	put(uint16(0x8769))
	put(uint16(4))
	put(uint32(1))
	put(uint32(38))
	put(uint32(0))
	put(uint16(1))
	put(uint16(0x9003))
	put(uint16(2))
	put(uint32(20))
	put(uint32(56))
	put(uint32(0))
	b.WriteString(date + " 23:54:00\x00")
	return b.Bytes()
}

func galleryImage(format, date string, orientation uint16) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 4), uint8(y * 8), 0, 255})
		}
	}
	var b bytes.Buffer
	ex := fixtureExif(date, orientation)
	if format == "jpeg" {
		jpeg.Encode(&b, img, nil)
		payload := append([]byte("Exif\x00\x00"), ex...)
		header := binary.BigEndian.AppendUint16([]byte{255, 216, 255, 225}, uint16(len(payload)+2))
		return append(append(header, payload...), b.Bytes()[2:]...)
	}
	png.Encode(&b, img)
	payload := append([]byte("eXIf"), ex...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(ex)))
	chunk = append(chunk, payload...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(payload))
	return append(append(bytes.Clone(b.Bytes()[:33]), chunk...), b.Bytes()[33:]...)
}

func TestCaptureMetadata(t *testing.T) {
	for _, format := range []string{"jpeg", "png"} {
		for _, test := range []struct {
			date, want            string
			orientation, rotation int
		}{
			{"2024:02:29", "2024-02-29", 6, 6},
			{"2023:02:29", "", 3, 3},
			{"2021:12:31", "2021-12-31", 11, 1},
			{"0000:00:00", "", 1, 1},
		} {
			b := galleryImage(format, test.date, uint16(test.orientation))
			got := readMetadata(bytes.NewReader(b), format)
			if got.day != test.want || got.orientation != test.rotation {
				t.Fatalf("%s %s got %+v", format, test.date, got)
			}
			for n := 0; n < min(len(b), 100); n++ {
				readMetadata(bytes.NewReader(b[:n]), format)
			}
		}
	}
}

func TestEncryptedCaptureIndex(t *testing.T) {
	v, _ := makeVault(t)
	src := t.TempDir()
	name := "unique-private-name.jpg"
	data := galleryImage("jpeg", "1998:08:13", 6)
	if err := os.WriteFile(filepath.Join(src, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	if r, err := v.Import(context.Background(), src); err != nil || r.Verified != 1 {
		t.Fatal(r, err)
	}
	rows, err := v.db.query("SELECT name,day,provenance,orientation FROM photo_info")
	if err != nil || len(rows) != 1 || !slices.Equal(rows[0], []string{name, "1998-08-13", "EXIF.DateTimeOriginal", "6"}) {
		t.Fatal(rows, err)
	}
	db := filepath.Join(v.root, "catalog.db")
	v.Lock()
	content, err := os.ReadFile(db)
	if err != nil || bytes.Contains(content, []byte(name)) || bytes.Contains(content, []byte("1998-08-13")) {
		t.Fatal("exposed metadata")
	}
}
