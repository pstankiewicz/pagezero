package tools

import (
	"sort"
	"strings"

	"pagezero/internal/debuginfo"
	"pagezero/internal/m6502"
)

// LintUnusedLabel is the finding of a label that nothing refers to. Args:
// the label.
const LintUnusedLabel = "lint_unused_label"

const maxLintItems = 70000

// LintBinary is Lint for a program that a real assembler built (KickAssembler,
// ca65, DASM, or ACME and 64tass when the project uses them): the bytes of the
// program file and the address-to-source map the build read from the tool's
// listing, label or debug file replace the output of the built-in assembler.
// A source line counts as an instruction only when it is not marked as data,
// its bytes decode exactly to documented instructions, and isInstr (when not
// nil) agrees that the line starts with an instruction.
func LintBinary(prg []byte, info *debuginfo.Info, isInstr func(file string, line int) bool) []Finding {
	return LintBinaryCPU(m6502.NMOS6502, prg, info, isInstr)
}

// LintBinaryCPU is LintBinary for a CPU variant.
func LintBinaryCPU(cpu m6502.Variant, prg []byte, info *debuginfo.Info, isInstr func(file string, line int) bool) []Finding {
	if len(prg) < 3 || info == nil {
		return nil
	}
	load := int(prg[0]) | int(prg[1])<<8
	var items []litem
	for _, lr := range info.LineRanges() {
		if lr.Data || lr.File == "" || lr.Line < 1 || len(items) >= maxLintItems {
			continue
		}
		if isInstr != nil && !isInstr(lr.File, lr.Line) {
			continue
		}
		var line []litem
		a, end := int(lr.Start), min(int(lr.End), 0x10000)
		ok := true
		for a < end {
			off := a - load + 2
			if off < 2 || off >= len(prg) {
				ok = false
				break
			}
			op := m6502.TableFor(cpu)[prg[off]]
			size := int(op.Size)
			if op.Illegal || op.Jam || a+size > end || off+size > len(prg) {
				ok = false
				break
			}
			line = append(line, litem{File: lr.File, Line: lr.Line, Col: lr.Col, Addr: a, Bytes: prg[off : off+size], Opcode: prg[off]})
			a += size
		}
		if ok {
			items = append(items, line...)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Addr < items[j].Addr })
	labels := map[int]string{}
	for _, s := range info.Symbols() {
		if s.Scope == "" {
			if _, ok := labels[int(s.Addr)]; !ok {
				labels[int(s.Addr)] = s.Name
			}
		}
	}
	return lintItems(cpu, items, labels)
}

// LineStartsInstruction tells whether a source line, after an optional label,
// starts with a 6502 mnemonic. It is the isInstr check of LintBinary for
// sources in any assembler's syntax.
func LineStartsInstruction(line string) bool {
	i := skipSpace(line, 0)
	if i >= len(line) {
		return false
	}
	// A label at column 0, with or without a colon, then the instruction.
	w, n := wordAt(line, i)
	if i == 0 && w != "" && !isMnemonic(w) {
		i = skipSpace(line, n)
		if i < len(line) && line[i] == ':' {
			i = skipSpace(line, i+1)
		}
		w, _ = wordAt(line, i)
	} else if i == 0 && w != "" {
		// a mnemonic at column 0 is a label in some assemblers; accept it
		return true
	}
	return w != "" && isMnemonic(w)
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func isWordByte(c byte) bool {
	return c == '_' || isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// wordAt reads the identifier at i; n is the index after it.
func wordAt(s string, i int) (string, int) {
	j := i
	for j < len(s) && isWordByte(s[j]) {
		j++
	}
	return s[i:j], j
}

// UnusedLabels lists the labels that no source file refers to. files are the
// project's assembler sources; read gives the text of one (an unsaved buffer
// or the file). A label is a name at the start of a line, not a mnemonic or a
// directive; local labels (leading '.', '@' or '_'), constants (name = value)
// and macro or procedure names are not reported. References are found in
// every file, outside comments and strings. The scan is linear in the size of
// the sources, and reads at most 2 MB of them.
func UnusedLabels(files []string, read func(string) (string, bool)) []Finding {
	type def struct {
		file      string
		line, col int
		name      string
	}
	var defs []def
	count := map[string]int{}
	budget := 2 << 20
	for _, f := range files {
		text, ok := read(f)
		if !ok {
			continue
		}
		if budget -= len(text); budget < 0 {
			break
		}
		lineNo := 0
		for len(text) > 0 {
			var line string
			if i := strings.IndexByte(text, '\n'); i >= 0 {
				line, text = text[:i], text[i+1:]
			} else {
				line, text = text, ""
			}
			lineNo++
			line = strings.TrimRight(line, "\r")
			words := scanWords(line, count)
			if words == nil {
				continue
			}
			if d, ok := labelDef(line); ok {
				defs = append(defs, def{f, lineNo, 1, d})
			}
		}
	}
	var out []Finding
	for _, d := range defs {
		if count[d.name] <= 1 && len(out) < MaxFindings {
			out = append(out, Finding{File: d.file, Line: d.line, Col: d.col, Code: LintUnusedLabel, Args: []string{d.name},
				Text: "label " + d.name + " is never used"})
		}
	}
	return out
}

// scanWords counts the identifiers of a line outside comments and strings.
// It returns a non-nil slice for any line (nil only for an empty one).
func scanWords(line string, count map[string]int) []string {
	var w []string
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == ';' || c == '/' && i+1 < len(line) && line[i+1] == '/':
			return append(w, "")
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(line) && line[j] != c {
				if line[j] == '\\' {
					j++
				}
				j++
			}
			i = j + 1
		case isWordByte(c) && !isDigit(c):
			j := i
			for j < len(line) && isWordByte(line[j]) {
				j++
			}
			count[line[i:j]]++
			w = append(w, line[i:j])
			i = j
		default:
			i++
		}
	}
	return append(w, "")
}

// labelDef finds the label a line defines: an identifier at column 0 that is
// not a mnemonic and is not a constant definition.
func labelDef(line string) (string, bool) {
	if line == "" || !(line[0] == '_' || line[0] >= 'a' && line[0] <= 'z' || line[0] >= 'A' && line[0] <= 'Z') {
		return "", false
	}
	w, n := wordAt(line, 0)
	if line[0] == '_' || isMnemonic(w) {
		return "", false
	}
	i := skipSpace(line, n)
	if i < len(line) && line[i] == ':' {
		i = skipSpace(line, i+1)
	}
	if i < len(line) {
		rest := line[i:]
		switch {
		case rest[0] == '=' || strings.HasPrefix(rest, ":="):
			return "", false // a constant
		case rest[0] == '.' || rest[0] == '!' || rest[0] == '#':
			// a directive after the name: .proc, .macro, .equ ... define
			// something that is not a plain label
			lw := strings.ToLower(rest)
			for _, p := range []string{".proc", ".macro", ".segment", ".equ", ".set", ".scope", ".namespace", ".function", "!macro", ".label"} {
				if strings.HasPrefix(lw, p) {
					return "", false
				}
			}
		default:
			ww, _ := wordAt(rest, 0)
			switch strings.ToLower(ww) {
			case "equ", "eqm", "set", "macro", "proc", "endproc", "segment", "mac", "subroutine":
				return "", false
			}
		}
	}
	return w, true
}

// isMnemonic reports whether w is a mnemonic of the 6502 or of the 65C02
// (the Commander X16's STZ, BRA, ...), in any case.
func isMnemonic(w string) bool {
	return m6502.IsMnemonicFold([]byte(w)) || m6502.IsCMOSMnemonicFold([]byte(w))
}
