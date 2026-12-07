package project

import "testing"

func TestMoSpeedTarget(t *testing.T) {
	ok := "[[targets]]\nlanguage = \"basic\"\ncompiler = \"mospeed\"\nsources = [\"src/main.bas\"]\nmospeed_options = [\"nlangopt=false\", \"compactlevel=4\"]\n"
	p, err := parse([]byte(ok), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if tg := p.Targets[0]; tg.Compiler != "mospeed" || len(tg.MoSpeedOptions) != 2 {
		t.Errorf("target: %+v", tg)
	}
	// language auto may name it too (the source decides at build time)
	if _, err := parse([]byte("[[targets]]\ncompiler = \"mospeed\"\nsources = [\"main.bas\"]\n"), t.TempDir(), false); err != nil {
		t.Errorf("auto language: %v", err)
	}
	for name, body := range map[string]string{
		"vice":           "language = \"basic\"\ncompiler = \"mospeed\"\nmospeed_options = [\"vice=/bin/sh\"]",
		"target file":    "language = \"basic\"\ncompiler = \"mospeed\"\nmospeed_options = [\"target=/etc/x\"]",
		"no compiler":    "language = \"basic\"\nmospeed_options = [\"nlangopt=true\"]",
		"asm language":   "language = \"asm\"\ncompiler = \"mospeed\"",
		"sbasic":         "language = \"sbasic\"\ncompiler = \"mospeed\"",
		"program string": "language = \"basic\"\ncompiler = \"/usr/bin/java\"",
	} {
		if _, err := parse([]byte("[[targets]]\nsources = [\"main.bas\"]\n"+body+"\n"), t.TempDir(), false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
