package settings

import (
	"strings"
	"testing"
)

func TestPackersSettings(t *testing.T) {
	s, unknown, err := Parse([]byte(`
[tools]
exomizer = "/opt/exomizer/exomizer"

[packers.pucrunch]
program = "/opt/pucrunch/pucrunch"
args = ["-c64", "{in}", "{out}"]
`))
	if err != nil || len(unknown) != 0 {
		t.Fatalf("%v %v", err, unknown)
	}
	if s.Tools.Exomizer != "/opt/exomizer/exomizer" {
		t.Errorf("tools: %+v", s.Tools)
	}
	if p := s.Packers["pucrunch"]; p.Program != "/opt/pucrunch/pucrunch" || len(p.Args) != 3 || p.Args[1] != PackIn {
		t.Errorf("packer: %+v", p)
	}
	if d := Default(); d.Packers == nil {
		t.Error("Default has no Packers map")
	}
}

func TestPackersRejected(t *testing.T) {
	long := strings.Repeat("a", MaxPackerArgLen+1)
	manyArgs := strings.Repeat(`"x",`, MaxPackerArgs+1)
	for name, body := range map[string]string{
		"exomizer id":    "[packers.exomizer]\nprogram = \"x\"",
		"bad id":         "[packers.\"My Packer\"]\nprogram = \"x\"",
		"control char":   "[packers.p]\nprogram = \"a\\nb\"",
		"long arg":       "[packers.p]\nprogram = \"x\"\nargs = [\"" + long + "\"]",
		"newline in arg": "[packers.p]\nprogram = \"x\"\nargs = [\"a\\nb\"]",
		"many args":      "[packers.p]\nprogram = \"x\"\nargs = [" + manyArgs + "]",
		"control exo":    "[tools]\nexomizer = \"a\\nb\"",
	} {
		if _, _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	var b strings.Builder
	for i := 0; i <= MaxPackers; i++ {
		b.WriteString("[packers.p" + string(rune('a'+i)) + "]\nprogram = \"x\"\n")
	}
	if _, _, err := Parse([]byte(b.String())); err == nil {
		t.Error("too many packers accepted")
	}
}
