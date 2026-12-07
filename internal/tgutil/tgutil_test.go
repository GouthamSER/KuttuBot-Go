package tgutil

import (
	"encoding/base64"
	"testing"
)

func TestFileID(t *testing.T) {
	f := FileRef{Type: TypeVideo, DC: 5, ID: 5456789012345678, AccessHash: -1234567890123456789}
	id := EncodeFileID(f)
	g, err := DecodeFileID(id)
	if err != nil || g != f {
		t.Fatalf("%v %+v %+v", err, g, f)
	}
	// ids with zero bytes
	f2 := FileRef{Type: TypeDocument, DC: 2, ID: 1 << 40, AccessHash: 0}
	g2, err := DecodeFileID(EncodeFileID(f2))
	if err != nil || g2 != f2 {
		t.Fatalf("%v %+v", err, g2)
	}
}

func TestHTML(t *testing.T) {
	txt, es := ParseHTML(`<b>Hi 😀</b> <a href="https://x.y?a=1&amp;b=2">link</a> &lt;ok&gt; <code>x</code>`)
	if txt != "Hi 😀 link <ok> x" {
		t.Fatal(txt)
	}
	if len(es) != 3 || es[0].Kind != "bold" || es[0].Offset != 0 || es[0].Length != 5 {
		t.Fatalf("%+v", es)
	}
	if es[1].URL != "https://x.y?a=1&b=2" || es[1].Offset != 6 {
		t.Fatalf("%+v", es[1])
	}
}

func TestToHTML(t *testing.T) {
	src := `<b>Hi 😀 <i>there</i></b> <a href="https://x.y">link</a> a&lt;b`
	txt, es := ParseHTML(src)
	got := ToHTML(txt, es)
	if got != src {
		t.Fatalf("\n%s\n%s", got, src)
	}
}

func TestPyrogramFullID(t *testing.T) {
	// type=5|refFlag, dc=2, ref=[1,2,3,4,5] (TL bytes: len,5 bytes,pad to 4 => 8), id, hash, suffix 22,4
	raw := []byte{5 | 0, 0, 0, 2}
	raw = []byte{5, 0, 0, 2, 2, 0, 0, 0, 5, 1, 2, 3, 4, 5, 0, 0}
	raw = append(raw, 7, 0, 0, 0, 0, 0, 0, 0, 9, 0, 0, 0, 0, 0, 0, 0, 22, 4)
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
	if n > 0 {
		out = append(out, 0, byte(n))
	}
	g, err := DecodeFileID(base64.RawURLEncoding.EncodeToString(out))
	if err != nil || g.ID != 7 || g.AccessHash != 9 || g.DC != 2 || g.Type != 5 {
		t.Fatalf("%v %+v", err, g)
	}
}
