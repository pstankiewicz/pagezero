package mcassist

import "testing"

// A program for another machine gets no findings that know the C64: a
// store to the Plus/4's TED at $FF19 is no write under the C64's KERNAL.
func TestNotC64SkipsC64Checks(t *testing.T) {
	src := []byte("* = $1001\n  lda #0\n  sta $ff19\n  sta $d02f\n  rts\n* = $d000\n  rts\n")
	c64 := Asm(src, AsmOptions{Dialect: ACME, Complete: true})
	other := Asm(src, AsmOptions{Dialect: ACME, Complete: true, NotC64: true})
	has := func(fs []Finding, code string) bool {
		for _, f := range fs {
			if f.Code == code {
				return true
			}
		}
		return false
	}
	for _, code := range []string{CodeWriteROM, CodeWriteUnused, CodeSegment} {
		if !has(c64, code) {
			t.Errorf("C64: no finding %v: %+v", code, c64)
		}
		if has(other, code) {
			t.Errorf("other machine: finding %v: %+v", code, other)
		}
	}
}
