// Package cheaders indexes the C headers of the selected toolchain (cc65): the
// functions with the prototype and the comment cc65 puts under it, the macros
// and constants (COLOR_BLUE, VIC) and the layout of the register structs
// (struct __vic2), so that VIC.bordercolor is known to be $D020. The editor
// uses it for hover and completion when clangd is absent or does not answer.
//
// The headers are read from the user's install at run time; nothing of cc65's
// is copied into PageZero. This is not a C parser, only enough of the headers'
// regular layout. Every scan is a single hand-written pass over the text (no
// regular expressions), and the number of files, their size and the number of
// entries are capped.
//
// Ported from c64_asm/cheaders.py of the C64 Studio plugin (MIT), see
// THIRD_PARTY_NOTICES.md.
package cheaders

import (
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/fsutil"
)

// Limits.
const (
	MaxHeaders     = 300
	MaxEntries     = 20000
	MaxCompletions = 400
	maxNesting     = 8 // nested struct bodies
	maxDigits      = 18
)

// MaxHeaderSize is the largest header file that is read.
var MaxHeaderSize = 1 << 20

// C64Headers are read first, in this order (the first definition of a name
// wins): the C64's own header and the register structs it includes, the
// Commodore one, then LibraryHeaders. The other machines' headers (atari.h,
// c128.h) define the same names differently and stay out.
var C64Headers = []string{"c64.h", "_vic2.h", "_sid.h", "_6526.h", "cbm.h", "cbm_filetype.h"}

// LibraryHeaders is the target-independent part of the library.
var LibraryHeaders = []string{
	"conio.h", "stdio.h", "stdlib.h", "string.h", "ctype.h", "peekpoke.h", "6502.h",
	"cc65.h", "joystick.h", "tgi.h", "mouse.h", "em.h", "serial.h", "pen.h", "time.h",
	"errno.h", "assert.h", "setjmp.h", "stdarg.h", "stddef.h", "stdint.h", "stdbool.h",
	"limits.h", "inttypes.h", "iso646.h", "fcntl.h", "unistd.h", "dirent.h", "signal.h",
	"locale.h", "dbg.h", "device.h", "dio.h", "modload.h", "o65.h", "zlib.h", "lz4.h",
	"accelerator.h", "cbm_petscii_charmap.h", "cbm_screen_charmap.h", "_heap.h",
}

// Kinds of Entry.
const (
	KindFunction = "function"
	KindMacro    = "macro"
)

// Entry is a function or a macro of a header.
type Entry struct {
	Name      string
	Kind      string // KindFunction or KindMacro
	Signature string // the prototype, or "#define NAME value"
	Doc       string // the header's comment for it
	Header    string // e.g. "conio.h"
	Value     int64  // a macro's number (COLOR_BLUE: 6, COLOR_RAM: 0xD800)
	HasValue  bool
}

// Field is a member of a register struct.
type Field struct {
	Offset int
	Doc    string
}

// Base is a register block: "VIC" is struct __vic2 at $D000.
type Base struct {
	Struct string
	Addr   int64
}

// Index is what the headers say. It is read-only once built.
type Index struct {
	Entries map[string]Entry
	Structs map[string]map[string]Field // struct name -> member path -> field
	Bases   map[string]Base
	Headers int // how many header files were read
}

// NewIndex returns an empty index.
func NewIndex() *Index {
	return &Index{Entries: map[string]Entry{}, Structs: map[string]map[string]Field{}, Bases: map[string]Base{}}
}

func (x *Index) setdefault(e Entry) {
	if _, ok := x.Entries[e.Name]; !ok {
		x.Entries[e.Name] = e
	}
}

// Lookup returns the entry of a name. A macro that names another one
// (COLOR_PURPLE -> COLOR_VIOLET) gets that one's value.
func (x *Index) Lookup(name string) (Entry, bool) {
	e, ok := x.Entries[name]
	if !ok {
		return Entry{}, false
	}
	target, found := e, true
	for i := 0; i < 4; i++ {
		if !found || target.Kind != KindMacro || target.HasValue {
			break
		}
		words := strings.SplitN(target.Signature, " ", 3)
		if len(words) != 3 {
			found = false
			break
		}
		target, found = x.Entries[strings.TrimSpace(words[2])]
	}
	if !e.HasValue && found && target.HasValue {
		e.Value, e.HasValue = target.Value, true
	}
	return e, true
}

