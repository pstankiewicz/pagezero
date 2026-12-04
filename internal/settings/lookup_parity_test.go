package settings

// Ported from test_find_program_on_windows of tests/c64_asm/test_assemblers.py
// of the c64_asm plugin of C64 Studio for Untitled 3000 (MIT License,
// Copyright (c) 2026 Marcin Staniszczak and contributors): a .bat is never run.

import "testing"

func TestIsScript(t *testing.T) {
	for p, want := range map[string]bool{
		"c1541.bat": true, `C:\tools\run.CMD`: true, "x64sc.exe": false, "java.com": false,
		"bat": false, "a.bat.exe": false, "": false, ".bat": true,
	} {
		if got := isScript(p); got != want {
			t.Errorf("isScript(%q) = %v, want %v", p, got, want)
		}
	}
}
