package ide

import (
	"testing"

	"pagezero/internal/debuginfo"
)

// cc65Fn is a memory image with cc65's pusha at $0900 and the given code at
// $0810; sp is $CFFC.
func cc65Fn(code []byte) []byte {
	mem := make([]byte, 0x10000)
	copy(mem[0x0900:], []byte{0xA5, 0x02, 0xD0, 0x02, 0xC6, 0x03, 0xC6, 0x02, 0xA0, 0x00, 0x91, 0x02, 0x60})
	copy(mem[0x0810:], code)
	mem[2], mem[3] = 0xFC, 0xCF
	return mem
}

// A local declared after a branch is counted when every way to the stop
// pushes it, and the frame is refused when the ways disagree.
func TestCC65FrameAfterBranch(t *testing.T) {
	f := debuginfo.Function{Name: "f", Start: 0x0810, End: 0x0820}
	joined := cc65Fn([]byte{
		0x20, 0x00, 0x09, // 0810 jsr pusha     (local 1)
		0xA9, 0x01, // 0813 lda #1
		0xD0, 0x03, // 0815 bne $081A
		0xEA, 0xEA, 0xEA, // 0817 nops
		0x20, 0x00, 0x09, // 081A jsr pusha     (local 2, after the branch)
		0x60, // 081D rts
	})
	fr, ok := cc65FrameBase(joined, f, 0x081D, false, 2)
	if !ok || fr.base != 0xCFFC+2 {
		t.Errorf("declaration after a branch: %04x %v", fr.base, ok)
	}
	split := cc65Fn([]byte{
		0x20, 0x00, 0x09, // 0810 jsr pusha
		0xA9, 0x01, // 0813 lda #1
		0xD0, 0x03, // 0815 bne $081A
		0x20, 0x00, 0x09, // 0817 jsr pusha     (on one way only)
		0x60, // 081A rts
	})
	if _, ok := cc65FrameBase(split, f, 0x081A, false, 2); ok {
		t.Error("ways that push different amounts gave a frame")
	}
}

// The bytes the function pops at its return give the stack arguments' size.
func TestCC65FrameArgsTotal(t *testing.T) {
	f := debuginfo.Function{Name: "f", Start: 0x0810, End: 0x0830}
	mem := cc65Fn([]byte{
		0x20, 0x00, 0x09, // 0810 jsr pusha     (the register argument)
		0x20, 0x00, 0x09, // 0813 jsr pusha     (a local)
		0xA5, 0x02, 0x18, 0x69, 0x05, 0x85, 0x02, // 0816 sp += 5
		0xA5, 0x03, 0x69, 0x00, 0x85, 0x03, // 081D (with the carry)
		0x60, // 0823 rts
	})
	fr, ok := cc65FrameBase(mem, f, 0x0816, true, 2)
	if !ok || !fr.argsKnown || fr.argsTotal != 3 || fr.argSize != 1 {
		t.Errorf("frame %+v %v", fr, ok)
	}
	if _, ok := cc65FrameBase(cc65Fn([]byte{0x60}), f, 0x0810, false, 0xFF); ok {
		t.Error("sp in the last zero page cell accepted")
	}
}
