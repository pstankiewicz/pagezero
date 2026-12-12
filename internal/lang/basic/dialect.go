package basic

import (
	"path/filepath"
	"strings"

	"pagezero/internal/machine"
)

// A Dialect is BASIC V2 plus the words of a BASIC extension. The extension
// words are two byte tokens: the prefix $64 and a number (the 1-based
// position of the word in the dialect's table). Everything else is BASIC V2.
//
// The nil *Dialect and V2 both mean plain BASIC V2.
//
// BASIC 3.5 and BASIC 7.0 are dialects too, but with a table of their own
// instead of V2's words plus a prefix (machine.go).
type Dialect struct {
	ID   string // stable identifier: "v2", "simons", "tsb", "tsbneo"
	Name string // display name; product names are not translated
	// Aliases are other names the #dialect directive accepts.
	Aliases []string
	// Ext is the file extension (".sbs") that selects the dialect, or "".
	Ext   string
	words []string
	// mt is set for BASIC 3.5 and 7.0 only: the machine's own table.
	mt *machineTable
	// prof is the machine whose BASIC the dialect is: the C64 for V2 and
	// its extensions, the Plus/4 and the C128 for 3.5 and 7.0.
	prof  *machine.Profile
	first [26][]byte // positions (0-based) of the words that start with a letter, in table order
}

// PrefixToken is the first byte of every two byte dialect token.
const PrefixToken = 0x64

// Word is one dialect keyword.
type Word struct {
	Text string // lower case, as petcat writes it ("on error", "at(")
	Sub  byte   // second byte of the token (1-based table position)
	// Token is $64 and Sub for Simons' BASIC and TSB. For BASIC 3.5 and 7.0
	// it is the byte of the word ($CC-$FD) or its prefix and number
	// ($CE02, $FE0D); Sub is its low byte.
	Token uint16
}

func newDialect(id, name, ext string, aliases []string, words []string) *Dialect {
	d := &Dialect{ID: id, Name: name, Ext: ext, Aliases: aliases, words: words, prof: &machine.C64}
	for i, w := range words {
		if w == "" {
			continue
		}
		c := w[0]
		if c < 'a' || c > 'z' {
			panic("basic: dialect word " + w + " does not start with a letter")
		}
		d.first[c-'a'] = append(d.first[c-'a'], byte(i))
	}
	return d
}

// The dialects.
var (
	V2     = &Dialect{ID: "v2", Name: "BASIC V2", Aliases: []string{"basic", "basicv2"}, prof: &machine.C64}
	Simons = newDialect("simons", "Simons' BASIC", ".sbs", []string{"simon", "sb"}, simonsWords)
	TSB    = newDialect("tsb", "TSB", ".tsb", []string{"tuned"}, tsbWords)
	TSBneo = newDialect("tsbneo", "TSBneo", "", []string{"neo"}, tsbneoWords)
	// BASIC35 is the BASIC of the C16, C116 and Plus/4, BASIC7 that of the
	// C128. Only #dialect and a target's dialect key select them: they are
	// syntax for moving code, not programs for a C64.
	BASIC35 = newMachineDialect("basic35", "BASIC 3.5", []string{"3.5", "basic3.5", "c16", "plus4"}, &machine.Plus4, table35)
	BASIC7  = newMachineDialect("basic7", "BASIC 7.0", []string{"7", "7.0", "basic7.0", "c128"}, &machine.C128, table7)
	// X16 is the BASIC of the Commander X16: BASIC V2 and the X16's words
	// behind the prefix $CE (see machine_x16.go).
	X16 = newMachineDialect("x16", "X16 BASIC", []string{"cx16", "commanderx16", "basicx16"}, &machine.X16, tableX16)
	// BASIC65 is the BASIC of the MEGA65 (see machine_basic65.go).
	BASIC65 = newMachineDialect("basic65", "BASIC 65", []string{"65", "mega65", "basic10", "c65"}, &machine.MEGA65, table65)
)

