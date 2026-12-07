package gfxfile

import (
	"bytes"
	"testing"
)

// uifPack packs data so that uifUnpack gives it back: tokens in the order
// they are read (from the end of data), stored reversed after the header.
func uifPack(header []byte, data []byte, esc byte) []byte {
	var tok []byte
	for i := len(data) - 1; i >= 0; {
		n := 1
		for i-n >= 0 && data[i-n] == data[i] && n < 256 {
			n++
		}
		if n > 3 || data[i] == esc {
			tok = append(tok, esc, byte(n), data[i]) // 256 is stored as 0
			i -= n
			continue
		}
		tok = append(tok, data[i])
		i--
	}
	out := append([]byte(nil), header...)
	for i := len(tok) - 1; i >= 0; i-- {
		out = append(out, tok[i])
	}
	return out
}

func TestNUPPacked(t *testing.T) {
	plain := make([]byte, NUFLILen)
	plain[1] = 0x20
	for k := 0; k < 8; k++ {
		for s := 0; s < 8; s++ {
			if k < 4 {
				plain[2+k*0x400+0x3f8+s] = byte(128 + k*8 + s)
			}
			plain[2+0x2000+k*0x400+0x3f8+s] = byte(40 + k*8 + s)
		}
	}
	for i := 0x1100; i < 0x1300; i++ {
		plain[i] = byte(i) // something that does not pack
	}
	packed := uifPack([]byte{0x00, 0x20, 0xFD, 0xAB}, plain[2:], 0xAB)
	if len(packed) >= len(plain) {
		t.Fatalf("packing did not help: %d", len(packed))
	}
	m, err := ReadNUFLI(packed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.Image(), plain[2:]) {
		t.Fatal("unpacked image differs")
	}
	if !bytes.Equal(WriteNUFLI(m), packed) {
		t.Error("an unchanged packed file is not written back as read")
	}
	for _, b := range [][]byte{packed[:4], packed[:len(packed)/2]} {
		if _, err := ReadNUFLI(b); err == nil {
			t.Error("truncated packed file accepted")
		}
	}
}

func TestFLIGraphPacked(t *testing.T) {
	m := randomFLI(FLIGraph, 5)
	plain, err := WriteFLIFile(m, FLIGraph)
	if err != nil {
		t.Fatal(err)
	}
	packed := uifPack([]byte{0x00, 0x3B, 0xFE}, plain[2:], 0xFE)
	if f, ok := DetectFLI("x.bml", packed); !ok || f != FLIGraph {
		t.Fatal("packed .bml not detected")
	}
	r, err := ReadFLIFile(packed, FLIGraph)
	if err != nil {
		t.Fatal(err)
	}
	samePicture(t, "packed bml", m, r)
	out, err := WriteFLIFile(r, FLIGraph)
	if err != nil || !bytes.Equal(out, packed) {
		t.Error("an unchanged packed file is not written back as read")
	}
	if _, err := ReadFLIFile(packed[:len(packed)/3], FLIGraph); err == nil {
		t.Error("truncated packed file accepted")
	}
}
