package toolchain

import (
	"strings"

	"pagezero/internal/m6502"
)

// SFileIs6502 reports whether a ".s" file is C64 assembly: ".s" is also the
// suffix of the GNU assembler, whose files (of other CPUs, next to C code)
// are not 6502 source. It is when
//
//   - assembler is "ca65", or the text has ca65's own directives or unnamed
//     labels;
//   - or it has none of the GNU assembler's directives and registers and has
//     ca65's cheap local labels (@x:), or another C64 assembler's own syntax;
//   - or it has 6502 instructions and no GNU hint, in a folder with C files
//     (cFolder), as a cc65 project has.
//
// Only the first 20000 bytes are read, in one pass over the lines. The rule
// is the plugin's (c64_asm/assemblers.py, s_file_is_6502).
func SFileIs6502(text, assembler string, cFolder bool) bool {
	if len(text) > detectHead {
		text = text[:detectHead]
	}
	if assembler == "ca65" {
		return true
	}
	var gnu, local, mnemonic bool
	for rest := text; rest != ""; {
		var line string
		if i := strings.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i], rest[i+1:]
		} else {
			line, rest = rest, ""
		}
		line = strings.TrimRight(line, "\r")
		if isCA65Line(line) {
			return true
		}
		gnu = gnu || isGNULine(line)
		local = local || isCA65Local(line)
		mnemonic = mnemonic || isMnemonicLine(line)
	}
	switch {
	case gnu:
		return false
	case local:
		return true
	case Detect(text, "") != "":
		return true
	}
	return cFolder && mnemonic
}

// isCA65Local reports a line that starts with ca65's cheap local label,
// "@name:".
func isCA65Local(line string) bool {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != '@' {
		return false
	}
	j := i + 1
	for j < len(line) && isWordByte(line[j]) {
		j++
	}
	return j > i+1 && j < len(line) && line[j] == ':'
}

// isGNULine reports a GNU assembler directive at the line start, or a
// register such as %eax, %r10 or %sp anywhere in it.
func isGNULine(line string) bool {
	t := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(t, ".") {
		w, _ := leadingWord(t[1:])
		switch w {
		case "globl", "section", "text", "type", "size", "thumb", "arm", "syntax", "intel_syntax",
			"att_syntax", "p2align", "balign", "file", "ident", "long", "quad", "asciz", "string":
			return true
		}
		if strings.HasPrefix(w, "cfi_") && len(w) > 4 {
			return true
		}
	}
	for i := 0; i < len(line); i++ {
		if line[i] != '%' {
			continue
		}
		j := i + 1
		for j < len(line) && line[j] >= 'a' && line[j] <= 'z' {
			j++
		}
		k := j - (i + 1) // lower case letters after the %
		if !(k >= 1 && k <= 3 || k >= 2 && k <= 4 && (line[i+1] == 'r' || line[i+1] == 'e')) {
			continue
		}
		for j < len(line) && line[j] >= '0' && line[j] <= '9' {
			j++
		}
		if j == len(line) || !isWordByte(line[j]) {
			return true
		}
	}
	return false
}

// isMnemonicLine reports a line with a documented 6502 mnemonic after
// white space, an optional label before it.
func isMnemonicLine(line string) bool {
	i := 0
	switch {
	case line == "":
		return false
	case line[0] == ':':
		i = 1
	case line[0] == '_' || line[0] == '@' || line[0] >= 'a' && line[0] <= 'z' || line[0] >= 'A' && line[0] <= 'Z':
		i = 1
		for i < len(line) && (isWordByte(line[i]) || line[i] == '@') {
			i++
		}
		if i < len(line) && line[i] == ':' {
			i++
		}
	}
	j := i
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	if j == i {
		return false
	}
	e := j
	for e < len(line) && isWordByte(line[e]) {
		e++
	}
	return e-j == 3 && m6502.IsLegal(strings.ToLower(line[j:e]))
}
