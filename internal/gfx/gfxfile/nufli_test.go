package gfxfile

import (
	"bytes"
	"testing"
)

func TestNUFLIFile(t *testing.T) {
	b := make([]byte, NUFLILen)
	b[1] = 0x20
	for i := range b[2:] {
		b[2+i] = byte(i * 7)
	}
	for k := 0; k < 8; k++ {
		for s := 0; s < 8; s++ {
			if k < 4 {
				b[2+k*0x400+0x3f8+s] = byte(128 + k*8 + s)
			}
			b[2+0x2000+k*0x400+0x3f8+s] = byte(40 + k*8 + s)
		}
	}
	m, err := ReadNUFLI(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(WriteNUFLI(m), b) {
		t.Error("round trip")
	}
	b[1] = 0x40
	if _, err := ReadNUFLI(b); err == nil {
		t.Error("wrong load address accepted")
	}
	if _, err := ReadNUFLI(b[:100]); err == nil {
		t.Error("short file accepted")
	}
}