func newMachineDialect(id, name string, aliases []string, p *machine.Profile, t *machineTable) *Dialect {
	return &Dialect{ID: id, Name: name, Aliases: aliases, mt: t, prof: p}
}

// Dialects lists every dialect, V2 first.
func Dialects() []*Dialect { return []*Dialect{V2, Simons, TSB, TSBneo, BASIC35, BASIC7, X16, BASIC65} }

// DialectByID finds a dialect by its ID or one of its aliases (case is
// ignored).
func DialectByID(id string) (*Dialect, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, d := range Dialects() {
		if d.ID == id {
			return d, true
		}
		for _, a := range d.Aliases {
			if a == id {
				return d, true
			}
		}
	}
	return nil, false
}

// DialectForPath returns the dialect a file extension stands for: Simons'
// BASIC for .sbs, TSB for .tsb, else V2.
func DialectForPath(path string) *Dialect {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".sbs":
		return Simons
	case ".tsb":
		return TSB
	}
	return V2
}

// DialectForMachine is the dialect of a file of a project for machine m
// when the source has no #dialect directive: the one of its extension
// (Simons' BASIC, TSB), else the machine's own BASIC (BASIC 3.5 on the
// Plus/4, 7.0 on the C128, V2 on the C64 and the VIC-20).
func DialectForMachine(path string, m machine.Profile) *Dialect {
	if d := DialectForPath(path); !d.IsV2() {
		return d
	}
	return DialectFor(m)
}

// IsV2 reports whether d adds no words to BASIC V2 and keeps its tokens.
func (d *Dialect) IsV2() bool { return d == nil || (len(d.words) == 0 && d.mt == nil) }

// IsMachine reports whether d is the BASIC of another machine (3.5, 7.0).
func (d *Dialect) IsMachine() bool { return d != nil && d.mt != nil }

// Machine returns the profile of the machine whose BASIC d is: the C64 for
// BASIC V2 (nil included) and its extensions, the Plus/4 for BASIC 3.5 and
// the C128 for BASIC 7.0.
func (d *Dialect) Machine() machine.Profile { return *d.mach() }

func (d *Dialect) mach() *machine.Profile {
	if d == nil || d.prof == nil {
		return &machine.C64
	}
	return d.prof
}

// LoadAddress is where a program of the dialect starts, the BASIC start of
// its machine: $0801 on the C64, $1001 for BASIC 3.5 and $1C01 for BASIC
// 7.0.
func (d *Dialect) LoadAddress() uint16 { return d.mach().BasicStart }

// MemoryEnd is the first address above the text area of the dialect's
// machine.
func (d *Dialect) MemoryEnd() int { return int(d.mach().BasicEnd) }

// ScreenLine is the longest line (as LIST shows it) the screen editor of the
// dialect's machine takes.
func (d *Dialect) ScreenLine() int { return d.mach().ScreenLineChars }

// TokenText returns the keyword a token stands for in the dialect: a byte
// of BASIC V2 (or of the machine's table), or $64 and a number for the words
// of Simons' BASIC and TSB.
func (d *Dialect) TokenText(tok uint16) (string, bool) {
	if d != nil && d.mt != nil {
		return d.mt.text(tok)
	}
	if tok >= 0x80 && tok <= tokenGo {
		return Keywords[tok-0x80].Text, true
	}
	if tok>>8 == PrefixToken {
		return d.WordFor(byte(tok))
	}
	return "", false
}

// Extended returns the dialect, or V2 for nil.
func (d *Dialect) orV2() *Dialect {
	if d == nil {
		return V2
	}
	return d
}

