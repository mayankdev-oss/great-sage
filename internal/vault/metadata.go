package vault

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"time"

	"github.com/bep/imagemeta"
)

type metadata struct {
	day         string
	orientation int
}

// Preserve the camera's calendar day. Never convert to the PC's timezone
// or infer a missing capture date from file, edit or import timestamps.
func readMetadata(r io.ReadSeeker, format string) metadata {
	result := metadata{orientation: 1}
	kind := imagemeta.JPEG
	if format == "png" {
		kind = imagemeta.PNG
	}
	_, err := imagemeta.Decode(imagemeta.Options{
		R: r, ImageFormat: kind, Sources: imagemeta.EXIF,
		Warnf: func(string, ...any) {},
		HandleTag: func(tag imagemeta.TagInfo) error {
			switch tag.Tag {
			case "Orientation":
				n, err := strconv.Atoi(fmt.Sprint(tag.Value))
				if err == nil && n >= 1 && n <= 8 {
					result.orientation = n
				}
			case "DateTimeOriginal":
				s, ok := tag.Value.(string)
				if ok && len(s) >= 10 {
					t, err := time.Parse("2006:01:02", s[:10])
					if err == nil && t.Year() > 0 {
						result.day = t.Format(time.DateOnly)
					}
				}
			}
			return nil
		},
	})
	if err != nil {
		return metadata{orientation: 1}
	}
	return result
}

func (db catalog) initGallery() error {
	if err := db.exec("CREATE TABLE IF NOT EXISTS photo_info(object TEXT PRIMARY KEY REFERENCES objects(id) ON DELETE CASCADE, name TEXT NOT NULL, day TEXT NOT NULL, provenance TEXT NOT NULL, orientation INTEGER NOT NULL)"); err != nil {
		return err
	}
	// Recheck incomplete entries after a repair or restore.
	if err := db.exec("DELETE FROM photo_info WHERE provenance='unavailable'"); err != nil {
		return err
	}
	if err := db.exec("CREATE INDEX IF NOT EXISTS gallery_sources ON sources(object,relative)"); err != nil {
		return err
	}
	return db.exec("CREATE INDEX IF NOT EXISTS gallery_order ON photo_info(day DESC,name COLLATE NOCASE,object)")
}

func (db catalog) saveMetadata(id, relative string, m metadata) error {
	provenance := "unknown"
	if m.day != "" {
		provenance = "EXIF.DateTimeOriginal"
	}
	return db.exec("INSERT INTO photo_info VALUES(?,?,?,?,?)", id, filepath.Base(relative), m.day, provenance, strconv.Itoa(m.orientation))
}