// Complete returns the entries whose name starts with prefix, ignoring case,
// sorted by name and at most MaxCompletions.
func (x *Index) Complete(prefix string) []Entry {
	low := strings.ToLower(prefix)
	var out []Entry
	for n, e := range x.Entries {
		if len(n) >= len(low) && strings.EqualFold(n[:len(low)], low) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > MaxCompletions {
		out = out[:MaxCompletions]
	}
	return out
}

// Members returns the direct members of a register block (VIC) whose name
// starts with prefix, with their addresses, sorted by address then name; nil
// when base is not a register block.
func (x *Index) Members(base, prefix string) []Member {
	b, ok := x.Bases[base]
	if !ok {
		return nil
	}
	var out []Member
	for path, f := range x.Structs[b.Struct] {
		if strings.Contains(path, ".") {
			continue
		}
		if len(path) >= len(prefix) && strings.EqualFold(path[:len(prefix)], prefix) {
			out = append(out, Member{Name: path, Addr: b.Addr + int64(f.Offset), Doc: f.Doc})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Addr != out[j].Addr {
			return out[i].Addr < out[j].Addr
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > MaxCompletions {
		out = out[:MaxCompletions]
	}
	return out
}

// Member is a field of a register block with its address.
type Member struct {
	Name string
	Addr int64
	Doc  string
}

// FieldAt resolves VIC + "bordercolor" to its address, the field's comment
// and the struct's name ("struct __vic2").
func (x *Index) FieldAt(base, path string) (addr int64, doc, strct string, ok bool) {
	b, found := x.Bases[base]
	if !found {
		return 0, "", "", false
	}
	f, found := x.Structs[b.Struct][path]
	if !found {
		return 0, "", "", false
	}
	return b.Addr + int64(f.Offset), f.Doc, "struct " + b.Struct, true
}

// Markdown renders an entry: the signature, its comment and the header.
func Markdown(e Entry) string {
	parts := []string{"```c\n" + e.Signature + "\n```"}
	if e.Doc != "" {
		parts = append(parts, e.Doc)
	}
	parts = append(parts, "*"+e.Header+"* (cc65)")
	return strings.Join(parts, "\n\n")
}

// Text renders an entry as plain text for a hover popup.
func Text(e Entry) string {
	parts := []string{e.Signature}
	if e.Doc != "" {
		parts = append(parts, e.Doc)
	}
	parts = append(parts, e.Header+" (cc65)")
	return strings.Join(parts, "\n\n")
}

// ---- one header ------------------------------------------------------------

type comment struct {
	start, end int
	text       string
}

// source is a header with its comments blanked out (same offsets).
type source struct {
	code       []byte
	comments   []comment // sorted by start
	lineStarts []int
}

func (t *source) line(pos int) int {
	return sort.Search(len(t.lineStarts), func(i int) bool { return t.lineStarts[i] > pos }) - 1
}

// firstCommentFrom returns the index of the first comment that starts at or
// after pos (len(comments) when there is none).
func (t *source) firstCommentFrom(pos int) int {
	return sort.Search(len(t.comments), func(i int) bool { return t.comments[i].start >= pos })
}

func split(text string) *source {
	code := []byte(text)
	t := &source{code: code, lineStarts: []int{0}}
	n := len(text)
	for i := 0; i < n; {
		ch := text[i]
		switch {
		case ch == '"' || ch == '\'':
			j := i + 1
			for j < n && text[j] != ch && text[j] != '\n' {
				if text[j] == '\\' {
					j++
				}
				j++
			}
			i = j + 1
		case ch == '/' && i+1 < n && text[i+1] == '*':
			j := strings.Index(text[i+2:], "*/")
			if j < 0 {
				j = n
			} else {
				j += i + 4
			}
			t.comments = append(t.comments, comment{i, j, text[i:j]})
			blank(code, i, j)
			i = j
		case ch == '/' && i+1 < n && text[i+1] == '/':
			j := strings.IndexByte(text[i:], '\n')
			if j < 0 {
				j = n
			} else {
				j += i
			}
			t.comments = append(t.comments, comment{i, j, text[i:j]})
			blank(code, i, j)
			i = j
		default:
			i++
		}
	}
	for i := 0; i < n; i++ {
		if text[i] == '\n' {
			t.lineStarts = append(t.lineStarts, i+1)
		}
	}
	return t
}

func blank(code []byte, a, b int) {
	for k := a; k < b && k < len(code); k++ {
		if code[k] != '\n' {
			code[k] = ' '
		}
	}
}

// cleanComment turns the text of a comment into one line.
func cleanComment(text string) string {
	if strings.HasPrefix(text, "//") {
		return strings.TrimSpace(text[2:])
	}
	body := text[2:]
	body = strings.TrimSuffix(body, "*/")
	var parts []string
	for _, ln := range strings.Split(body, "\n") {
		ln = strings.TrimLeft(ln, " \t\r\f\v")
		if strings.HasPrefix(ln, "*") {
			ln = strings.TrimLeft(ln, "*")
			if ln != "" && strings.IndexByte(" \t\r\f\v", ln[0]) >= 0 {
				ln = ln[1:]
			}
		}
		if ln = strings.TrimSpace(ln); ln != "" {
			parts = append(parts, ln)
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// docNear is the comment on the declaration's last line or right under it,
// cc65's style (`void cputs (const char* s);` then `/* Output ... */`). A
// comment above is usually a group's heading, so it is not taken.
func (t *source) docNear(end int) string {
	i := t.firstCommentFrom(end)
	if i >= len(t.comments) {
		return ""
	}
	c := t.comments[i]
	last := t.line(end)
	if l := t.line(c.start); l != last && l != last+1 {
		return ""
	}
	between := strings.TrimSpace(string(t.code[min(end, c.start):c.start]))
	if between != "" && between != ";" {
		return ""
	}
	return cleanComment(c.text)
}

func isWord(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

// ---- macros ----------------------------------------------------------------

// number parses a C integer literal with an optional u/l suffix; decimal
// numbers with a leading zero are read as decimal (the headers have none).
func number(s string, suffix bool) (int64, bool) {
	if suffix {
		for len(s) > 0 && strings.IndexByte("uUlL", s[len(s)-1]) >= 0 {
			s = s[:len(s)-1]
		}
	}
	if s == "" || len(s) > maxDigits {
		return 0, false
	}
	base := 10
	digits := s
	if len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		base, digits = 16, s[2:]
	}
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		ok := c >= '0' && c <= '9' || base == 16 && (c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F')
		if !ok {
			return 0, false
		}
	}
	v, err := strconv.ParseInt(digits, base, 64)
	return v, err == nil
}

// tokens splits a macro value into words (identifiers and numbers) and single
// characters.
func tokens(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case isSpace(c):
			i++
		case isWord(c):
			j := i
			for j < len(s) && isWord(s[j]) {
				j++
			}
			out = append(out, s[i:j])
			i = j
		default:
			out = append(out, s[i:i+1])
			i++
		}
		if len(out) > 64 {
			break
		}
	}
	return out
}

func isDigitWord(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }

// baseOf recognises (*(struct name*)0xD000).
func baseOf(tk []string) (Base, bool) {
	// ( * ( [volatile] struct name * ) number )
	i := 0
	next := func(w string) bool {
		if i < len(tk) && tk[i] == w {
			i++
			return true
		}
		return false
	}
	if !next("(") || !next("*") || !next("(") {
		return Base{}, false
	}
	next("volatile")
	if !next("struct") || i >= len(tk) || !isWord(tk[i][0]) {
		return Base{}, false
	}
	name := tk[i]
	i++
	if !next("*") || !next(")") || i >= len(tk) || !isDigitWord(tk[i]) {
		return Base{}, false
	}
	v, ok := number(tk[i], false)
	i++
	if !ok || !next(")") || i != len(tk) {
		return Base{}, false
	}
	return Base{Struct: name, Addr: v}, true
}

// valueOf recognises a number, optionally in parentheses or cast to a pointer:
// 6, 0x0400, ((unsigned char*)0x0400).
func valueOf(value string) (int64, bool) {
	tk := tokens(strings.TrimSpace(value))
	if len(tk) >= 2 && tk[0] == "(" && tk[1] == "(" { // ((type*)number)
		j := 2
		star := false
		for j < len(tk) && tk[j] != ")" {
			if tk[j] == "(" {
				return 0, false
			}
			star = tk[j] == "*"
			j++
		}
		if !star || j+3 != len(tk) || tk[j] != ")" || tk[j+2] != ")" || !isDigitWord(tk[j+1]) {
			return 0, false
		}
		return number(tk[j+1], false)
	}
	if len(tk) > 0 && tk[0] == "(" {
		tk = tk[1:]
	}
	if len(tk) == 0 || !isDigitWord(tk[0]) {
		return 0, false
	}
	v, ok := number(tk[0], true)
	if !ok {
		return 0, false
	}
	if rest := tk[1:]; len(rest) > 1 || len(rest) == 1 && rest[0] != ")" {
		return 0, false
	}
	return v, true
}

func (t *source) macros(header string, x *Index) {
	code := t.code
	for ls, li := 0, 0; ls < len(code); li++ {
		le := ls
		for le < len(code) && code[le] != '\n' {
			le++
		}
		t.macroLine(string(code[ls:le]), ls, le, header, x)
		if len(x.Entries) > MaxEntries {
			return
		}
		ls = le + 1
	}
}

func (t *source) macroLine(line string, ls, le int, header string, x *Index) {
	i := 0
	skip := func() {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
	}
	skip()
	if i >= len(line) || line[i] != '#' {
		return
	}
	i++
	skip()
	if !strings.HasPrefix(line[i:], "define") {
		return
	}
	i += len("define")
	if i >= len(line) || (line[i] != ' ' && line[i] != '\t') {
		return
	}
	skip()
	a := i
	for i < len(line) && isWord(line[i]) {
		i++
	}
	if i == a {
		return
	}
	name := line[a:i]
	args := ""
	if i < len(line) && line[i] == '(' {
		if j := strings.IndexByte(line[i:], ')'); j >= 0 {
			args = line[i : i+j+1]
			i += j + 1
		}
	}
	skip()
	value := strings.TrimSpace(line[i:])
	if strings.HasSuffix(value, "\\") { // continued lines: the first one is enough to show
		value = strings.TrimRight(value[:len(value)-1], " \t\r") + " …"
	}
	if name[0] == '_' || value == "" && args == "" {
		return // include guards, internals
	}
	if b, ok := baseOf(tokens(value)); ok {
		if _, dup := x.Bases[name]; !dup {
			x.Bases[name] = b
		}
	}
	doc := ""
	if ci := t.firstCommentFrom(ls); ci < len(t.comments) && t.comments[ci].start <= le {
		doc = cleanComment(t.comments[ci].text)
	}
	sig := strings.TrimRight("#define "+name+args+" "+value, " ")
	e := Entry{Name: name, Kind: KindMacro, Signature: sig, Doc: doc, Header: header}
	if args == "" {
		e.Value, e.HasValue = valueOf(value)
	}
	x.setdefault(e)
}

// ---- functions -------------------------------------------------------------

// statement is the text of a declaration at brace depth 0, without what is
// inside braces.
type statement struct {
	end  int // offset after its ';' (or '}')
	text string
}

// statements returns the top-level declarations outside preprocessor lines.
func statements(code []byte) []statement {
	var out []statement
	depth := 0
	started := false
	var buf []byte
	atLineStart := true
	flush := func(end int) {
		if started {
			out = append(out, statement{end: end, text: string(buf)})
		}
		started, buf = false, buf[:0]
	}
	n := len(code)
	for i := 0; i < n; {
		if atLineStart {
			j := i
			for j < n && (code[j] == ' ' || code[j] == '\t') {
				j++
			}
			if j < n && code[j] == '#' { // a preprocessor line with its continuations
				for j < n {
					if code[j] == '\n' && (j == 0 || code[j-1] != '\\') {
						break
					}
					j++
				}
				i = j
				atLineStart = false
				continue
			}
			atLineStart = false
		}
		ch := code[i]
		switch {
		case ch == '\n':
			atLineStart = true
			if depth == 0 && started {
				buf = append(buf, ' ')
			}
		case ch == '{':
			depth++
		case ch == '}':
			if depth > 0 {
				depth--
				if depth == 0 && started && closesFunction(buf) {
					flush(i + 1) // an inline function ends without ';'
				}
			}
		case depth == 0:
			if ch == ';' {
				flush(i + 1)
			} else if started || !isSpace(ch) {
				started = true
				buf = append(buf, ch)
			}
		}
		i++
	}
	return out
}

// closesFunction reports whether text ends with ')' (a function head before
// its body).
func closesFunction(buf []byte) bool {
	s := strings.TrimRight(string(buf), " \t\r\n")
	return strings.HasSuffix(s, ")")
}

func (t *source) functions(header string, x *Index) {
	for _, st := range statements(t.code) {
		flat := strings.Join(strings.Fields(st.text), " ")
		if flat == "" || strings.HasPrefix(flat, "typedef") || strings.HasPrefix(flat, "struct ") ||
			strings.HasPrefix(flat, "union ") || strings.HasPrefix(flat, "enum ") {
			continue
		}
		open := strings.IndexByte(flat, '(')
		if open < 0 {
			continue
		}
		prefix := strings.TrimRight(flat[:open], " ")
		k := len(prefix)
		for k > 0 && isWord(prefix[k-1]) {
			k--
		}
		name := prefix[k:]
		if name == "" || strings.TrimSpace(prefix[:k]) == "" || notName(name) {
			continue
		}
		if name[0] == '_' || !(flat[0] >= 'a' && flat[0] <= 'z' || flat[0] >= 'A' && flat[0] <= 'Z') {
			continue
		}
		x.setdefault(Entry{
			Name: name, Kind: KindFunction, Signature: flat + ";",
			Doc: t.docNear(st.end), Header: header,
		})
	}
}

// notName lists the words before "(" that are not a function's name.
func notName(w string) bool {
	switch w {
	case "__fastcall__", "__cdecl__", "__near__", "__far__", "if", "while", "sizeof":
		return true
	}
	return false
}

// ---- structs ---------------------------------------------------------------

type member struct {
	pos  int
	text string
}

func members(body string, offset int) []member {
	var out []member
	depth, start := 0, 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{':
			depth++
		case '}':
			depth--
		case ';':
			if depth == 0 {
				if strings.TrimSpace(body[start:i]) != "" {
					out = append(out, member{offset + start, body[start:i]})
				}
				start = i + 1
			}
		}
	}
	return out
}

// count reads a declarator "name[2][3]" into its name and the number of
// elements; false when a dimension is not a short ASCII number.
func count(declarator string) (string, int, bool) {
	s := strings.TrimSpace(declarator)
	i := 0
	for i < len(s) && isWord(s[i]) {
		i++
	}
	if i == 0 {
		return "", 0, false
	}
	name := s[:i]
	n := 1
	for {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i == len(s) {
			return name, n, true
		}
		if s[i] != '[' {
			return "", 0, false
		}
		i++
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		a := i
		for i < len(s) && isWord(s[i]) {
			i++
		}
		dim := s[a:i]
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) || s[i] != ']' || dim == "" || len(dim) > 6 {
			return "", 0, false
		}
		for k := 0; k < len(dim); k++ {
			if dim[k] < '0' || dim[k] > '9' {
				return "", 0, false
			}
		}
		v, _ := strconv.Atoi(dim)
		n *= v
		i++
	}
}

// lastDeclarator finds the trailing "name[dims]" of a declaration; start is
// where the name begins.
func lastDeclarator(s string) (name, dims string, start int, ok bool) {
	e := len(s)
	for e > 0 && isSpace(s[e-1]) {
		e--
	}
	d := e
	for d > 0 && s[d-1] == ']' {
		o := strings.LastIndexByte(s[:d], '[')
		if o < 0 || strings.IndexByte(s[o+1:d-1], ']') >= 0 {
			return "", "", 0, false
		}
		d = o
		for d > 0 && isSpace(s[d-1]) {
			d--
		}
	}
	w := d
	for w > 0 && isWord(s[w-1]) {
		w--
	}
	if w == d {
		return "", "", 0, false
	}
	dstart := d
	for dstart < e && isSpace(s[dstart]) {
		dstart++
	}
	return s[w:d], s[dstart:e], w, true
}

func words(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		if !isWord(s[i]) {
			i++
			continue
		}
		j := i
		for j < len(s) && isWord(s[j]) {
			j++
		}
		out = append(out, s[i:j])
		i = j
	}
	return out
}

var typeSizes = []struct {
	word string
	size int
}{{"long", 4}, {"char", 1}, {"short", 2}, {"int", 2}, {"unsigned", 2}, {"signed", 2}}

// aggregateHead recognises "struct name {" or "union {" at the start of s and
// returns whether it is a union.
func aggregateHead(s string) (union, ok bool) {
	var rest string
	switch {
	case strings.HasPrefix(s, "struct"):
		rest = s[len("struct"):]
	case strings.HasPrefix(s, "union"):
		union, rest = true, s[len("union"):]
	default:
		return false, false
	}
	rest = strings.TrimLeft(rest, " \t\r\n\f\v")
	i := 0
	for i < len(rest) && isWord(rest[i]) {
		i++
	}
	rest = strings.TrimLeft(rest[i:], " \t\r\n\f\v")
	return union, strings.HasPrefix(rest, "{")
}

// layout gives the size of a struct or union body and its fields' offsets
// (nested anonymous members flattened, named ones as name.field); false when a
// member's size is unknown.
func (t *source) layout(body string, offset int, union bool, sizes map[string]int, depth int) (int, map[string]Field, bool) {
	if depth > maxNesting {
		return 0, nil, false
	}
	fields := map[string]Field{}
	at, size := 0, 0
	for _, m := range members(body, offset) {
		text := m.text
		stripped := strings.TrimSpace(text)
		lead := len(text) - len(strings.TrimLeft(text, " \t\r\n\f\v"))
		var msize int
		if agg, ok := aggregateHead(stripped); ok {
			open := strings.IndexByte(text, '{')
			d, closeAt := 0, -1
			for k := open; k < len(text); k++ {
				if text[k] == '{' {
					d++
				} else if text[k] == '}' {
					d--
				}
				if d == 0 {
					closeAt = k
					break
				}
			}
			if closeAt < 0 {
				return 0, nil, false
			}
			isize, ifields, ok := t.layout(text[open+1:closeAt], m.pos+open+1, agg, sizes, depth+1)
			if !ok {
				return 0, nil, false
			}
			cnt, prefix := 1, ""
			if rest := strings.TrimSpace(text[closeAt+1:]); rest != "" {
				if nm, n, ok := count(rest); ok {
					cnt, prefix = n, nm+"."
					fields[nm] = Field{Offset: at}
				}
			}
			for k, f := range ifields {
				fields[prefix+k] = Field{Offset: at + f.Offset, Doc: f.Doc}
			}
			msize = isize * cnt
		} else {
			decls := strings.Split(stripped, ",")
			name, dims, ws, ok := lastDeclarator(decls[0])
			if !ok {
				return 0, nil, false
			}
			typeText := decls[0][:ws]
			tw := words(typeText)
			var unit int
			switch {
			case strings.Contains(typeText, "*"):
				unit = 2
			case len(tw) > 1 && tw[0] == "struct":
				s, ok := sizes[tw[1]]
				if !ok {
					return 0, nil, false
				}
				unit = s
			default:
				for _, ts := range typeSizes {
					for _, w := range tw {
						if w == ts.word {
							unit = ts.size
							break
						}
					}
					if unit != 0 {
						break
					}
				}
				if unit == 0 {
					return 0, nil, false
				}
			}
			names := []string{name + dims}
			for _, d := range decls[1:] {
				names = append(names, strings.ReplaceAll(d, "*", " "))
			}
			for _, d := range names {
				nm, n, ok := count(d)
				if !ok {
					return 0, nil, false
				}
				namePos := m.pos + lead
				if k := strings.Index(stripped, nm); k > 0 {
					namePos += k
				}
				doc := ""
				ln := t.line(namePos)
				if ci := sort.Search(len(t.comments), func(i int) bool { return t.comments[i].start > namePos }); ci < len(t.comments) && t.line(t.comments[ci].start) == ln {
					doc = cleanComment(t.comments[ci].text)
				}
				off := msize
				if union {
					off = 0
				}
				fields[nm] = Field{Offset: at + off, Doc: doc}
				if union {
					msize = max(msize, unit*n)
				} else {
					msize += unit * n
				}
			}
		}
		if union {
			size = max(size, msize)
		} else {
			at += msize
		}
	}
	if union {
		return size, fields, true
	}
	return at, fields, true
}

// structs lays out every `struct name { ... }` of the header.
func (t *source) structs(x *Index, sizes map[string]int) {
	code := t.code
	// Matching braces in one pass, so nested structs cost nothing extra.
	match := map[int]int{}
	var stack []int
	for i, c := range code {
		switch c {
		case '{':
			stack = append(stack, i)
		case '}':
			if n := len(stack); n > 0 {
				match[stack[n-1]] = i
				stack = stack[:n-1]
			}
		}
	}
	text := string(code)
	for i := 0; i+6 < len(code); i++ {
		if code[i] != 's' || !strings.HasPrefix(text[i:], "struct") || i > 0 && isWord(code[i-1]) {
			continue
		}
		j := i + len("struct")
		k := j
		for k < len(code) && isSpace(code[k]) {
			k++
		}
		if k == j {
			continue
		}
		a := k
		for k < len(code) && isWord(code[k]) {
			k++
		}
		if k == a {
			continue
		}
		name := text[a:k]
		for k < len(code) && isSpace(code[k]) {
			k++
		}
		if k >= len(code) || code[k] != '{' {
			continue
		}
		if _, dup := x.Structs[name]; dup {
			continue // the first definition (cc65's own mode comes first in its headers)
		}
		closeAt, ok := match[k]
		if !ok {
			continue
		}
		if size, fields, ok := t.layout(text[k+1:closeAt], k+1, false, sizes, 0); ok {
			sizes[name] = size
			x.Structs[name] = fields
		}
	}
}

// ParseHeader adds one header's text to the index. sizes carries the sizes of
// the structs seen so far between headers.
func ParseHeader(text, header string, x *Index, sizes map[string]int) {
	t := split(text)
	t.functions(header, x) // a prototype wins over a macro of that name
	t.macros(header, x)
	t.structs(x, sizes)
}

// Build indexes the C64's headers in an include folder: C64Headers, then
// LibraryHeaders. Missing headers are skipped, as are files over MaxHeaderSize
// and anything that does not read. It does nothing but read files, so it may
// run in the background.
func Build(include string) *Index {
	x := NewIndex()
	sizes := map[string]int{}
	names := append(append([]string(nil), C64Headers...), LibraryHeaders...)
	if len(names) > MaxHeaders {
		names = names[:MaxHeaders]
	}
	for _, name := range names {
		text, ok := readHeader(filepath.Join(include, name))
		if !ok {
			continue
		}
		ParseHeader(text, name, x, sizes)
		x.Headers++
		if len(x.Entries) > MaxEntries {
			break
		}
	}
	return x
}

func readHeader(path string) (string, bool) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > int64(MaxHeaderSize) {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(MaxHeaderSize)+1))
	if err != nil || len(b) > MaxHeaderSize {
		return "", false
	}
	return string(b), true
}
