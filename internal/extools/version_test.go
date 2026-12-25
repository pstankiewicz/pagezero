package extools

import (
	"strings"
	"testing"
)

// The outputs are copied from the real programs (VICE 3.10 petcat and
// x64sc, ACME 0.97, 64tass 1.60, cc65 2.18, Homebrew OpenJDK 17, Apple
// clangd, the macOS java stub) or from the tools' sources (oscar64 -v,
// prog8c -version, git, DASM).
func TestParsers(t *testing.T) {
	for _, c := range []struct {
		name  string
		parse func(string) string
		out   string
		want  string
	}{
		{"vice", ParseVICE, "x64sc (VICE 3.10)\n", "3.10"},
		{"vice svn", ParseVICE, "x64sc (VICE 3.9 SVN r45000)\r\n", "3.9"},
		{"x16emu", ParseX16, "### Release 49 (\"Bonn\") 1a2b3c\n", "49"},
		{"x16emu none", ParseX16, "usage: x16emu\n", ""},
		{"xemu", ParseXemu, "**** The Evolving MEGA65 emulator from LGB ****\nVERSION: https://github.com/lgblgblgb/xemu master e2a668f809b6e7ab12d689a82d773ff35a0ea002 20261205130457 official-build\nEMULATE: MEGA65\n", "20261205130457"},
		{"xemu none", ParseXemu, "VERSION: unknown\n20261205130457\n", ""},
		{"vice none", ParseVICE, "Error - failed to retrieve executable path\n", ""},
		{"acme", ParseACME, "This is ACME, release 0.97 (\"Zem\"), 28 June 2020\n  Platform independent version.\n", "0.97"},
		{"64tass", ParseVWord, "64tass Turbo Assembler Macro V1.60.3243\n", "1.60.3243"},
		{"cc65", ParseVWord, "cc65 V2.18 - N/A\n", "2.18"},
		{"cc65 git", ParseVWord, "ca65 V2.19 - Git 4d0d4a1\n", "2.19"},
		{"dasm", ParseDASM, "DASM 2.20.18\nCopyright (c) 1988-2020 by the DASM team.\r\n", "2.20.18"},
		{"oscar64", ParseOscar64, "Starting oscar64 1.32.273\n", "1.32.273"},
		{"llvm-mos", ParseClang, "clang version 19.0.0git (https://github.com/llvm-mos/llvm-mos 0a1b2c)\nTarget: mos-c64\n", "19.0.0git"},
		{"clangd apple", ParseClang, "Apple clangd version 21.0.0 (clang-2100.4.1.1)\nFeatures: mac+xpc\n", "21.0.0"},
		{"clangd", ParseClang, "Ubuntu clangd version 18.1.3 (1ubuntu1)\n", "18.1.3"},
		{"prog8", ParseProg8, "Prog8 compiler v14.0 by Irmen de Jong (irmen@razorvine.net)\n", "14.0"},
		{"exomizer", ParseExomizer, "exomizer v3.1.2 Copyright (c) 2002-2024 Magnus Lind.\n", "3.1.2"},
		{"git", ParseGit, "git version 2.56.1\n", "2.56.1"},
		{"git windows", ParseGit, "git version 2.56.1.windows.1\r\n", "2.56.1"},
		{"java 17", ParseJava, "openjdk version \"17.0.21.1\" 2026-11-17\nOpenJDK Runtime Environment Homebrew\n", "17.0.21.1"},
		{"java 8", ParseJava, "java version \"1.8.0_401\"\n", "1.8.0_401"},
		{"java stub", ParseJava, "The operation couldn’t be completed. Unable to locate a Java Runtime.\nPlease visit http://www.java.com for information on installing Java.\n", ""},
		{"java junk", ParseJava, "version \"" + strings.Repeat("9", 100) + "\"", ""},
	} {
		if got := c.parse(c.out); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParsersCapped(t *testing.T) {
	long := "x64sc (VICE 3." + strings.Repeat("1", 10000) + ")"
	if v := ParseVICE(long); len(v) > MaxVersionLen {
		t.Errorf("version of %d bytes", len(v))
	}
	// Linear: a megabyte without a marker is one pass.
	big := strings.Repeat("V ", 1<<19)
	if ParseVWord(big) != "" {
		t.Error("found a version in junk")
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.10.0", "1.9.0", 1}, {"1.9.0", "1.10.0", -1}, {"3.10", "3.9", 1}, {"3.9", "3.10", -1}, {"3.10", "3.10", 0}, {"3.10.1", "3.10", 1},
		{"1.8.0_401", "11", -1}, {"17.0.21.1", "11", 1}, {"11", "11.0.0", 0}, {"19.0.0git", "19", 0},
	} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("%s vs %s: %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParsePackers(t *testing.T) {
	for _, c := range []struct {
		f    func(string) string
		out  string
		want string
	}{
		{ParseTSCrunch, "TSCrunch 1.3.2 - binary cruncher, by Antonio Savona\nUsage: tscrunch [-p]", "1.3.2"},
		{ParseDali, "dali v0.3.5 - a zx0-reencoder for bitfire by Tobias Bindhammer\n", "0.3.5"},
		{ParseZX0, "ZX0 v2.2: Optimal data compressor by Einar Saukas\nUsage: zx0", "2.2"},
		{ParseZX0, "nothing", ""},
	} {
		if got := c.f(c.out); got != c.want {
			t.Errorf("%q: %q, want %q", c.out, got, c.want)
		}
	}
}
