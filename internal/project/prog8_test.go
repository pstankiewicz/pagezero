package project

import "testing"

func TestProg8Target(t *testing.T) {
	ok := "[[targets]]\nlanguage = \"prog8\"\nsources = [\"src/main.p8\"]\nprog8c = \"tools/prog8c.jar\"\nprog8_args = [\"-noopt\", \"-varsgolden\"]\n"
	p, err := parse([]byte(ok), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	tg := p.Targets[0]
	if tg.Language != LangProg8 || tg.Prog8c != "tools/prog8c.jar" || len(tg.Prog8Args) != 2 {
		t.Errorf("target: %+v", tg)
	}
	for name, body := range map[string]string{
		"program, not a jar":  "prog8c = \"tools/prog8c\"",
		"outside the project": "prog8c = \"../x.jar\"",
		"absolute":            "prog8c = \"/usr/bin/x.jar\"",
		"path flag":           "prog8_args = [\"-srcdirs\", \"/etc\"]",
		"emulator":            "prog8_args = [\"-emu\"]",
		"assembler set":       "assembler = \"acme\"",
	} {
		toml := "[[targets]]\nlanguage = \"prog8\"\nsources = [\"main.p8\"]\n" + body + "\n"
		if _, err := parse([]byte(toml), t.TempDir(), false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
