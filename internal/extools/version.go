package extools

import "strings"

// MaxVersionLen caps a version string read from a program.
const MaxVersionLen = 40

// versionAfter returns the version that follows the first marker in out:
// an optional "v" or "V", then digits, dots, letters, '-', '_' and '+'
// (the version must start with a digit). One pass; "" when there is none.
func versionAfter(out, marker string) string {
	i := strings.Index(out, marker)
	if i < 0 {
		return ""
	}
	return versionAt(out[i+len(marker):])
}

// versionAt reads a version at the start of s (after spaces and an
// optional v).
func versionAt(s string) string {
	s = strings.TrimLeft(s, " \t")
	if len(s) > 1 && (s[0] == 'v' || s[0] == 'V') && isDigit(s[1]) {
		s = s[1:]
	}
	if s == "" || !isDigit(s[0]) {
		return ""
	}
	n := 0
	for n < len(s) && n < MaxVersionLen {
		c := s[n]
		if isDigit(c) || c == '.' || c == '-' || c == '_' || c == '+' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			n++
			continue
		}
		break
	}
	return strings.TrimRight(s[:n], ".-_+")
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// ParseVICE reads "x64sc (VICE 3.10)" or "x64sc (VICE 3.10 SVN r46520)".
func ParseVICE(out string) string { return versionAfter(out, "(VICE ") }

// ParseX16 reads the release of x16emu's "-version" output:
// `### Release 49 ("Name")`, optionally followed by a Git revision.
func ParseX16(out string) string { return versionAfter(out, "Release ") }

// ParseXemu reads the build number of Xemu's "-version" output: the
// 14-digit date in "VERSION: https://github.com/lgblgblgb/xemu master
// <commit> 20261205130457 official-build".
func ParseXemu(out string) string {
	i := strings.Index(out, "VERSION: ")
	if i < 0 {
		return ""
	}
	line := out[i:]
	if j := strings.IndexByte(line, '\n'); j >= 0 {
		line = line[:j]
	}
	for _, f := range strings.Fields(line) {
		if len(f) == 14 && strings.Trim(f, "0123456789") == "" {
			return f
		}
	}
	return ""
}

// ParseACME reads `This is ACME, release 0.97 ("Zem"), 28 June 2020`.
func ParseACME(out string) string { return versionAfter(out, "ACME, release ") }

// ParseVWord reads the "V1.60.3243" of 64tass ("64tass Turbo Assembler
// Macro V1.60.3243") and of the cc65 tools ("cc65 V2.19 - Git 4d0d4a1").
func ParseVWord(out string) string {
	for i := 0; i+1 < len(out); i++ {
		if out[i] == 'V' && (i == 0 || out[i-1] == ' ') && isDigit(out[i+1]) {
			return versionAt(out[i:])
		}
	}
	return ""
}

// ParseDASM reads "DASM 2.20.18" from the banner DASM prints without
// arguments.
func ParseDASM(out string) string { return versionAfter(out, "DASM ") }

// ParseOscar64 reads "Starting oscar64 1.32.273" (printed by "oscar64 -v").
func ParseOscar64(out string) string { return versionAfter(out, "oscar64 ") }

// ParseClang reads "clang version 19.1.0" (llvm-mos) and "clangd version
// 18.1.3" or "Apple clangd version 21.0.0 (clang-2100.4.1.1)".
func ParseClang(out string) string {
	if v := versionAfter(out, "clangd version "); v != "" {
		return v
	}
	return versionAfter(out, "clang version ")
}

// ParseProg8 reads "Prog8 compiler v14.0 by Irmen de Jong".
func ParseProg8(out string) string { return versionAfter(out, "Prog8 compiler ") }

// ParseExomizer reads "Exomizer v3.1.2" from exomizer's usage text.
func ParseExomizer(out string) string {
	if v := versionAfter(out, "xomizer "); v != "" {
		return v
	}
	return ""
}

// ParseTSCrunch reads "TSCrunch 1.3.2 - binary cruncher" from the usage text.
func ParseTSCrunch(out string) string { return versionAfter(out, "TSCrunch ") }

// ParseDali reads "dali v0.3.5 - a zx0-reencoder" from dali's banner.
func ParseDali(out string) string { return versionAfter(out, "dali ") }

// ParseZX0 reads "ZX0 v2.2: Optimal data compressor" from the banner.
func ParseZX0(out string) string { return versionAfter(out, "ZX0 ") }

// ParseSpindle reads "Spindle 3.1 by lft, https://..." from spin -V.
func ParseSpindle(out string) string { return versionAfter(out, "Spindle ") }

// ParseGit reads "git version 2.56.1" and "git version 2.56.1.windows.1".
func ParseGit(out string) string {
	v := versionAfter(out, "git version ")
	if i := strings.Index(v, ".windows"); i >= 0 {
		v = v[:i]
	}
	return v
}

// ParseJava reads `openjdk version "17.0.21.1" 2026-11-17` and
// `java version "1.8.0_401"`. The macOS stub ("Unable to locate a Java
// Runtime") has no version, so it is refused.
func ParseJava(out string) string {
	i := strings.Index(out, ` version "`)
	if i < 0 {
		return ""
	}
	rest := out[i+len(` version "`):]
	j := strings.IndexByte(rest, '"')
	if j <= 0 || j > MaxVersionLen {
		return ""
	}
	v := rest[:j]
	if !isDigit(v[0]) {
		return ""
	}
	return v
}

// CompareVersions compares two dotted versions by their numeric parts
// ("3.10" > "3.9"); a part's trailing letters are ignored. Java's "1.8" is
// read as 8. It returns -1, 0 or 1.
func CompareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	var out []int
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '_' || r == '-' || r == '+' }) {
		n, ok := 0, false
		for k := 0; k < len(p) && isDigit(p[k]) && n < 1<<20; k++ {
			n, ok = n*10+int(p[k]-'0'), true
		}
		if !ok {
			break
		}
		out = append(out, n)
		if len(out) == 8 {
			break
		}
	}
	if len(out) >= 2 && out[0] == 1 && out[1] >= 2 && out[1] <= 8 {
		out = out[1:] // Java 1.8 is Java 8
	}
	return out
}

// ParseD64Copy reads "d64copy 0.4.99.104" from "d64copy --version".
func ParseD64Copy(out string) string { return versionAfter(out, "d64copy ") }

// ParseCbmCtrl reads "cbmctrl version 0.4.99.104, built on Jun 19 2025".
func ParseCbmCtrl(out string) string { return versionAfter(out, "version ") }
