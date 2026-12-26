package vault

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"strconv"

	"github.com/disintegration/imaging"
	"golang.org/x/image/draw"
)

type DisplayImage struct {
	Mime string
	Data string
}

const previewEdge = 480
const previewLimit = 1 << 20
const viewerLimit = 16 << 20

var errDisplayLimit = errors.New("display image too large")

type imageBuffer struct {
	ctx   context.Context
	buf   bytes.Buffer
	limit int
}

func (w *imageBuffer) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > w.limit-w.buf.Len() {
		return 0, errDisplayLimit
	}
	return w.buf.Write(p)
}

// Decode only a complete authenticated object belonging to this catalog.
// Original file bytes, EXIF (including GPS) and source paths stay in Go.
func (v *Vault) ReadPhoto(ctx context.Context, id string, full bool) (DisplayImage, error) {
	img, format, err := v.decodePhoto(ctx, id)
	if err != nil {
		return DisplayImage{}, err
	}
	if !full {
		img = thumbnail(img)
	}
	return display(ctx, img, full, format == "png")
}

func (v *Vault) decodePhoto(ctx context.Context, id string) (image.Image, string, error) {
	if v.db == 0 {
		return nil, "", ErrLocked
	}
	if !hexID(id, 32) {
		return nil, "", ErrPhoto
	}
	rows, err := v.db.query("SELECT format,digest,bytes,orientation FROM objects JOIN photo_info ON object=id WHERE id=? AND provenance<>'unavailable'", id)
	if err != nil {
		return nil, "", err
	}
	if len(rows) != 1 {
		return nil, "", ErrPhoto
	}
	r := rows[0]
	n, err := strconv.ParseInt(r[2], 10, 64)
	if err != nil {
		return nil, "", ErrCatalog
	}
	orientation, err := strconv.Atoi(r[3])
	if err != nil || orientation < 1 || orientation > 8 {
		return nil, "", ErrCatalog
	}
	data, err := v.original(ctx, object{id, r[0], r[1], n})
	if err != nil {
		return nil, "", err
	}
	defer clear(data)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != r[0] || !validDimensions(cfg) {
		return nil, "", ErrPhoto
	}
	img, _, err := image.Decode(jobReader{ctx, bytes.NewReader(data)})
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if err != nil {
		return nil, "", ErrPhoto
	}
	return orient(img, orientation), format, nil
}

func validDimensions(cfg image.Config) bool {
	return cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 20000 && cfg.Height <= 20000 && cfg.Width*cfg.Height <= 32_000_000
}

func thumbnail(src image.Image) image.Image {
	b := src.Bounds()
	edge := max(b.Dx(), b.Dy())
	if edge <= previewEdge {
		return src
	}
	size := image.Rect(0, 0, max(1, b.Dx()*previewEdge/edge), max(1, b.Dy()*previewEdge/edge))
	dst := image.NewNRGBA(size)
	draw.ApproxBiLinear.Scale(dst, size, src, b, draw.Src, nil)
	return dst
}

func orient(src image.Image, n int) image.Image {
	switch n {
	case 2:
		return imaging.FlipH(src)
	case 3:
		return imaging.Rotate180(src)
	case 4:
		return imaging.FlipV(src)
	case 5:
		return imaging.Transpose(src)
	case 6:
		return imaging.Rotate270(src)
	case 7:
		return imaging.Transverse(src)
	case 8:
		return imaging.Rotate90(src)
	}
	return src
}

// Preserve pixel dimensions in the viewer. Use a lossless PNG when it
// fits, otherwise lower JPEG quality to stay within the bridge budget.
func display(ctx context.Context, img image.Image, full, lossless bool) (DisplayImage, error) {
	w := imageBuffer{ctx: ctx, limit: previewLimit}
	if full {
		w.limit = viewerLimit
	}
	defer func() { clear(w.buf.Bytes()) }()
	mime := "image/jpeg"
	var err error
	if lossless {
		mime = "image/png"
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		err = enc.Encode(&w, img)
	}
	if !lossless || errors.Is(err, errDisplayLimit) {
		mime = "image/jpeg"
		qualities := []int{85}
		if full {
			qualities = []int{94, 80, 60, 40}
		}
		for _, quality := range qualities {
			clear(w.buf.Bytes())
			w.buf.Reset()
			err = jpeg.Encode(&w, img, &jpeg.Options{Quality: quality})
			if !errors.Is(err, errDisplayLimit) {
				break
			}
		}
	}
	if ctx.Err() != nil {
		return DisplayImage{}, ctx.Err()
	}
	if err != nil {
		return DisplayImage{}, ErrPhoto
	}
	return DisplayImage{mime, base64.StdEncoding.EncodeToString(w.buf.Bytes())}, nil
}
