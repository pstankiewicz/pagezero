package machine

import "testing"

func TestX16Profile(t *testing.T) {
	p, ok := Target("x16")
	if !ok || p.ShortName != "X16" || p.IsVICE() || p.CPU != "65c02" || p.ViceBinary != "x16emu" {
		t.Fatalf("x16: %+v", p)
	}
	if p.BasicStart != 0x0801 || p.BasicEnd != 0x9F00 || p.BasicDialect != "x16" {
		t.Errorf("basic: %+v", p)
	}
	// $0801 stays the C64's: a BASIC .prg there is not guessed to be X16.
	if _, ok := ForBasicStart(0x0801); ok {
		t.Error("$0801 is guessed to be another machine")
	}
	if q, ok := ForBasicStart(0x1001); !ok || q.ID != Plus4ID {
		t.Errorf("$1001: %v", q.ID)
	}
	if c, r := p.IOAt(0x9F25); c == nil || r == nil || r.Name != "CTRL" {
		t.Errorf("$9F25: %v %v", c, r)
	}
	if c, r := p.IOAt(0x9F41); c == nil || c.Name != "YM2151" || r.Name != "YM_DATA" {
		t.Errorf("$9F41: %v %v", c, r)
	}
	if n, _ := p.DescribeAddr(0xFFD2); n != "BSOUT" {
		t.Errorf("$FFD2: %q", n)
	}
	if n, _ := p.DescribeAddr(0x0000); n != "RAM_BANK" {
		t.Errorf("$00: %q", n)
	}
	if _, d := p.DescribeAddr(0xA123); d == "" {
		t.Error("banked RAM has no text")
	}
	if !C64.IsVICE() || !VIC20.IsVICE() || C128.CPU != "" {
		t.Error("the Commodore machines are VICE 6502 machines")
	}
}
