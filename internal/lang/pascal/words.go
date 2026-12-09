// Package pascal supports Pascal sources (.pas) for the C64 in two dialects
// of the 1980s: Oxford Pascal (Limbic Systems / Oxford Computer Systems, a
// p-code compiler for the C64, 1984) and Pascal 64 (Data Becker, sold by
// Abacus as PASCAL 64, a compiler that reads a BASIC program). It has the
// word table, a scanner, the colouring lexer, the definitions of a file
// (outline, completion), light checks, and the Oxford Pascal guest, the one
// dialect whose program PageZero can type into the emulator (see package
// guest). Pascal 64 is editor only.
package pascal

import (
	"sort"
	"strings"
	"sync"
)

// Dialects of the target key dialect.
const (
	Oxford   = "oxford"
	Pascal64 = "pascal64"
)

// ValidDialect reports "", "oxford" or "pascal64".
func ValidDialect(d string) bool { return d == "" || d == Oxford || d == Pascal64 }

// Groups of words, for the completion detail and the help.
const (
	GroupStructure = "structure" // reserved words
	GroupOperator  = "operator"  // reserved words that are operators
	GroupType      = "type"      // standard types
	GroupConstant  = "constant"  // standard constants
	GroupProcedure = "procedure" // standard procedures (statements)
	GroupFunction  = "function"  // standard functions
)

// Word is one word of the language.
type Word struct {
	Name  string // lower case
	Group string
	// Dialect is "" for standard Pascal, "oxford" or "pascal64" for a word
	// that only that dialect has (a word of both says "oxford" here).
	Dialect string
	// Both says the word is an extension of both dialects (poke).
	Both bool
}

// table is "group|dialect|words", the words separated by blanks. The
// reserved words and the standard names follow the Oxford Pascal manual
// (section 3.1) and the Jensen and Wirth report; the extensions follow the
// Oxford Pascal manual (3.9) and the Pascal 64 manual (chapter 14).
const table = `structure||program label const type var procedure function begin end if then else case of while do repeat until for to downto goto with record array set file packed forward
structure|oxford|extern
structure|pascal64|external
operator||and or not div mod in
type||integer real boolean char text
type|pascal64|string
constant||true false nil maxint
constant|pascal64|error
procedure||write writeln read readln get put reset rewrite page new dispose pack unpack
procedure|oxford|close poke origin vdu envel voice volume border screen pen paper ink hires window plot wrhex wrhex2 iotrap restore settime chain
procedure|pascal64|close poke sys seek exit graphic screenclear plot unplot sprite interrupt fillchar str listinit sst
function||abs sqr sqrt sin cos arctan exp ln trunc round ord chr succ pred odd eof eoln
function|oxford|peek getkey examine rdhex ioerror andb orb xorb notb shl shr random hours minutes seconds
function|pascal64|peek tan rnd length val
`

var (
	once  sync.Once
	words []Word
	index map[string]int
)

func load() {
	once.Do(func() {
		index = map[string]int{}
		for _, line := range strings.Split(table, "\n") {
			parts := strings.SplitN(line, "|", 3)
			if len(parts) != 3 {
				continue
			}
			for _, w := range strings.Fields(parts[2]) {
				if i, dup := index[w]; dup {
					words[i].Both = true
					continue
				}
				index[w] = len(words)
				words = append(words, Word{Name: w, Group: parts[0], Dialect: parts[1]})
			}
		}
		sort.SliceStable(words, func(i, j int) bool { return words[i].Name < words[j].Name })
		for i := range words {
			index[words[i].Name] = i
		}
	})
}

// Lookup finds a word by its lower case name.
func Lookup(name string) (Word, bool) {
	load()
	if i, ok := index[name]; ok {
		return words[i], true
	}
	return Word{}, false
}

// All lists the words, sorted by name. The slice is shared; do not change it.
func All() []Word {
	load()
	return words
}

// IsReserved reports a reserved word or an operator word (colouring: a
// keyword).
func IsReserved(name string) bool {
	w, ok := Lookup(name)
	return ok && (w.Group == GroupStructure || w.Group == GroupOperator)
}
