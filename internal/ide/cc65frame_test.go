package ide

import (
	"testing"

	"pagezero/internal/debuginfo"
)

// A function that pushes its register argument and two locals through a
// helper, like cc65's pusha: lda sp; bne +2; dec sp+1; dec sp; ldy #0; sta
// (sp),y; rts.
func cc65Image() []byte {
	mem := make([]byte, 0x10000)
	copy(mem[0x0900:], []byte{0xA5, 0x02, 0xD0, 0x02, 0xC6, 0x03, 0xC6, 0x02, 0xA0, 0x00, 0x91, 0x02, 0x60})
	copy(mem[0x0810:], []byte{
		0x20, 0x00, 0x09, // 0810 jsr pusha     (the argument)
		0x20, 0x00, 0x09, // 0813 jsr pusha     (local 1)
		0x20, 0x00, 0x09, // 0816 jsr pusha     (local 2)
		0xA9, 0x00, // 0819 lda #0
		0xD0, 0x05, // 081B bne (the first branch ends the run)
		0xEA, 0xEA, // 081D
		0x60, // 081F rts
	})
	mem[2], mem[3] = 0xFC, 0xCF // sp = $CFFC now
	return mem
}

func TestCC65FrameBase(t *testing.T) {
	f := debuginfo.Function{Name: "f", Start: 0x0810, End: 0x0820}
	cases := []struct {
		pc       uint16
		regParam bool
		want     uint16
		ok       bool
	}{
		{0x0819, true, 0xCFFC + 3 - 1, true}, // three pushes done, one was the argument
		{0x0816, true, 0xCFFC + 2 - 1, true}, // two done
		{0x081D, true, 0xCFFC + 3 - 1, true}, // past the branch: the pushes are complete
		{0x0810, true, 0, false},             // the argument is not pushed yet
		{0x0810, false, 0xCFFC, true},        // no argument in registers: nothing pushed at the start
		{0x0819, false, 0xCFFC + 3, true},
	}
	for _, c := range cases {
		fr, ok := cc65FrameBase(cc65Image(), f, c.pc, c.regParam, 2)
		got := fr.base
		if ok != c.ok || got != c.want {
			t.Errorf("pc %04x reg=%v: %04x %v, want %04x %v", c.pc, c.regParam, got, ok, c.want, c.ok)
		}
	}
	// A function that jams, or a short image, gives no frame.
	bad := cc65Image()
	bad[0x0813] = 0x02
	if _, ok := cc65FrameBase(bad, f, 0x0819, true, 2); ok {
		t.Error("a jam gave a frame")
	}
	if _, ok := cc65FrameBase(bad[:100], f, 0x0819, true, 2); ok {
		t.Error("a short image gave a frame")
	}
}
