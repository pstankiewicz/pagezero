// Package helpref is the reference that F1 opens for a word of the language
// the caret is in: BASIC V2 keywords, 6502 opcodes (documented and not),
// the directives of ACME, 64tass, KickAssembler, ca65 and DASM, the library
// of oscar64 and the words of Prog8. Every page has what it does, its
// syntax, the common errors and a paste-ready example in the right dialect.
//
// The texts are written for PageZero (own words, English and Polish) and
// live in data/*.txt, embedded in the binary and parsed on the first use of
// each file, so nothing is read at start-up. The tables that exist in code
// (token values, opcode modes, bytes, cycles and flags) are not repeated in
// the texts: they are read from internal/lang/basic and internal/m6502.
package helpref

import (
	"embed"
	"sort"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/lang/asm"
	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
	"pagezero/internal/zdata"
)

//go:embed data/*.txt.z
var dataFS embed.FS

// Dialects of the assembler directives, as the assembler settings name them.
const (
	ACME   = "acme"
	Tass   = "64tass"
	Kick   = "kickass"
	CA65   = "ca65"
	DASM   = "dasm"
	Oscar  = "oscar64"
	Prog8  = "prog8"
	Forth  = "forth"
	Logo   = "logo"
	Rascal = "rascal"
	Comal  = "comal"
	Pascal = "pascal"
	lblSrc = "labels"
	basSrc = "basic"
	opSrc  = "opcodes"
	op45   = "opcodes45"

	simonsSrc  = "simons"
	tsbSrc     = "tsb"
	cbmSrc     = "cbm"
	x16Src     = "x16"
	basic65Src = "basic65"
	sbasSrc    = "sbasic"
)

// Dialects lists the assemblers that have directive pages.
var Dialects = []string{ACME, Tass, Kick, CA65, DASM}

var (
	mu     sync.Mutex
	loaded = map[string]*file{}
)

// load parses a data file once.
func load(name string) *file {
	mu.Lock()
	defer mu.Unlock()
	if f, ok := loaded[name]; ok {
		return f
	}
	f := parse("")
	if z, err := dataFS.ReadFile("data/" + name + ".txt.z"); err == nil {
		f = parse(zdata.String(z))
	}
	loaded[name] = f
	return f
}

// Doc is one page of the reference.
type Doc struct {
	Title    string // for the header of the help panel
	Markdown string // the page, in the markdown subset of the hovers
	Example  string // paste-ready text, "" when the page has none; ends with a line break
}

// Lang normalises a language code: "pl" or "en".
func Lang(code string) string {
	if strings.HasPrefix(strings.ToLower(code), "pl") {
		return "pl"
	}
	return "en"
}

// Keys lists the main names of a source ("basic", "opcodes", a dialect,
// "oscar64" or "prog8"), in the order of the file. Tests and indexes use it.
func Keys(source string) []string {
	f := load(source)
	out := make([]string, 0, len(f.entries))
	for _, e := range f.entries {
		out = append(out, e.keys[0])
	}
	return out
}

