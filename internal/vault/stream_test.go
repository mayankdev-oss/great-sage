package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"testing"
)

func TestObjects(t *testing.T) {
	v := Vault{id: "vault", objectKey: make([]byte, 32)}
	rand.Read(v.objectKey)
	for _, n := range []int{1, chunkSize, chunkSize + 17} {
		original := make([]byte, n)
		rand.Read(original)
		o := object{id: "object", format: "jpeg"}
		var enc, out bytes.Buffer
		ctx := context.Background()
		if err := v.encrypt(ctx, &o, bytes.NewReader(original), &enc); err != nil {
			t.Fatal(err)
		}
		b := enc.Bytes()
		if err := v.decrypt(ctx, o, bytes.NewReader(b), &out); err != nil || !bytes.Equal(out.Bytes(), original) {
			t.Fatal("round trip", err)
		}
		swapped := o
		swapped.id = "another"
		if v.decrypt(ctx, swapped, bytes.NewReader(b), io.Discard) == nil {
			t.Fatal("swapped object")
		}
		for _, bad := range [][]byte{b[:23], b[:len(b)-21], b[:len(b)-1], append(bytes.Clone(b), 0)} {
			if v.decrypt(ctx, o, bytes.NewReader(bad), io.Discard) == nil {
				t.Fatal("bad framing")
			}
		}
		b[28] ^= 1
		if v.decrypt(ctx, o, bytes.NewReader(b), io.Discard) == nil {
			t.Fatal("changed data")
		}
	}
}
