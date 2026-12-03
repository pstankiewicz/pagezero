package toolchain

import "strings"

// detectHead is how much of a source is examined.
const detectHead = 20000

// Detect names the assembler a source is written for, judging by its content
// (hand-written line scanner, linear in the input):
//
//	!to, !byte, !source ...            ACME
//	ca65-only directives               ca65
//	BasicUpstart2, .pc =, .const ...   KickAssembler
//	.cpu, .enc, .proc, .block ...      64tass
//	processor                          DASM
//
// suffix is the file extension in lower case (for example ".s"); a ".s" file
// with no other hint is ca65's. It returns "" when nothing decides.
func Detect(text, suffix string) Kind {
	if len(text) > detectHead {
		text = text[:detectHead]
	}
	var acme, ca65, kick, tass, dasm bool
	if hasBasicUpstart(text) {
		kick = true
	}
	for len(text) > 0 {
		var line string
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			line, text = text, ""
		}
		line = strings.TrimRight(line, "\r")
		t := strings.TrimLeft(line, " \t")
		switch {
		case isACMELine(t):
			acme = true
		case isCA65Line(line):
			ca65 = true
		}
		if isKickLine(t) {
			kick = true
		}
		if isTassLine(t) {
			tass = true
		}
		if isDasmLine(line, t) {
			dasm = true
		}
	}
	switch {
	case acme:
		return ACME
	case ca65:
		return CA65
	case kick:
		return KickAss
	case tass:
		return Tass64
	case dasm:
		return DASM
	case suffix == ".s":
		return CA65
	}
	return ""
}

func isWordByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// leadingWord returns the run of word characters at the start of s, lower-cased,
// and the rest of s.
func leadingWord(s string) (string, string) {
	i := 0
	for i < len(s) && isWordByte(s[i]) {
		i++
	}
	return strings.ToLower(s[:i]), s[i:]
}

func isACMELine(t string) bool {
	if !strings.HasPrefix(t, "!") {
		return false
	}
	w, _ := leadingWord(t[1:])
	switch w {
	case "to", "source", "src", "byte", "by", "word", "wo", "zone", "zn", "pseudopc", "binary":
		return true
	}
	return false
}

func isKickLine(t string) bool {
	if strings.HasPrefix(t, "//") {
		return true
	}
	if !strings.HasPrefix(t, ".") {
		return false
	}
	w, rest := leadingWord(t[1:])
	switch w {
	case "const", "var", "import":
		return true
	case "pc":
		return strings.HasPrefix(strings.TrimLeft(rest, " \t"), "=")
	}
	return false
}

func hasBasicUpstart(text string) bool {
	const key = "BasicUpstart"
	for off := 0; ; {
		i := strings.Index(text[off:], key)
		if i < 0 {
			return false
		}
		rest := text[off+i+len(key):]
		rest = strings.TrimPrefix(rest, "2")
		if strings.HasPrefix(strings.TrimLeft(rest, " \t"), "(") {
			return true
		}
		off += i + len(key)
	}
}

func isTassLine(t string) bool {
	if !strings.HasPrefix(t, ".") {
		return false
	}
	w, _ := leadingWord(t[1:])
	switch w {
	case "cpu", "enc", "cdef", "binclude", "proc", "block", "logical":
		return true
	}
	return false
}

func isDasmLine(line, t string) bool {
	// DASM's "processor 6502" needs leading white space (else it is a label).
	if t == line {
		return false
	}
	w, rest := leadingWord(t)
	return w == "processor" && rest != "" && (rest[0] == ' ' || rest[0] == '\t')
}

// isCA65Line reports whether a line uses a directive or label form only ca65
// has: .segment "X", .endproc, .importzp, .export, .import name, .res, .setcpu,
// ... , an unnamed label ":" at column 0, or a branch to ":+" / ":-".
func isCA65Line(line string) bool {
	if line == ":" || strings.HasPrefix(line, ": ") || strings.HasPrefix(line, ":\t") {
		return true
	}
	t := strings.TrimLeft(line, " \t")
	// optional "label:" before the directive
	if len(t) > 0 && (isWordByte(t[0]) || t[0] == '@') && !strings.HasPrefix(t, ".") {
		i := 0
		for i < len(t) && (isWordByte(t[i]) || t[i] == '@') {
			i++
		}
		if i < len(t) && t[i] == ':' {
			t = strings.TrimLeft(t[i+1:], " \t")
		}
	}
	if strings.HasPrefix(t, ".") {
		w, rest := leadingWord(t[1:])
		switch w {
		case "segment":
			if strings.HasPrefix(strings.TrimLeft(rest, " \t"), `"`) {
				return true
			}
		case "endproc", "importzp", "exportzp", "globalzp", "export", "res", "setcpu", "autoimport",
			"macpack", "feature", "asciiz", "lobytes", "hibytes", "zeropage", "rodata", "code",
			"endscope", "endrepeat", "endrep":
			return true
		case "import":
			r := strings.TrimLeft(rest, " \t")
			if len(r) < len(rest) && r != "" && (isWordByte(r[0]) && !(r[0] >= '0' && r[0] <= '9') || r[0] == '@') {
				n, _ := leadingWord(r)
				switch n {
				case "source", "binary", "c64", "text":
					return false
				}
				return true
			}
		}
		return false
	}
	return hasUnnamedBranch(line)
}

// hasUnnamedBranch finds " jmp :+", " bne :-" and similar anywhere in a line.
func hasUnnamedBranch(line string) bool {
	for i := 0; i+1 < len(line); i++ {
		if line[i] != ' ' && line[i] != '\t' {
			continue
		}
		rest := line[i+1:]
		if len(rest) < 3 {
			return false
		}
		if rest[0] == ' ' || rest[0] == '\t' {
			continue // visit only the last blank before a word: keeps this linear
		}
		m := strings.ToLower(rest[:3])
		if m != "jmp" && !(m[0] == 'b' && m[1] >= 'a' && m[1] <= 'z' && m[2] >= 'a' && m[2] <= 'z') {
			continue
		}
		r := rest[3:]
		r2 := strings.TrimLeft(r, " \t")
		if len(r2) == len(r) || !strings.HasPrefix(r2, ":") {
			continue
		}
		if len(r2) > 1 && (r2[1] == '+' || r2[1] == '-') {
			return true
		}
	}
	return false
}
