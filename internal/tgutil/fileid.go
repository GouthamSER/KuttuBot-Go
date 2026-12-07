// Package tgutil has pure helpers (no Telegram library): file id codec and HTML -> entities.
package tgutil

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
)

// File types as used in the stored ids (same numbers Pyrogram used).
const (
	TypeVideo    = 4
	TypeDocument = 5
	TypeAudio    = 9
)

// FileRef is the part of a document we need to send it again.
type FileRef struct {
	Type       int
	DC         int
	ID         int64
	AccessHash int64
}

// EncodeFileID makes the id stored in Mongo (identical to the old Python unpack_new_file_id output).
func EncodeFileID(f FileRef) string {
	raw := make([]byte, 24)
	binary.LittleEndian.PutUint32(raw[0:], uint32(int32(f.Type)))
	binary.LittleEndian.PutUint32(raw[4:], uint32(int32(f.DC)))
	binary.LittleEndian.PutUint64(raw[8:], uint64(f.ID))
	binary.LittleEndian.PutUint64(raw[16:], uint64(f.AccessHash))
	raw = append(raw, 22, 4)
	var out []byte
	n := 0
	for _, b := range raw {
		if b == 0 {
			n++
			continue
		}
		if n > 0 {
			out = append(out, 0, byte(n))
			n = 0
		}
		out = append(out, b)
	}
	return base64.RawURLEncoding.EncodeToString(out)
}

func b64dec(s string) ([]byte, error) {
	for len(s)%4 != 0 {
		s += "="
	}
	return base64.URLEncoding.DecodeString(s)
}

// DecodeFileID reverses EncodeFileID.
func DecodeFileID(s string) (FileRef, error) {
	b, err := b64dec(s)
	if err != nil {
		return FileRef{}, err
	}
	var raw []byte
	for i := 0; i < len(b); i++ {
		if b[i] == 0 {
			if i+1 >= len(b) {
				return FileRef{}, errors.New("bad file id")
			}
			for k := 0; k < int(b[i+1]); k++ {
				raw = append(raw, 0)
			}
			i++
			continue
		}
		raw = append(raw, b[i])
	}
	if len(raw) < 26 {
		return FileRef{}, errors.New("short file id")
	}
	raw = raw[:len(raw)-2] // version suffix
	typ := int32(binary.LittleEndian.Uint32(raw[0:]))
	dc := int(int32(binary.LittleEndian.Uint32(raw[4:])))
	pos := 8
	const refFlag, webFlag = 1 << 25, 1 << 24
	if typ&webFlag != 0 {
		return FileRef{}, errors.New("web file id")
	}
	if typ&refFlag != 0 { // Pyrogram's full id carries a file_reference (TL bytes): skip it
		if pos >= len(raw) {
			return FileRef{}, errors.New("bad file id")
		}
		n, hdr := int(raw[pos]), 1
		if n == 254 {
			if pos+4 > len(raw) {
				return FileRef{}, errors.New("bad file id")
			}
			n, hdr = int(raw[pos+1])|int(raw[pos+2])<<8|int(raw[pos+3])<<16, 4
		}
		total := hdr + n
		for total%4 != 0 {
			total++
		}
		pos += total
	}
	if pos+16 > len(raw) {
		return FileRef{}, errors.New("short file id")
	}
	return FileRef{
		Type:       int(typ &^ (refFlag | webFlag)),
		DC:         dc,
		ID:         int64(binary.LittleEndian.Uint64(raw[pos:])),
		AccessHash: int64(binary.LittleEndian.Uint64(raw[pos+8:])),
	}, nil
}

// EncodeFileRef / DecodeFileRef: file_reference bytes <-> stored base64 (no padding).
func EncodeFileRef(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
func DecodeFileRef(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	return b64dec(s)
}

// FileTypeName maps the stored file_type string to the number.
func FileTypeNum(name string) int {
	switch name {
	case "video":
		return TypeVideo
	case "audio":
		return TypeAudio
	}
	return TypeDocument
}
