package asm

import "strings"

// directiveNames are the names (without the leading "." or "!") that start a
// directive of ACME, 64tass, KickAssembler or ca65. A word in column 0 that
// is one of them is a directive, not a label.
var directiveNames = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
		to source src binary bin byte by 08 word wo 16 be16 le16 24 32 fill fi align skip text tx pet raw scr
		scrxor macro if ifdef ifndef for do while zone zn cpu set initmem pseudopc realpc warn error serious
		eof endoffile addr address convtab ct sl symbollist xor
		include binclude enc cdef edef logical here proc pend block bend endif else elsif rept next endm
		endmacro function endf segment send section dsection page endp null shift shiftl ptext char sint lint
		long dword dint rta offs as al xs xl autsiz mansiz var let const comment endc weak endweak struct ends
		union endu dstruct dunion
		pc import importonce print printnow label namespace filenamespace pseudocommand return eval encoding
		assert asserterror watch break memblock plugin modify disk file fillword lohifill zp define importbinary
		endproc export exportzp importzp global globalzp res setcpu autoimport macpack feature asciiz lobytes
		hibytes bankbytes zeropage rodata bss code data scope endscope endstruct enum endenum endunion mac
		endmac delmacro exitmacro exitmac repeat endrep endrepeat elseif ifblank ifnblank ifconst ifp02
		undefine local localchar org reloc warning fatal out incbin dbyt faraddr tag charmap fopt fileopt
		debuginfo case smart p02 pc02 a8 a16 i8 i16 condes constructor destructor forceimport interruptor
		linecont list listbytes pagelength dbg ascii`) {
		m[w] = true
	}
	return m
}()

// isDirectiveWord reports whether word is "." or "!" and a directive name.
func isDirectiveWord(word string) bool {
	return len(word) > 1 && (word[0] == '.' || word[0] == '!') && directiveNames[strings.ToLower(word[1:])]
}

// Dialects the completion knows directive lists of.
const (
	DialectACME    = "acme"
	DialectTass    = "64tass"
	DialectKick    = "kickass"
	DialectCA65    = "ca65"
	DialectDASM    = "dasm"
	DialectDefault = DialectACME
)

var directiveLists = map[string][]string{
	DialectACME: {
		"!to", "!source", "!binary", "!byte", "!word", "!fill", "!align", "!text", "!pet", "!scr",
		"!macro", "!if", "!ifdef", "!for", "!zone", "!cpu", "!pseudopc", "!set", "!warn", "!error",
	},
	DialectTass: {
		".byte", ".word", ".text", ".null", ".fill", ".align", ".include", ".binary", ".cpu", ".enc",
		".logical", ".here", ".proc", ".pend", ".block", ".bend", ".if", ".else", ".endif", ".macro",
		".endm", ".rept", ".next", ".var",
	},
	DialectKick: {
		".byte", ".word", ".text", ".fill", ".align", ".import", ".pc", ".const", ".var", ".label",
		".macro", ".function", ".for", ".if", ".print", ".encoding", ".namespace", "BasicUpstart2",
	},
	DialectCA65: {
		".byte", ".word", ".addr", ".res", ".asciiz", ".lobytes", ".hibytes", ".segment", ".code",
		".rodata", ".data", ".bss", ".zeropage", ".proc", ".endproc", ".scope", ".endscope", ".import",
		".importzp", ".export", ".exportzp", ".global", ".include", ".incbin", ".macro", ".endmacro",
		".if", ".else", ".endif", ".ifdef", ".repeat", ".endrep", ".define", ".setcpu", ".macpack",
		".org", ".lobyte", ".hibyte", ".struct", ".endstruct",
	},
	// DASM writes its directives with no prefix, indented.
	DialectDASM: {
		"processor", "org", "rorg", "rend", "seg", "seg.u", "byte", "word", "long", "dc.b", "dc.w",
		"dc.l", "ds", "ds.b", "ds.w", "align", "include", "incbin", "incdir", "equ", "eqm", "set",
		"mac", "endm", "if", "ifconst", "ifnconst", "else", "endif", "eif", "repeat", "repend",
		"subroutine", "echo", "err", "list", "hex", "trace", "end",
	},
}

// Directives lists the directives to offer in a dialect ("acme", "64tass",
// "kickass", "ca65", "dasm"); an unknown dialect gets ACME's.
func Directives(dialect string) []string {
	if l, ok := directiveLists[dialect]; ok {
		return l
	}
	return directiveLists[DialectDefault]
}

// IsDirective reports whether word is a "." or "!" directive of one of the
// supported assemblers.
func IsDirective(word string) bool { return isDirectiveWord(word) }
