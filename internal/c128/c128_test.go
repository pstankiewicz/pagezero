package c128

import (
	"os"
	"path/filepath"
	"testing"

	c64io "pagezero/internal/c64/io"
)

// Every register of the C128's own chips has its eight bits covered by
// fields, once each.
func TestRegisterBits(t *testing.T) {
	for _, c := range []*c64io.Chip{Port, VICE, MMU, VDC, MMUHigh} {
		for i := range c.Regs {
			r := &c.Regs[i]
			if r.Name == "" {
				t.Errorf("%s register %d has no name", c.Name, i)
			}
			var seen [8]int
			for _, f := range r.Fields {
				for b := f.Shift; b < f.Shift+f.Width; b++ {
					seen[b]++
				}
			}
			for b, k := range seen {
				if k != 1 {
					t.Errorf("%s %s: bit %d covered %d times", c.Name, r.Name, b, k)
				}
			}
		}
	}
	if _, r := Find(0xD500); r == nil || r.Decode(0x00)[0].Text != "I/O" || r.Decode(0x3F)[4].Text != "bank 0" || r.Decode(0x7F)[4].Text != "bank 1" {
		t.Errorf("$D500 decodes wrong: %+v", r)
	}
	if _, r := Find(0xD505); r == nil || r.Decode(0xB7)[5].Text != "C128" {
		t.Error("$D505")
	}
	if c, _ := Find(0xD700); c != nil {
		t.Errorf("$D700 is in %s", c.Name)
	}
	if c, r := Find(0xD420); c == nil || r == nil || r.Addr != 0xD400 {
		t.Error("the SID does not repeat at $D420")
	}
}

func TestDescribe(t *testing.T) {
	for addr, want := range map[uint16]string{
		0x2D: "TXTTAB", 0x39: "MAX_MEM_1", 0xA2: "TIME", 0xD0: "NDX", 0xD7: "MODE", 0x0318: "NMINV", 0x034A: "KEYD",
		0x0400: "screen", 0x1300: "free RAM", 0x1C01: "BASIC RAM", 0x4000: "BASIC ROM", 0xD020: "EXTCOL",
		0xD500: "CR", 0xD600: "VDCADR", 0xD800: "colour RAM", 0xFF00: "CR", 0xFF6E: "JSRFAR", 0xFFD2: "CHROUT",
	} {
		if n, d := Describe(addr); n != want || d == "" {
			t.Errorf("$%04X = %q %q, want %q", addr, n, d, want)
		}
	}
}

func kernal(t *testing.T) []byte {
	dirs := []string{os.Getenv("PAGEZERO_ROM_DIR"), "/opt/homebrew/share/vice/C128", "/usr/local/share/vice/C128",
		"/usr/share/vice/C128", "/usr/lib/vice/C128", "/Applications/VICE.app/Contents/Resources/share/vice/C128"}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(d, "kernal-318020-05.bin")); err == nil && len(b) == 0x4000 {
			return b
		}
	}
	t.Skip("no C128 KERNAL image of VICE found")
	return nil
}

// Every entry of the jump table is a JMP or JMP () in the real KERNAL; the
// cells SETNAM and SETBNK write are the documented ones.
func TestJumpTableInROM(t *testing.T) {
	k := kernal(t)
	at := func(a int) byte { return k[a-0xC000] }
	for addr, name := range KernalJumps() {
		if op := at(int(addr)); op != 0x4C && op != 0x6C {
			t.Errorf("%s at $%04X starts with $%02X", name, addr, op)
		}
	}
	if at(0xFFC0) != 0x6C || at(0xFFC1) != 0x1A || at(0xFFD2) != 0x6C || at(0xFFD3) != 0x26 {
		t.Error("OPEN and CHROUT vectors")
	}
	jmp := func(a int) int { return int(at(a+1)) | int(at(a+2))<<8 }
	if s := jmp(0xFFBD); at(s) != 0x85 || at(s+1) != 0xB7 || at(s+3) != 0xBB {
		t.Error("SETNAM does not use $B7, $BB")
	}
	if s := jmp(0xFF68); at(s) != 0x85 || at(s+1) != 0xC6 || at(s+3) != 0xC7 {
		t.Error("SETBNK does not use $C6, $C7")
	}
}
