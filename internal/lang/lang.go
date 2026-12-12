// Package lang picks the language support for a file.
package lang

import (
	"path/filepath"
	"strings"

	"pagezero/internal/lang/asm"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/clang"
	"pagezero/internal/lang/comal"
	"pagezero/internal/lang/forth"
	"pagezero/internal/lang/logo"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/lang/prog8"
	"pagezero/internal/lang/rascal"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/syntax"
)

// Language is the support PageZero has for one kind of source file.
type Language struct {
	ID    string // stable identifier, not translated: "basic", "asm", "text"
	Name  string // display name; product names are not translated
	Lexer syntax.Lexer
}

var (
	BasicV2    = Language{ID: "basic", Name: "BASIC V2", Lexer: basic.Lexer{}}
	Structured = Language{ID: "sbasic", Name: "Structured BASIC", Lexer: sbasic.Lexer{}}
	// Simons' BASIC and TSB are BASIC V2 with the words of an extension;
	// their ID is "basic" too, so everything keyed by it works for them.
	SimonsBasic = Language{ID: "basic", Name: "Simons' BASIC", Lexer: basic.Lexer{Dialect: basic.Simons}}
	TSBasic     = Language{ID: "basic", Name: "TSB", Lexer: basic.Lexer{Dialect: basic.TSB}}
	Assembly    = Language{ID: "asm", Name: "6502 assembly", Lexer: asm.Lexer{}}
	Prog8       = Language{ID: "prog8", Name: "Prog8", Lexer: prog8.Lexer{}}
	Forth       = Language{ID: "forth", Name: "durexForth", Lexer: forth.Lexer{}}
	Comal       = Language{ID: "comal", Name: "COMAL 80", Lexer: comal.Lexer{}}
	Pascal      = Language{ID: "pascal", Name: "Pascal", Lexer: pascal.Lexer{}}
	Logo        = Language{ID: "logo", Name: "C64 Logo", Lexer: logo.Lexer{}}
	Rascal      = Language{ID: "rascal", Name: "Turbo Rascal", Lexer: rascal.Lexer{}}
	C           = Language{ID: "c", Name: "C", Lexer: clang.Lexer{}}
	PlainText   = Language{ID: "text", Name: "", Lexer: nil}
)

// ForPath picks the language from the file name. The extension is
// compared without case, as file systems on Windows and macOS do.
func ForPath(path string) Language {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bas":
		return BasicV2
	case ".sbs":
		return SimonsBasic
	case ".tsb":
		return TSBasic
	case ".sbas":
		return Structured
	case ".p8":
		return Prog8
	case ".fs", ".fth", ".4th":
		return Forth
	case ".lgo", ".logo":
		return Logo
	case ".cml":
		return Comal
	case ".pas":
		return Pascal
	case ".ras", ".tru":
		return Rascal
	case ".c", ".h":
		return C
	case ".asm", ".s", ".a", ".tas", ".inc", ".a65", ".65s":
		return Assembly
	}
	return PlainText
}
