package plus4

import (
	"os"
	"path/filepath"
	"testing"
)

// Every register has its eight bits covered by fields, once each.
func TestRegisterBits(t *testing.T) {
	n := 0
	for _, c := range Chips() {
		for i := range c.Regs {
			r := &c.Regs[i]
			n++
			if r.Addr != c.Base+uint16(i) || r.Name == "" || r.Desc == "" {
				t.Errorf("%s register %d: %+v", c.Name, i, r)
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
	if n != 4+1+1+32+2 {
		t.Errorf("%d registers", n)
	}
	if _, r := Find(0xFF19); r == nil || r.Name != "EXTCOL" || r.Decode(0x6E)[0].Text != "14 dark blue, luminance 6" {
		t.Errorf("$FF19: %+v", r)
	}
	if c, _ := Find(0xFF20); c != nil {
		t.Errorf("$FF20 is in %s", c.Name)
	}
}

func TestDescribe(t *testing.T) {
	for addr, want := range map[uint16]string{
		0x2B: "TXTTAB", 0x37: "MEMSIZ", 0xA5: "TIME", 0xEF: "NDX", 0x0314: "CINV", 0x0318: "IOPEN",
		0x0C00: "screen", 0x0800: "attributes", 0x1001: "BASIC RAM", 0x8000: "BASIC ROM",
		0xFF06: "TEDCR1", 0xFF3F: "RAMSEL", 0xFD00: "ADATA", 0xFFD2: "CHROUT", 0xFF4F: "PRIMM", 0xFFFE: "IRQ",
	} {
		if n, d := Describe(addr); n != want || d == "" {
			t.Errorf("$%04X = %q %q, want %q", addr, n, d, want)
		}
	}
}

// kernal reads the Plus/4 KERNAL image of a VICE install, when there is one.
func kernal(t *testing.T) []byte {
	dirs := []string{os.Getenv("PAGEZERO_ROM_DIR"), "/opt/homebrew/share/vice/PLUS4", "/usr/local/share/vice/PLUS4",
		"/usr/share/vice/PLUS4", "/usr/lib/vice/PLUS4", "/Applications/VICE.app/Contents/Resources/share/vice/PLUS4"}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(d, "kernal-318004-05.bin")); err == nil && len(b) == 0x4000 {
			return b
		}
	}
	t.Skip("no Plus/4 KERNAL image of VICE found")
	return nil
}

// Every entry of the jump table is a JMP or JMP () in the real KERNAL, and
// the vectors the documentation names are the ones the KERNAL jumps through.
func TestJumpTableInROM(t *testing.T) {
	k := kernal(t)
	at := func(a int) byte { return k[a-0xC000] }
	for addr, name := range KernalJumps() {
		if op := at(int(addr)); op != 0x4C && op != 0x6C {
			t.Errorf("%s at $%04X starts with $%02X", name, addr, op)
		}
	}
	for addr, vec := range map[int]int{0xFFC0: 0x0318, 0xFFD2: 0x0324, 0xFFE4: 0x0328} {
		if at(addr) != 0x6C || int(at(addr+1))|int(at(addr+2))<<8 != vec {
			t.Errorf("$%04X does not jump through $%04X", addr, vec)
		}
	}
	// SETNAM: STA FNLEN, STX FNADR, STY FNADR+1.
	if a := 0xF40C; at(a) != 0x85 || at(a+1) != 0xAB || at(a+3) != 0xAF || at(a+5) != 0xB0 {
		t.Error("SETNAM does not use $AB, $AF")
	}
}