// Words lists the keywords of the dialect in table order (none for V2).
//
// For BASIC 3.5 and 7.0 these are the words behind those of BASIC V2: the
// one byte words first, then the words of the prefix tables.
func (d *Dialect) Words() []Word {
	if d == nil {
		return nil
	}
	if d.mt != nil {
		var out []Word
		for b := 0xcc; b < 0x100; b++ {
			if w, ok := d.mt.text(uint16(b)); ok {
				out = append(out, Word{Text: w, Sub: byte(b), Token: uint16(b)})
			}
		}
		for _, gr := range d.mt.groups {
			g := gr.prefix
			for n := 0; n < 0x100; n++ {
				if w, ok := d.mt.text(uint16(g)<<8 | uint16(n)); ok {
					out = append(out, Word{Text: w, Sub: byte(n), Token: uint16(g)<<8 | uint16(n)})
				}
			}
		}
		return out
	}
	out := make([]Word, 0, len(d.words))
	for i, w := range d.words {
		if w != "" {
			out = append(out, Word{Text: w, Sub: byte(i + 1), Token: PrefixToken<<8 | uint16(i+1)})
		}
	}
	return out
}

// WordFor returns the keyword of the token $64 sub.
func (d *Dialect) WordFor(sub byte) (string, bool) {
	if d == nil || sub == 0 || int(sub) > len(d.words) || d.words[sub-1] == "" {
		return "", false
	}
	return d.words[sub-1], true
}

// Lookup finds a dialect keyword by its text (lower case).
func (d *Dialect) Lookup(text string) (Word, bool) {
	if d == nil {
		return Word{}, false
	}
	if d.mt != nil {
		for _, w := range d.Words() {
			if w.Text == text {
				return w, true
			}
		}
		return Word{}, false
	}
	for i, w := range d.words {
		if w == text {
			return Word{Text: w, Sub: byte(i + 1), Token: PrefixToken<<8 | uint16(i+1)}, true
		}
	}
	return Word{}, false
}

// matchWord finds the dialect keyword at the start of s: the first one in
// table order that fits, as the tokenizer of Simons' BASIC and TSB takes it.
// Without fold the letters of s must be lower case (the tokenizer); with it
// case is ignored (the editor).
func (d *Dialect) matchWord(s []byte, fold bool) (Word, bool) {
	if d == nil || len(s) == 0 {
		return Word{}, false
	}
	if d.mt != nil { // BASIC 3.5, 7.0: one table, the words of V2 in it
		w, ok := d.mt.match(s, fold)
		return Word{Text: w.text, Sub: byte(w.tok), Token: w.tok}, ok
	}
	c := s[0]
	if fold {
		c = lower(c)
	}
	if c < 'a' || c > 'z' {
		return Word{}, false
	}
	for _, i := range d.first[c-'a'] {
		w := d.words[i]
		if len(s) < len(w) {
			continue
		}
		ok := true
		for x := 0; x < len(w); x++ {
			b := s[x]
			if fold {
				b = lower(b)
			}
			if b != w[x] {
				ok = false
				break
			}
		}
		if ok {
			return Word{Text: w, Sub: i + 1, Token: PrefixToken<<8 | uint16(i+1)}, true
		}
	}
	return Word{}, false
}

// matchAbbreviation is the dialect's part of the abbreviation rule of
// petcat: the last word in table order that starts with the n bytes. The
// dialect's words come after those of BASIC V2, so they win.
func (d *Dialect) matchAbbreviation(s []byte, n int) (Word, bool) {
	if d == nil || n == 0 || n > len(s) {
		return Word{}, false
	}
	if d.mt != nil {
		w, ok := d.mt.abbrev(s, n)
		return Word{Text: w.text, Sub: byte(w.tok), Token: w.tok}, ok
	}
	c := lower(s[0])
	if c < 'a' || c > 'z' {
		return Word{}, false
	}
	list := d.first[c-'a']
	for k := len(list) - 1; k >= 0; k-- {
		w := d.words[list[k]]
		if len(w) < n {
			continue
		}
		ok := true
		for x := 0; x < n; x++ {
			if lower(s[x]) != w[x] {
				ok = false
				break
			}
		}
		if ok {
			return Word{Text: w, Sub: list[k] + 1, Token: PrefixToken<<8 | uint16(list[k]+1)}, true
		}
	}
	return Word{}, false
}

// Directive is a "#dialect name" line of a source file.
type Directive struct {
	Line     int // 0-based source line
	Col, End int // columns of the whole directive text
	Name     string
	Dialect  *Dialect // nil when Name is not a dialect
	Effect   bool     // before the first program line, so it counts
}

