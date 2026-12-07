package project

import "testing"

func TestBasicStartKey(t *testing.T) {
	const ok = "name = \"x\"\n[[targets]]\nname = \"a\"\nlanguage = \"basic\"\ndialect = \"basic7\"\nbasic_start = 0x4001\nsources = [\"a.bas\"]\n"
	p, err := parse([]byte(ok), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Targets[0].BasicStart != 0x4001 {
		t.Errorf("%d", p.Targets[0].BasicStart)
	}
	for name, src := range map[string]string{
		"low":      "name = \"x\"\n[[targets]]\nname = \"a\"\nlanguage = \"basic\"\nbasic_start = 100\nsources = [\"a.bas\"]\n",
		"high":     "name = \"x\"\n[[targets]]\nname = \"a\"\nlanguage = \"basic\"\nbasic_start = 0xff80\nsources = [\"a.bas\"]\n",
		"language": "name = \"x\"\n[[targets]]\nname = \"a\"\nlanguage = \"asm\"\nbasic_start = 0x1001\nsources = [\"a.asm\"]\n",
	} {
		if _, err := parse([]byte(src), t.TempDir(), false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
