package vault

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	ErrCredential = errors.New("invalid credential or damaged vault")
	ErrShort      = errors.New("use at least 15 characters")
	ErrConfirm    = errors.New("recovery key does not match")
)

// Version 1 uses a fixed-size, little-endian header. Reject other cost
// profiles before calling Argon2id, even when the disk is untrusted.
type profile struct {
	Magic       [4]byte
	ID          [16]byte
	Salt        [16]byte
	Passes, MiB uint32
}
type envelope struct {
	Nonce [24]byte
	Box   [48]byte
}
type fields struct {
	Profile            profile
	Password, Recovery envelope
}
type header struct {
	Fields fields
	MAC    [32]byte
}

func encode(v any) []byte {
	b, err := binary.Append(nil, binary.LittleEndian, v)
	if err != nil {
		panic(err)
	} // fixed-size internal types only
	return b
}

func subkey(master []byte, domain string) ([]byte, error) {
	out := make([]byte, 32)
	if len(master) != 32 || len(domain) != 8 || derive(out, 32, 1, []byte(domain), master) != 0 {
		return nil, ErrNative
	}
	return out, nil
}

func (p profile) password(pass string) ([]byte, error) {
	normalized := norm.NFC.Bytes([]byte(pass))
	defer clear(normalized)
	if !utf8.Valid(normalized) || utf8.RuneCount(normalized) < 15 {
		return nil, ErrShort
	}
	key := make([]byte, 32)
	// libsodium crypto_pwhash_ALG_ARGON2ID13
	if pwhash(key, 32, normalized, uint64(len(normalized)), p.Salt[:], uint64(p.Passes), uintptr(p.MiB)<<20, 2) != 0 {
		clear(key)
		return nil, ErrNative
	}
	return key, nil
}

var alphabet = base32.StdEncoding.WithPadding(base32.NoPadding)

func GenerateRecovery() string {
	secret := make([]byte, 35)
	defer clear(secret)
	rand.Read(secret[:32])
	sum := sha256.Sum256(secret[:32])
	copy(secret[32:], sum[:3])
	raw := alphabet.EncodeToString(secret)
	var groups []string
	for i := 0; i < len(raw); i += 7 {
		groups = append(groups, raw[i:i+7])
	}
	return strings.Join(groups, "-")
}

func recoveryKey(code string) ([]byte, error) {
	raw := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	if len(raw) != 56 {
		return nil, ErrCredential
	}
	secret, err := alphabet.DecodeString(raw)
	defer clear(secret)
	if err != nil || len(secret) != 35 {
		return nil, ErrCredential
	}
	sum := sha256.Sum256(secret[:32])
	if !hmac.Equal(sum[:3], secret[32:]) {
		return nil, ErrCredential
	}
	return subkey(secret[:32], "FVRecov1")
}

func (h *header) wrap(master, key []byte, slot byte, env *envelope) error {
	rand.Read(env.Nonce[:])
	aad := append(encode(h.Fields.Profile), slot)
	if seal(env.Box[:], nil, master, 32, aad, uint64(len(aad)), 0, env.Nonce[:], key) != 0 {
		return ErrNative
	}
	return nil
}

// Authenticate both envelopes so damage to the unused slot is detected too.
func (h *header) mac(master []byte) ([]byte, error) {
	key, err := subkey(master, "FVHead01")
	if err != nil {
		return nil, err
	}
	defer clear(key)
	m := hmac.New(sha256.New, key)
	m.Write(encode(h.Fields))
	return m.Sum(nil), nil
}

func (h *header) changePassword(master []byte, pass string) error {
	key, err := h.Fields.Profile.password(pass)
	if err != nil {
		return err
	}
	defer clear(key)
	if err = h.wrap(master, key, 1, &h.Fields.Password); err != nil {
		return err
	}
	tag, err := h.mac(master)
	copy(h.MAC[:], tag)
	return err
}

func newHeader(pass, code, confirmation string) (header, []byte, error) {
	var h header
	if !hmac.Equal([]byte(code), []byte(confirmation)) {
		return h, nil, ErrConfirm
	}
	key, err := recoveryKey(code)
	if err != nil {
		return h, nil, err
	}
	defer clear(key)
	p := &h.Fields.Profile
	p.Magic = [4]byte{'F', 'V', 'L', 1}
	p.Passes, p.MiB = 3, 64
	rand.Read(p.ID[:])
	rand.Read(p.Salt[:])
	master := make([]byte, 32)
	rand.Read(master)
	if err = h.wrap(master, key, 2, &h.Fields.Recovery); err == nil {
		err = h.changePassword(master, pass)
	}
	if err != nil {
		clear(master)
		return header{}, nil, err
	}
	return h, master, nil
}

func (h *header) open(input string, recovery bool) ([]byte, error) {
	p := h.Fields.Profile
	if p.Magic != [4]byte{'F', 'V', 'L', 1} || p.Passes != 3 || p.MiB != 64 {
		return nil, ErrCredential
	}
	env, slot := h.Fields.Password, byte(1)
	var key []byte
	var err error
	if recovery {
		env, slot = h.Fields.Recovery, 2
		key, err = recoveryKey(input)
	} else {
		key, err = p.password(input)
	}
	if err != nil {
		return nil, err
	}
	defer clear(key)
	aad := append(encode(p), slot)
	master := make([]byte, 32)
	if unseal(master, nil, 0, env.Box[:], 48, aad, uint64(len(aad)), env.Nonce[:], key) != 0 {
		clear(master)
		return nil, ErrCredential
	}
	tag, err := h.mac(master)
	if err != nil || !hmac.Equal(tag, h.MAC[:]) {
		clear(master)
		return nil, ErrCredential
	}
	return master, nil
}

func parseHeader(b []byte) (header, error) {
	var h header
	if len(b) != binary.Size(h) || binary.Read(bytes.NewReader(b), binary.LittleEndian, &h) != nil {
		return h, ErrCredential
	}
	return h, nil
}
