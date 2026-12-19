package helpref

import "strings"

// opNames are the names under which an assembler knows an undocumented
// opcode, where they differ from the main name of the page.
var opNames = map[string]map[string]string{
	ACME: {"alr": "asr"},
	DASM: {"alr": "asr", "isc": "isb", "tas": "shs"},
	CA65: {"sbx": "axs"},
}

// opRaw are the instructions an assembler has no name for; the example
// writes the bytes instead.
var opRaw = map[string]map[string]string{
	CA65: {"lxa": "        .byte $AB, $FF ; LXA #$FF"},
	Kick: {"jam": "        .byte $02 // JAM"},
	DASM: {"jam": "        .byte $02 ; JAM"},
}

// exampleOrigin is the start address of the examples.
const exampleOrigin = "$c000"

// OriginLines are the lines that set the start address in the syntax of an
// assembler, with their line breaks: what an example needs to assemble on
// its own in an empty file. ca65 takes the address from its linker
// configuration and needs none, so the text is empty.
func OriginLines(dialect string) string {
	switch dialect {
	case CA65:
		return ""
	case DASM:
		return "        processor 6502\n        org " + exampleOrigin + "\n"
	}
	return expand("{org "+exampleOrigin+"}", dialect) + "\n"
}

// HasOrigin reports whether the text sets a start address: a line that is
// "*=", ".org", "org", ".pc" or a BASIC upstart (the first word, after an
// optional label, in any case).
func HasOrigin(text string) bool {
	for len(text) > 0 {
		line := text
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = ""
		}
		if originLine(line) {
			return true
		}
	}
	return false
}

// originLine reports a line that sets the program counter.
func originLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || t[0] == ';' {
		return false
	}
	if t[0] == '*' {
		return strings.HasPrefix(strings.TrimLeft(t[1:], " \t"), "=")
	}
	// the first word; a line that starts in column 0 may begin with a label
	words := strings.Fields(t)
	for k, w := range words {
		w = strings.ToLower(w)
		switch {
		case w == ".org" || w == "org" || w == ".pc" || strings.HasPrefix(w, ".pc=") ||
			strings.HasPrefix(w, "basicupstart") || strings.HasPrefix(w, "*="):
			return true
		}
		if k == 0 && line[0] != ' ' && line[0] != '\t' {
			continue // a label: the word after it may be the directive
		}
		break
	}
	return false
}

// StripOrigin removes the origin lines OriginLines adds (those of any
// assembler) from the start of an example, for the insertion into a file
// that already has a start address.
func StripOrigin(example string) string {
	for _, d := range []string{ACME, Tass, Kick, DASM} {
		if o := OriginLines(d); strings.HasPrefix(example, o) {
			return example[len(o):]
		}
	}
	return example
}

// opcodeExample is the example of an opcode page for a dialect. The
// examples are written once; here the mnemonic gets the name the assembler
// knows and, for the assemblers that need it (KickAssembler and ca65), a
// label gets its colon. An example with no start address gets one, so it
// assembles on its own in an empty file.
func opcodeExample(e *entry, dialect string) string {
	if len(e.ex) == 0 {
		return ""
	}
	ex := opcodeBody(e, dialect)
	if !HasOrigin(ex) {
		ex = OriginLines(dialect) + ex
	}
	return ex
}

func opcodeBody(e *entry, dialect string) string {
	main := strings.ToLower(e.keys[0])
	var b strings.Builder
	for _, l := range e.ex {
		l = expand(l, dialect)
		if l != "" && (dialect == Kick || dialect == CA65) && !strings.ContainsRune(" \t.!*;", rune(l[0])) {
			if i := strings.IndexAny(l, " \t"); i > 0 && l[i-1] != ':' {
				l = l[:i] + ":" + l[i:]
			}
		}
		body := strings.TrimLeft(l, " \t")
		if len(body) < len(l) {
			w, rest, _ := strings.Cut(body, " ")
			if strings.EqualFold(w, main) {
				if raw, ok := opRaw[dialect][main]; ok {
					l = raw
				} else if n, ok := opNames[dialect][main]; ok {
					l = l[:len(l)-len(body)] + n
					if rest != "" {
						l += " " + rest
					}
				}
			}
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}

// withOrigin gives an example that has no start address one, as the opcode
// examples have, so it builds on its own in an empty file. An example that
// reads other files, or already names a CPU in the DASM way, is left as it is.
func withOrigin(ex, dialect string) string {
	if ex == "" || HasOrigin(ex) || !standaloneExample(ex) {
		return ex
	}
	if dialect == DASM && strings.Contains(strings.ToLower(ex), "processor") {
		return ex
	}
	return OriginLines(dialect) + ex
}

// standaloneExample reports an example that does not read other files.
func standaloneExample(ex string) bool {
	for _, w := range []string{"source", "binary", "include", "incbin", "import"} {
		if strings.Contains(ex, w) {
			return false
		}
	}
	return true
}
