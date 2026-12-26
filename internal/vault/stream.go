package vault

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
)

var ErrObject = errors.New("encrypted photo is incomplete or damaged")

const (
	chunkSize = 1 << 20
	overhead  = 17
	final     = 3
)

var (
	stateBytes func() uintptr
	initPush   func([]byte, []byte, []byte) int32
	initPull   func([]byte, []byte, []byte) int32
	push       func([]byte, []byte, *uint64, []byte, uint64, []byte, uint64, byte) int32
	pull       func([]byte, []byte, *uint64, *byte, []byte, uint64, []byte, uint64) int32
)

func init() {
	const prefix = "crypto_secretstream_xchacha20poly1305_"
	for name, target := range map[string]any{
		"statebytes": &stateBytes, "init_push": &initPush, "init_pull": &initPull,
		"push": &push, "pull": &pull,
	} {
		sodiumSymbols[prefix+name] = target
	}
}

type object struct {
	id, format, digest string
	size               int64
}

func (v *Vault) aad(o object, seq uint64) []byte {
	return binary.BigEndian.AppendUint64([]byte("FV1/"+v.id+"/"+o.id+"/"+o.format+"/"), seq)
}

// Use an empty, authenticated final record even at an exact chunk boundary.
func (v *Vault) encrypt(ctx context.Context, o *object, src io.Reader, dst io.Writer) error {
	state := make([]byte, stateBytes())
	defer clear(state)
	header := make([]byte, 24)
	if initPush(state, header, v.objectKey) != 0 {
		return ErrNative
	}
	if _, err := dst.Write(header); err != nil {
		return err
	}
	sum := sha256.New()
	buf := make([]byte, chunkSize)
	defer clear(buf)
	frame := make([]byte, 4+chunkSize+overhead)
	for seq := uint64(0); ; seq++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := io.ReadFull(src, buf)
		tag := byte(0)
		if err == io.EOF {
			tag = final
		} else if err != nil && err != io.ErrUnexpectedEOF {
			return err
		}
		sum.Write(buf[:n])
		o.size += int64(n)
		aad := v.aad(*o, seq)
		if push(state, frame[4:], nil, buf, uint64(n), aad, uint64(len(aad)), tag) != 0 {
			return ErrNative
		}
		binary.BigEndian.PutUint32(frame, uint32(n+overhead))
		if _, err := dst.Write(frame[:4+n+overhead]); err != nil {
			return err
		}
		if tag == final {
			break
		}
	}
	o.digest = hex.EncodeToString(sum.Sum(nil))
	return nil
}

func (v *Vault) decrypt(ctx context.Context, o object, src io.Reader, dst io.Writer) error {
	state := make([]byte, stateBytes())
	defer clear(state)
	header := make([]byte, 24)
	if _, err := io.ReadFull(src, header); err != nil || initPull(state, header, v.objectKey) != 0 {
		return ErrObject
	}
	buf := make([]byte, chunkSize)
	defer clear(buf)
	frame := make([]byte, chunkSize+overhead)
	sum := sha256.New()
	var total int64
	for seq := uint64(0); ; seq++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var size uint32
		if binary.Read(src, binary.BigEndian, &size) != nil || size < overhead || size > uint32(len(frame)) {
			return ErrObject
		}
		if _, err := io.ReadFull(src, frame[:size]); err != nil {
			return ErrObject
		}
		aad := v.aad(o, seq)
		var tag byte
		if pull(state, buf, nil, &tag, frame, uint64(size), aad, uint64(len(aad))) != 0 {
			return ErrObject
		}
		n := size - overhead
		if tag == final {
			_, err := io.ReadFull(src, frame[:1])
			if n != 0 || err != io.EOF || total != o.size || hex.EncodeToString(sum.Sum(nil)) != o.digest {
				return ErrObject
			}
			return nil
		}
		total += int64(n)
		if tag != 0 || n == 0 || total > o.size {
			return ErrObject
		}
		sum.Write(buf[:n])
		if _, err := dst.Write(buf[:n]); err != nil {
			return err
		}
	}
}
