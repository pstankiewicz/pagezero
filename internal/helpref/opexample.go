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

// opcodeExample is the example of an opcode page for a dialect. The
// examples are written once; here the mnemonic gets the name the assembler
// knows and, for the assemblers that need it (KickAssembler and ca65), a
// label gets its colon.
func opcodeExample(e *entry, dialect string) string {
	if len(e.ex) == 0 {
		return ""
	}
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
