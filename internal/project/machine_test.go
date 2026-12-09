package project

import "testing"

func TestVIC20Project(t *testing.T) {
	for exp, start := range map[string]uint16{"": 0x1001, "none": 0x1001, "3k": 0x0401, "8k": 0x1201, "32k": 0x1201} {
		data := "name = \"v\"\r\nmachine = \"vic20\"\r\n"
		if exp != "" {
			data += "expansion = \"" + exp + "\"\r\n"
		}
		data += "[[targets]]\r\nname = \"main\"\r\nlanguage = \"asm\"\r\nsources = [\"src/main.asm\"]\r\n"
		p, err := parse([]byte(data), t.TempDir(), false)
		if err != nil {
			t.Fatalf("%q: %v", exp, err)
		}
		want := exp
		if want == "" {
			want = "none"
		}
		if p.Expansion != want || p.IsC64() {
			t.Errorf("%q: expansion %q", exp, p.Expansion)
		}
		m, ok := p.MachineProfile()
		if !ok || m.ID != "vic20" || m.BasicStart != start {
			t.Errorf("%q: profile %s $%04X", exp, m.ID, m.BasicStart)
		}
	}
	p, err := parse([]byte("name = \"c\"\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nsources = [\"a.asm\"]\n"), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := p.MachineProfile(); !ok || !m.IsC64() || p.Expansion != "" || !p.IsC64() {
		t.Fatalf("default machine: %+v", p)
	}
}

// Plus/4 and C128 projects are valid; their profile is the machine's own.
func TestPlus4AndC128Projects(t *testing.T) {
	for id, start := range map[string]uint16{"plus4": 0x1001, "c128": 0x1C01} {
		data := "name = \"p\"\r\nmachine = \"" + id + "\"\r\n[[targets]]\r\nname = \"main\"\r\nlanguage = \"basic\"\r\nsources = [\"src/main.bas\"]\r\n"
		p, err := parse([]byte(data), t.TempDir(), false)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		m, ok := p.MachineProfile()
		if !ok || m.ID != id || m.BasicStart != start || p.IsC64() || p.Expansion != "" {
			t.Errorf("%s: profile %s $%04X", id, m.ID, m.BasicStart)
		}
	}
}
