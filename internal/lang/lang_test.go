package lang

import "testing"

func TestForPath(t *testing.T) {
	for path, want := range map[string]string{
		"game.bas":         "basic",
		`C:\src\GAME.BAS`:  "basic",
		"game.sbas":        "sbasic",
		`C:\src\GAME.SBAS`: "sbasic",
		"game.sbas.bak":    "text",
		"src/main.asm":     "asm",
		"irq.S":            "asm",
		"README":           "text",
		"notes.txt":        "text",
		"archive.bas.bak":  "text",
	} {
		if got := ForPath(path).ID; got != want {
			t.Errorf("ForPath(%q) = %s, want %s", path, got, want)
		}
	}
}
