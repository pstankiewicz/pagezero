// Package rascal supports Turbo Rascal (.ras programs and .tru units), the
// Pascal-like language of TRSE: colouring, a whole-file scanner, a light
// syntax check and the word lists for completion. The compiler is TRSE's;
// PageZero only calls it (see internal/toolchain).
package rascal

// keywords are the reserved words of Turbo Rascal, lower case (the language
// ignores case). The list follows the reserved words TRSE lists in its
// syntax table, without the words only other machines use.
var keywords = map[string]bool{
	"program": true, "unit": true, "var": true, "const": true, "type": true,
	"procedure": true, "function": true, "begin": true, "end": true,
	"if": true, "then": true, "else": true, "for": true, "to": true, "downto": true,
	"do": true, "while": true, "repeat": true, "until": true, "case": true, "of": true,
	"step": true, "break": true, "continue": true, "return": true,
	"and": true, "or": true, "xor": true, "not": true, "shl": true, "shr": true,
	"true": true, "false": true,
	"asm": true, "incbin": true, "incsid": true, "incnsf": true, "inline": true,
	"interrupt": true, "forward": true, "absolute": true, "at": true,
	"global": true, "pure": true, "pure_variable": true, "pure_number": true,
	"signed": true, "volatile": true, "compressed": true, "no_term": true,
	"invert": true, "unroll": true, "offpage": true, "onpage": true,
	"userdata": true, "record": true, "class": true, "public": true, "private": true,
	"sizeof": true, "length": true, "address": true, "stack": true, "wedge": true,
	"byte": true, "integer": true, "long": true, "word": true, "boolean": true,
	"string": true, "cstring": true, "pointer": true, "lpointer": true, "array": true,
}

// types are the keywords that name a type.
var types = map[string]bool{
	"byte": true, "integer": true, "long": true, "word": true, "boolean": true,
	"string": true, "cstring": true, "pointer": true, "lpointer": true, "array": true,
}

// IsKeyword reports whether w (any case) is a reserved word.
func IsKeyword(w string) bool { return keywords[lower(w)] }

// IsType reports whether w (any case) is a type keyword.
func IsType(w string) bool { return types[lower(w)] }

// Keywords lists the reserved words in a stable order, for completion.
func Keywords() []string { return append([]string(nil), keywordOrder...) }

var keywordOrder = []string{
	"program", "unit", "var", "const", "type", "procedure", "function", "begin", "end",
	"if", "then", "else", "for", "to", "downto", "do", "while", "repeat", "until",
	"case", "of", "step", "break", "continue", "return", "and", "or", "xor", "not",
	"shl", "shr", "true", "false", "asm", "incbin", "incsid", "inline", "interrupt",
	"forward", "absolute", "at", "global", "pure", "signed", "volatile", "compressed",
	"no_term", "invert", "unroll", "offpage", "onpage", "userdata", "record", "class",
	"public", "private", "sizeof", "length", "address",
	"byte", "integer", "long", "word", "boolean", "string", "cstring", "pointer",
	"lpointer", "array",
}

// Directives lists the @directives of TRSE, lower case and without the "@",
// in the order completion shows them.
func Directives() []string { return append([]string(nil), directiveOrder...) }

var directiveOrder = []string{
	"use", "define", "include", "ifdef", "ifndef", "if", "else", "endif",
	"donotremove", "ignoremethod", "projectsettings", "startblock", "endblock",
	"userdata", "export", "exportsubregion", "exportblackwhite", "exportcompressed",
	"exportprg2bin", "exportrgb8palette", "export_parallax_data", "importchar",
	"spritepacker", "spritecompiler", "deletefile", "copyfile", "addcpmheader",
	"addemulatorparam", "splitfile", "requirefile", "raiseerror", "raisewarning",
	"error", "macro", "endmacro", "compress", "execute", "vbmexport",
	"vbmexportcolor", "vbmexportchunk", "vbmcompilechunk", "vbmexportpixel",
	"exportframe", "pbmexport", "setvalue", "perlinnoise", "sparklefile",
	"addmonitorcommand", "setcompressionweights", "vicmemoryconfig", "krillsloader",
	"pathtool", "donotprefixunit", "donotprefix", "ignoresystemheaders", "pixellab",
	"startassembler", "endassembler", "bin2inc", "generate", "compile", "charset",
	"loop", "convert", "fsb", "cpcexport0", "cpcexporttile0", "cpcexportpal",
	"compile_akg_music",
}

var directives = func() map[string]bool {
	m := make(map[string]bool, len(directiveOrder))
	for _, d := range directiveOrder {
		m[lower(d)] = true
	}
	return m
}()

// isLineDirective reports whether d (lower case) is a directive that fills
// its line: what follows it on the line is its argument, not code.
func isLineDirective(d string) bool { return directives[d] }

func lower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}