const directiveWord = "#dialect"

// parseDirective reads a directive from one line (without its line break).
func parseDirective(text []byte) (name string, col, end int, ok bool) {
	i := 0
	for i < len(text) && isCSpace(text[i]) {
		i++
	}
	if len(text)-i < len(directiveWord) || strings.ToLower(string(text[i:i+len(directiveWord)])) != directiveWord {
		return "", 0, 0, false
	}
	j := i + len(directiveWord)
	if j < len(text) && !isCSpace(text[j]) {
		return "", 0, 0, false
	}
	k := j
	for k < len(text) && isCSpace(text[k]) {
		k++
	}
	e := k
	for e < len(text) && !isCSpace(text[e]) && text[e] != ';' {
		e++
	}
	return string(text[k:e]), i, e, true
}

// Directives lists the #dialect lines of src. Only a directive before the
// first line that holds a program (blank lines, ';' comments and other
// directives may come before it) takes effect, and only the first of them.
func Directives(src []byte) []Directive {
	var out []Directive
	program := false
	effective := false
	line := -1
	for pos := 0; pos <= len(src); {
		end := pos
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		line++
		text := src[pos:end]
		if end < len(src) && src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n' {
			end++
		}
		pos = end + 1
		if name, c, e, ok := parseDirective(text); ok {
			d, _ := DialectByID(name)
			dir := Directive{Line: line, Col: c, End: e, Name: name, Dialect: d}
			if !program && !effective {
				dir.Effect = true
				effective = true
			}
			out = append(out, dir)
			continue
		}
		// ';' is a comment in petcat text, "'" in structured BASIC (.sbas)
		if len(text) > 0 && text[0] != ';' && text[0] != '\'' && !isBlank(text) {
			program = true
		}
	}
	return out
}

// ResolveDialect returns the dialect of a source: the first effective
// #dialect directive with a known name, else def (nil means V2).
func ResolveDialect(src []byte, def *Dialect) *Dialect {
	for _, dir := range Directives(src) {
		if dir.Effect && dir.Dialect != nil {
			return dir.Dialect
		}
	}
	return def.orV2()
}

// isDirectiveLine reports whether a source line is a #dialect directive.
func isDirectiveLine(text []byte) bool {
	_, _, _, ok := parseDirective(text)
	return ok
}

// MatchWord finds the keyword of the dialect or of BASIC V2 at the start of s
// (ASCII case ignored), a word of the dialect first. tokenBytes is what it
// takes tokenized: 2 for a dialect word, 1 for BASIC V2.
func MatchWord(d *Dialect, s []byte) (text string, tokenBytes int, ok bool) {
	if w, found := d.matchWord(s, true); found {
		if d.mt != nil && w.Token < 0x100 {
			return w.Text, 1, true
		}
		return w.Text, 2, true
	}
	if k, found := MatchKeyword(s); found {
		return k.Text, 1, true
	}
	return "", 0, false
}

// ParseDirective reads a "#dialect name" line (without its line break).
func ParseDirective(text []byte) (name string, ok bool) {
	name, _, _, ok = parseDirective(text)
	return name, ok
}

// Problem says what is wrong with the directive: an unknown name, or a place
// where it does not count.
func (dir Directive) Problem() (Severity, string, bool) {
	sev, key, args, bad := dir.ProblemKey()
	if !bad {
		return 0, "", false
	}
	return sev, MessageText(key, args...), true
}

// ProblemKey is Problem as a message key (see messages.go) and its arguments.
func (dir Directive) ProblemKey() (sev Severity, key string, args []string, bad bool) {
	switch {
	case dir.Name == "":
		return Error, "bas_dir_name", nil, true
	case dir.Dialect == nil:
		return Error, "bas_dir_unknown", []string{dir.Name}, true
	case !dir.Effect:
		return Warning, "bas_dir_ignored", nil, true
	}
	return 0, "", nil, false
}