// Known lists, sorted, every name a source answers to (main names and
// aliases).
func Known(source string) []string {
	f := load(source)
	out := make([]string, 0, len(f.index))
	for k := range f.index {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// markdown assembles a page: head line, syntax, text, errors, example.
func markdown(f, lbl *file, lang string, head string, e *entry, example string) string {
	var b strings.Builder
	b.WriteString(head + "\n\n")
	if e.syntax != "" {
		b.WriteString("**" + lbl.label("syntax", lang) + "** `" + e.syntax + "`\n\n")
	}
	if t := pick(e.text, lang); t != "" {
		b.WriteString(t + "\n\n")
	}
	if t := pick(e.errs, lang); t != "" {
		b.WriteString("**" + lbl.label("errors", lang) + "** " + t + "\n\n")
	}
	if example != "" {
		b.WriteString("**" + lbl.label("example", lang) + "**\n")
		for _, l := range strings.Split(strings.TrimRight(example, "\n"), "\n") {
			b.WriteString("    " + l + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func exampleOf(e *entry, dialect string) string {
	if len(e.ex) == 0 {
		return ""
	}
	var b strings.Builder
	for _, l := range e.ex {
		b.WriteString(expand(l, dialect))
		b.WriteByte('\n')
	}
	return b.String()
}

// ---- BASIC ----

// BASIC returns the page of a BASIC V2 keyword as the user wrote it
// ("print", "PRINT#", "?", "tab(" or "tab"). It reports false for a word that
// is not a keyword.
func BASIC(lang, word string) (Doc, bool) { return BASICIn(lang, nil, word) }

// BASICIn is BASIC for a program of a dialect: for BASIC 3.5 and 7.0 the
// abbreviation is the one of that BASIC (in 7.0 pO is POT, not POKE).
func BASICIn(lang string, d *basic.Dialect, word string) (Doc, bool) {
	lang = Lang(lang)
	w := strings.ToLower(strings.TrimSpace(word))
	if w == "?" {
		w = "print"
	}
	f, lbl := load(basSrc), load(lblSrc)
	e := f.index[w]
	if e == nil && !strings.HasSuffix(w, "(") {
		e = f.index[w+"("]
	}
	if e == nil {
		return Doc{}, false
	}
	name := e.keys[0]
	head := "**" + strings.ToUpper(name) + "**"
	var tok int
	for _, k := range basic.Keywords {
		if k.Text == name {
			tok = int(k.Token)
			head += " · " + lbl.label("token", lang) + " $" + hex2(tok)
			break
		}
	}
	if ab := basic.AbbreviationIn(d, name); ab != "" {
		head += " · " + lbl.label("abbr", lang) + " `" + ab + "`"
	} else if isWordKeyword(name) {
		head += " · " + lbl.label("noabbr", lang)
	}
	ex := exampleOf(e, "")
	return Doc{Title: strings.ToUpper(name), Markdown: markdown(f, lbl, lang, head, e, ex), Example: ex}, true
}

// BASICDialect returns the page of a word of a BASIC extension (dialect ID
// "simons", "tsb" or "tsbneo"; the word as the dialect table spells it, or
// "$", "%" and "@"). It reports false for a word that has no page.
func BASICDialect(lang, dialect, word string) (Doc, bool) {
	lang = Lang(lang)
	d, ok := basic.DialectByID(dialect)
	if !ok || d.IsV2() {
		return Doc{}, false
	}
	w := strings.ToLower(strings.TrimSpace(word))
	if w == "" {
		return Doc{}, false
	}
	if d.IsMachine() {
		return machinePage(lang, d, w)
	}
	srcs := []string{simonsSrc}
	if d != basic.Simons {
		srcs = []string{tsbSrc, simonsSrc}
	}
	lbl := load(lblSrc)
	for _, src := range srcs {
		f := load(src)
		e := f.index[w]
		if e == nil {
			continue
		}
		head := "**" + strings.ToUpper(w) + "** · " + d.Name
		if x, ok := d.Lookup(w); ok {
			head += " · " + lbl.label("token", lang) + " $64 $" + hex2(int(x.Sub))
		}
		ex := exampleOf(e, "")
		return Doc{Title: strings.ToUpper(w), Markdown: markdown(f, lbl, lang, head, e, ex), Example: ex}, true
	}
	return Doc{}, false
}

// Structured returns the page of a word of structured BASIC (.sbas) that
// BASIC V2 does not have: "proc", "end function", "select case", "until" ...
func Structured(lang, word string) (Doc, bool) {
	lang = Lang(lang)
	w := strings.ToLower(strings.Join(strings.Fields(word), " "))
	f, lbl := load(sbasSrc), load(lblSrc)
	e := f.index[w]
	if e == nil {
		return Doc{}, false
	}
	head := "**" + strings.ToUpper(e.keys[0]) + "** · structured BASIC"
	ex := exampleOf(e, "")
	return Doc{Title: strings.ToUpper(e.keys[0]), Markdown: markdown(f, lbl, lang, head, e, ex), Example: ex}, true
}

// machineSrc is the data file of a machine's BASIC: the X16's words have
// pages of their own (COLOR, CHAR, JOY ... mean other things there), and so
// have BASIC 65's (only the main ones; the others have no page).
func machineSrc(d *basic.Dialect) string {
	switch d {
	case basic.X16:
		return x16Src
	case basic.BASIC65:
		return basic65Src
	}
	return cbmSrc
}

// machinePage is the page of a word of BASIC 3.5, 7.0 or the X16's BASIC.
func machinePage(lang string, d *basic.Dialect, w string) (Doc, bool) {
	f, lbl := load(machineSrc(d)), load(lblSrc)
	e := f.index[w]
	x, own := d.Lookup(w)
	if e == nil || !own {
		return Doc{}, false
	}
	tok := "$" + hex2(int(x.Token&0xff))
	if x.Token > 0xff {
		tok = "$" + hex2(int(x.Token>>8)) + " " + tok
	}
	head := "**" + strings.ToUpper(w) + "** · " + d.Name + " · " + lbl.label("token", lang) + " " + tok
	if ab := basic.AbbreviationIn(d, w); ab != "" {
		head += " · " + lbl.label("abbr", lang) + " `" + ab + "`"
	} else if isWordKeyword(w) {
		head += " · " + lbl.label("noabbr", lang)
	}
	ex := exampleOf(e, "")
	return Doc{Title: strings.ToUpper(w), Markdown: markdown(f, lbl, lang, head, e, ex), Example: ex}, true
}

// Summary is the one paragraph that says what a word of BASIC 3.5 or 7.0
// does, in the language, for the hover and the completion list; "" when
// the dialect does not have the word.
func Summary(lang string, d *basic.Dialect, word string) string {
	if !d.IsMachine() {
		return ""
	}
	if _, ok := d.Lookup(word); !ok {
		return ""
	}
	e := load(machineSrc(d)).index[word]
	if e == nil {
		return ""
	}
	return pick(e.text, Lang(lang))
}

func isWordKeyword(s string) bool {
	return s != "" && s[0] >= 'a' && s[0] <= 'z'
}

func hex2(v int) string {
	s := strings.ToUpper(strconv.FormatInt(int64(v), 16))
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}

// Abbreviation returns the way to type a keyword with a shifted letter
// ("pO" for poke, "?" for print), or "" when it has none. The tokenizer
// gives it, so the page and the tokenizer cannot disagree.
func Abbreviation(keyword string) string {
	return basic.Abbreviation(keyword)
}

// ---- opcodes ----

// Opcode returns the page of a 6502 mnemonic for an assembler dialect (any case; the names other
// assemblers use for undocumented opcodes work too). titleOf gives the
// translated one-line title of a documented mnemonic ("LDA"), or "" to use
// the page's own. The table of modes, bytes, cycles and flags is built from
// the opcode matrix.
func Opcode(lang, dialect, word string, titleOf func(mnemonic string) string) (Doc, bool) {
	return OpcodeCPU(m6502.NMOS6502, lang, dialect, word, titleOf)
}

// OpcodeCPU is Opcode for a CPU variant. On the 65C02 (Commander X16) the
// table is the 65C02's, and the pages of STZ, BRA, PHX and the others exist;
// on the 6502 those mnemonics have no page. On the 45GS02 (MEGA65) the table
// adds the prefixed opcodes, and its own words have pages.
func OpcodeCPU(cpu m6502.Variant, lang, dialect, word string, titleOf func(mnemonic string) string) (Doc, bool) {
	lang = Lang(lang)
	f, lbl := load(opSrc), load(lblSrc)
	w := strings.ToLower(strings.TrimSpace(word))
	e := f.index[w]
	// The 45GS02's own words (and its STZ, which stores Z) have pages of
	// their own, with their own titles; on another CPU they have none.
	if cpu == m6502.M45GS02 {
		if f45 := load(op45); f45.index[w] != nil {
			f, e, titleOf = f45, f45.index[w], nil
		}
	}
	if e == nil || cpu == m6502.NMOS6502 && IsCMOSPage(e.keys[0]) {
		return Doc{}, false
	}
	main := strings.ToUpper(e.keys[0])
	title := pick(e.title, lang)
	if titleOf != nil {
		if t := titleOf(main); t != "" {
			title = t
		}
	}
	head := "**" + main + "**"
	if title != "" {
		head += " — " + title
	}
	if len(e.keys) > 1 {
		names := make([]string, 0, len(e.keys)-1)
		for _, k := range e.keys[1:] {
			names = append(names, strings.ToUpper(k))
		}
		head += " (" + lbl.label("also", lang) + " " + strings.Join(names, ", ") + ")"
	}
	ex := opcodeExample(e, dialect)
	md := markdown(f, lbl, lang, head, e, ex)
	// The table goes after the head, before the prose.
	tbl, flags, illegal := opcodeTable(cpu, main, lbl, lang)
	var b strings.Builder
	b.WriteString(head + "\n\n")
	if flags != "" {
		b.WriteString("**" + lbl.label("flags", lang) + "** " + flags + "\n\n")
	}
	b.WriteString(tbl + "\n")
	if illegal {
		b.WriteString(lbl.label("illegal", lang) + "\n")
	}
	b.WriteString("\n")
	rest := strings.TrimPrefix(md, head+"\n\n")
	b.WriteString(rest)
	return Doc{Title: main, Markdown: strings.TrimRight(b.String(), "\n"), Example: ex}, true
}

// opcodeTable lists the opcodes of a mnemonic from the matrix.
func opcodeTable(cpu m6502.Variant, main string, lbl *file, lang string) (table, flags string, illegal bool) {
	matrix := m6502.TableFor(cpu)
	var b strings.Builder
	b.WriteString("| " + lbl.label("mode", lang) + " | " + lbl.label("syntax", lang) + " | " + lbl.label("opcode", lang) +
		" | " + lbl.label("bytes", lang) + " | " + lbl.label("cycles", lang) + " |\n|---|---|---|---|---|\n")
	var fl m6502.Flags
	haveFlags := false
	for code := 0; code < 256; code++ {
		o := matrix[code]
		if o.Mnemonic != main || cpu != m6502.NMOS6502 && !cpu.Available(&o) {
			continue
		}
		if !haveFlags || !o.Illegal && !illegalFirst(matrix, main) {
			fl, haveFlags = o.Flags, true
		}
		mark := ""
		if o.Illegal {
			mark = "*"
			illegal = true
		}
		cyc := strconv.Itoa(int(o.Cycles))
		switch o.Extra {
		case m6502.ExtraPage:
			cyc += lbl.label("plus_page", lang)
		case m6502.ExtraBranch:
			cyc = lbl.label("branch_cycles", lang)
		}
		syn := strings.TrimSpace(main + " " + o.Mode.Syntax())
		b.WriteString("| " + asm.ModeName(o.Mode) + " | `" + syn + "` | $" + hex2(code) + mark + " | " + strconv.Itoa(int(o.Size)) + " | " + cyc + " |\n")
	}
	if cpu == m6502.M45GS02 {
		// The prefixed forms: [zp],Z after $EA, the Q instructions after
		// $42 $42.
		for i := range m6502.Prefixed45GS02 {
			o := &m6502.Prefixed45GS02[i]
			if o.Mnemonic != main {
				continue
			}
			if !haveFlags {
				fl, haveFlags = o.Flags, true
			}
			code := ""
			for _, p := range m6502.PrefixBytes(o.Prefix) {
				code += "$" + hex2(int(p)) + " "
			}
			syn := strings.TrimSpace(main + " " + o.Mode.Syntax())
			b.WriteString("| " + asm.ModeName(o.Mode) + " | `" + syn + "` | " + code + "$" + hex2(int(o.Code)) + " | " + strconv.Itoa(int(o.Size)) + " | " + m6502.CyclesString(int(o.Cycles)) + " |\n")
		}
	}
	if haveFlags {
		flags = strings.Join(strings.Split(fl.String(), ""), " ")
		if flags == "" {
			flags = lbl.label("flags_none", lang)
		}
	}
	return strings.TrimRight(b.String(), "\n"), flags, illegal
}

// illegalFirst reports whether the mnemonic exists only as undocumented
// opcodes (so their flags are the ones to show).
func illegalFirst(matrix *[256]m6502.Opcode, main string) bool {
	for code := 0; code < 256; code++ {
		if o := matrix[code]; o.Mnemonic == main && !o.Illegal {
			return false
		}
	}
	return true
}

// ---- directives and libraries ----

// Directive returns the page of an assembler directive in a dialect (ACME,
// Tass, Kick, CA65 or DASM): the word may be written with its "." or "!".
func Directive(lang, dialect, word string) (Doc, bool) {
	return lookup(lang, dialect, word, dialectLabel(dialect))
}

func dialectLabel(d string) string {
	switch d {
	case ACME:
		return "ACME"
	case Tass:
		return "64tass"
	case Kick:
		return "KickAssembler"
	case CA65:
		return "ca65"
	case DASM:
		return "DASM"
	case Oscar:
		return "oscar64"
	case Prog8:
		return "Prog8"
	case Forth:
		return "durexForth"
	case Logo:
		return "C64 Logo"
	case Rascal:
		return "Turbo Rascal"
	case Comal:
		return "COMAL 80"
	case Pascal:
		return "Pascal"
	}
	return d
}

// C returns the page of a name of the oscar64 library or a pragma of it.
func C(lang, word string) (Doc, bool) { return lookup(lang, Oscar, word, "oscar64") }

// Prog8Word returns the page of a Prog8 statement or library routine.
func Prog8Word(lang, word string) (Doc, bool) { return lookup(lang, Prog8, word, "Prog8") }

// ForthWord returns the page of a durexForth word. An assembler mnemonic is
// found by its name without the comma and the mode ("lda,#" gives "lda").
func ForthWord(lang, word string) (Doc, bool) {
	if d, ok := lookup(lang, Forth, word, "durexForth"); ok {
		return d, true
	}
	if i := strings.IndexByte(word, ','); i > 0 {
		return lookup(lang, Forth, word[:i], "durexForth")
	}
	return Doc{}, false
}

// ComalWord returns the page of a COMAL 80 keyword or package procedure.
func ComalWord(lang, word string) (Doc, bool) { return lookup(lang, Comal, word, "COMAL 80") }

// LogoWord returns the page of a Commodore 64 Logo primitive (long name or
// abbreviation, any case).
func LogoWord(lang, word string) (Doc, bool) { return lookup(lang, Logo, word, "C64 Logo") }

// PascalWord returns the page of a Pascal word (standard, Oxford Pascal or
// Pascal 64).
func PascalWord(lang, word string) (Doc, bool) { return lookup(lang, Pascal, word, "Pascal") }

// RascalWord returns the page of a Turbo Rascal statement, directive or
// built-in method.
func RascalWord(lang, word string) (Doc, bool) { return lookup(lang, Rascal, word, "Turbo Rascal") }

func lookup(lang, source, word, what string) (Doc, bool) {
	lang = Lang(lang)
	f, lbl := load(source), load(lblSrc)
	w := strings.ToLower(strings.TrimSpace(word))
	e := f.index[w]
	if e == nil && len(w) > 1 && (w[0] == '.' || w[0] == '!' || w[0] == '#' || w[0] == '%') {
		e = f.index[w[1:]]
	}
	if e == nil && source == Prog8 {
		// txt.print_ub: the page of the module's routine, or of its stem.
		if i := strings.LastIndexByte(w, '.'); i > 0 {
			e = f.index[w[i+1:]]
		}
	}
	if e == nil {
		return Doc{}, false
	}
	name := strings.TrimSpace(word)
	head := "**" + name + "** · " + what
	ex := exampleOf(e, source)
	if source == ACME || source == Tass || source == Kick || source == DASM {
		ex = withOrigin(ex, source)
	}
	return Doc{Title: name, Markdown: markdown(f, lbl, lang, head, e, ex), Example: ex}, true
}

// ---- examples in the dialect of the file ----

// expand replaces the placeholders of an example line: {org ADDR}, {byte}
// and {word} become what the assembler of the dialect writes. The text
// outside braces is copied; an unknown or unterminated brace stays as it is.
func expand(line, dialect string) string {
	if !strings.Contains(line, "{") {
		return line
	}
	var b strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '{' {
			b.WriteByte(line[i])
			i++
			continue
		}
		j := strings.IndexByte(line[i:], '}')
		if j < 0 {
			b.WriteString(line[i:])
			break
		}
		tag := line[i+1 : i+j]
		name, arg, _ := strings.Cut(tag, " ")
		switch name {
		case "org":
			b.WriteString(orgText(dialect, strings.TrimSpace(arg)))
		case "byte":
			b.WriteString(byteText(dialect))
		case "word":
			b.WriteString(wordText(dialect))
		default:
			b.WriteString(line[i : i+j+1])
		}
		i += j + 1
	}
	return b.String()
}

// Expand makes an example for a dialect ("" and "zpasm" mean ACME): the
// placeholders {org $C000}, {byte} and {word} are replaced.
func Expand(example, dialect string) string {
	rows := strings.Split(example, "\n")
	for i, r := range rows {
		rows[i] = expand(r, dialect)
	}
	return strings.Join(rows, "\n")
}

func orgText(d, addr string) string {
	switch d {
	case Kick:
		return "*=" + addr
	case CA65:
		return ".org " + addr
	case DASM:
		return "org " + addr
	}
	return "* = " + addr
}

func byteText(d string) string {
	if d == ACME || d == "" || d == "zpasm" {
		return "!byte"
	}
	return ".byte"
}

func wordText(d string) string {
	if d == ACME || d == "" || d == "zpasm" {
		return "!word"
	}
	return ".word"
}

// IsCMOSPage reports whether a page of the opcode reference is of an
// instruction that only the 65C02 has (STZ, BRA, ...).
func IsCMOSPage(main string) bool { return m6502.IsCMOSMnemonicFold([]byte(main)) }
