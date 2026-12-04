package zpasm

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

type dctx struct {
	stmts []Stmt
	i     int32
	st    *Stmt
}

type dirDef struct {
	fn          func(a *asm, c *dctx) int32
	ownsLabel   bool   // the handler defines the statement's label itself
	unsupported string // when set, the directive is known but not supported
}

// text encodings
const (
	encRaw = iota
	encPet
	encScr
	encTassScreen
)

func (a *asm) directive(stmts []Stmt, i int32, st *Stmt) int32 {
	tab := acmeDirs
	if a.dialect == Tass64 {
		tab = tassDirs
	}
	d := tab[st.Op]
	if d == nil {
		a.errTok(st.OpTok, "unknown directive "+st.Op)
		return skipBlock(stmts, i)
	}
	if d.unsupported != "" {
		a.errTok(st.OpTok, "zpasm does not support "+st.Op+": "+d.unsupported)
		return skipBlock(stmts, i)
	}
	if !d.ownsLabel {
		a.defineHere(st)
	}
	return d.fn(a, &dctx{stmts, i, st})
}

// skipBlock returns the index after the block a statement opens, or i+1.
func skipBlock(stmts []Stmt, i int32) int32 {
	st := &stmts[i]
	if st.End >= 0 && st.Head == i {
		return st.End + 1
	}
	return i + 1
}

// ---- argument helpers ----

func (a *asm) argStr(t *Token) (string, bool) {
	if t.Kind != tStr {
		a.errTok(t, "a quoted string is expected")
		return "", false
	}
	if strings.IndexByte(t.Raw, '\\') >= 0 {
		// a Windows path such as "sub\file.asm" (and not a tab in a name)
		return t.Raw, true
	}
	return t.Text, true
}

// evalInt evaluates tokens to an integer. ok is false after an error.
func (a *asm) evalInt(toks []Token, at *Token) (Value, bool) {
	v, ok := a.evalSlice(toks, at)
	if !ok {
		return v, false
	}
	n, isInt := v.toInt()
	if !isInt {
		a.errTok(at, "a number is expected")
		return v, false
	}
	f := v
	v = intVal(n)
	v.fwd, v.unk, v.wide = f.fwd, f.unk, f.wide
	return v, true
}

func (a *asm) evalList(st *Stmt) ([]Value, [][]Token, bool) {
	if len(st.Args) == 0 {
		a.errTok(st.OpTok, "missing value")
		return nil, nil, false
	}
	parts := splitArgs(st.Args)
	vals := make([]Value, 0, len(parts))
	ok := true
	for _, p := range parts {
		if len(p) == 0 {
			a.errTok(st.OpTok, "empty value in the list")
			ok = false
			continue
		}
		v, good := a.evalSlice(p, &p[0])
		if !good {
			ok = false
			v = intVal(0)
		}
		vals = append(vals, v)
	}
	return vals, parts, ok
}

// strToken converts a string literal in an expression: one character is a
// number, anything longer stays a string.
func (a *asm) strToken(e *ev, t *Token) Value {
	if t.Flags&fBadEsc != 0 {
		return e.fail(t, "unknown backslash sequence in the string")
	}
	s := t.Text
	if len(s) == 1 || t.Flags&fSingle != 0 && len(s) == 1 {
		return intVal(int64(a.encodeChar(s[0])))
	}
	if t.Flags&fSingle != 0 && a.dialect == ACME {
		return e.fail(t, "a character constant must have exactly one character")
	}
	return strVal(s)
}

func (a *asm) encodeChar(c byte) byte {
	switch a.enc {
	case encTassScreen:
		return screenCodeTass(c)
	}
	return c
}

func screenCodeTass(c byte) byte {
	switch {
	case c == '@':
		return 0
	case c >= 'A' && c <= 'Z':
		return c - 'A' + 1
	case c >= 'a' && c <= 'z':
		return c - 'a' + 0x41
	case c == '[':
		return 0x1b
	case c == '\\':
		return 0x1c
	case c == ']':
		return 0x1d
	case c == '^':
		return 0x1e
	case c == '_':
		return 0x1f
	case c == '`':
		return 0x40
	case c >= '{' && c <= '~':
		return c - '{' + 0x5b
	}
	return c
}

func screenCodeAcme(c byte) byte {
	switch {
	case c == '@':
		return 0
	case c >= 'a' && c <= 'z':
		return c - 'a' + 1
	case c == '[':
		return 0x1b
	case c == '\\':
		return 0x1c
	case c == ']':
		return 0x1d
	case c == '^':
		return 0x1e
	case c == '_':
		return 0x1f
	case c == '`':
		return 0x40
	}
	return c
}

func petscii(c byte) byte {
	switch {
	case c >= 'a' && c <= 'z':
		return c - 'a' + 'A'
	case c >= 'A' && c <= 'Z':
		return c + 0x80
	}
	return c
}

func (a *asm) encodeString(s string, mode int) []byte {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch mode {
		case encPet:
			c = petscii(c)
		case encScr:
			c = screenCodeAcme(c)
		case encTassScreen:
			c = screenCodeTass(c)
		}
		b[i] = c
	}
	return b
}

// ---- data ----

// emitValues emits integer values of a given byte width, little endian.
func (a *asm) emitValues(st *Stmt, vals []Value, parts [][]Token, width int, lo, hi int64, what string) {
	buf := make([]byte, 0, len(vals)*width)
	for i, v := range vals {
		if v.k == vStr {
			if len(v.s) == 1 {
				v = intVal(int64(v.s[0]))
			} else {
				a.errTok(&parts[i][0], "a string cannot be used as a "+what+" value")
				v = intVal(0)
			}
		}
		n, ok := v.toInt()
		if !ok {
			a.errTok(&parts[i][0], "value out of range")
		}
		if !v.unk && (n < lo || n > hi) {
			a.errTok(&parts[i][0], fmt.Sprintf("value %d does not fit in %s (%d to %d)", n, what, lo, hi))
		}
		for k := 0; k < width; k++ {
			buf = append(buf, byte(n>>(8*uint(k))))
		}
	}
	a.emit(st, ItemData, buf, nil)
}

func (a *asm) emitBE(st *Stmt, vals []Value, parts [][]Token, width int) {
	buf := make([]byte, 0, len(vals)*width)
	max := int64(1)<<(8*uint(width)) - 1
	for i, v := range vals {
		n, ok := v.toInt()
		if !ok || !v.unk && (n < -(max>>1)-1 || n > max) {
			a.errTok(&parts[i][0], "value out of range")
		}
		for k := width - 1; k >= 0; k-- {
			buf = append(buf, byte(n>>(8*uint(k))))
		}
	}
	a.emit(st, ItemData, buf, nil)
}

// textItems emits strings (encoded) and numbers (bytes).
func (a *asm) textItems(st *Stmt, vals []Value, parts [][]Token, mode int, nul, ptext, shift bool) {
	var buf []byte
	var strLens []int
	for i, v := range vals {
		switch v.k {
		case vStr:
			// the token was a multi character string
			buf = append(buf, a.encodeString(v.s, mode)...)
			strLens = append(strLens, len(v.s))
		default:
			n, ok := v.toInt()
			if !ok || !v.unk && (n < -128 || n > 255) {
				a.errTok(&parts[i][0], "value does not fit in a byte")
			}
			// a one character string was turned into a number; keep its
			// encoding
			if len(parts[i]) == 1 && parts[i][0].Kind == tStr && len(parts[i][0].Text) == 1 {
				buf = append(buf, a.encodeString(parts[i][0].Text, mode)...)
			} else {
				buf = append(buf, byte(n))
			}
		}
	}
	if shift && len(buf) > 0 {
		buf[len(buf)-1] |= 0x80
	}
	if nul {
		buf = append(buf, 0)
	}
	if ptext {
		if len(buf) > 255 {
			a.errStmt(st, "the string is longer than 255 bytes")
			return
		}
		buf = append([]byte{byte(len(buf))}, buf...)
	}
	a.emit(st, ItemData, buf, nil)
}

// ---- include / binary ----

func (a *asm) openFile(st *Stmt, t *Token, name string) (string, bool) {
	dir := st.File.dir
	p, err := resolveInclude(dir, name)
	if err != nil {
		a.errTok(t, fmt.Sprintf("cannot use %q: %v", name, err))
		return "", false
	}
	return p, true
}

func (a *asm) includeFile(st *Stmt, t *Token) {
	name, ok := a.argStr(t)
	if !ok {
		return
	}
	p, ok := a.openFile(st, t, name)
	if !ok {
		return
	}
	read := func(p string) (*srcFile, error) { return a.load(p) }
	f, err := read(p)
	if err != nil && errors.Is(err, fs.ErrNotExist) {
		// ACME resolves names from the folder it runs in: try the entry's
		// folder too
		if alt, e2 := resolveInclude(dirOf(a.opt.Entry), name); e2 == nil && alt != p {
			if f2, e3 := read(alt); e3 == nil {
				f, err, p = f2, nil, alt
			}
		}
	}
	if err != nil {
		a.errTok(t, fmt.Sprintf("cannot read %q: %v", name, err))
		return
	}
	for _, in := range a.incl {
		if in == p {
			a.errTok(t, "the file "+name+" includes itself")
			return
		}
	}
	if len(a.incl) >= maxIncludeDepth {
		a.errTok(t, "includes are nested too deep")
		return
	}
	a.incl = append(a.incl, p)
	saved := a.cur
	a.execStmts(f.stmts, 0, int32(len(f.stmts)))
	a.cur = saved
	a.incl = a.incl[:len(a.incl)-1]
}

func dirOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func (a *asm) binaryFile(st *Stmt, nameTok *Token, sizeToks, skipToks []Token) {
	name, ok := a.argStr(nameTok)
	if !ok {
		return
	}
	p, ok := a.openFile(st, nameTok, name)
	if !ok {
		return
	}
	data, err := a.src.ReadFile(p)
	if err != nil && errors.Is(err, fs.ErrNotExist) {
		if alt, e2 := resolveInclude(dirOf(a.opt.Entry), name); e2 == nil && alt != p {
			if d2, e3 := a.src.ReadFile(alt); e3 == nil {
				data, err = d2, nil
			}
		}
	}
	if err != nil {
		a.errTok(nameTok, fmt.Sprintf("cannot read %q: %v", name, err))
		return
	}
	skip, size := 0, -1
	if len(skipToks) > 0 {
		v, ok := a.evalInt(skipToks, nameTok)
		if !ok {
			return
		}
		skip = int(v.i)
	}
	if len(sizeToks) > 0 {
		v, ok := a.evalInt(sizeToks, nameTok)
		if !ok {
			return
		}
		size = int(v.i)
	}
	if skip < 0 || skip > len(data) {
		a.errTok(nameTok, "the skip count is outside the file")
		return
	}
	data = data[skip:]
	if size >= 0 {
		if size > len(data) {
			a.errTok(nameTok, "the file is shorter than the requested size")
			return
		}
		data = data[:size]
	}
	a.emit(st, ItemData, data, nil)
}

// ---- control flow helpers ----

// runBranch executes the body of an if/else chain.
func (a *asm) runChain(c *dctx, cond bool) int32 {
	st := c.st
	end := st.End
	if end < 0 {
		return c.i + 1
	}
	if cond {
		a.execStmts(c.stmts, c.i+1, st.Next)
		return end + 1
	}
	return -1 // the caller looks at the next link
}

func (a *asm) needBlock(c *dctx) bool {
	if c.st.End < 0 || c.st.Next < 0 {
		a.errTok(c.st.OpTok, c.st.Op+" needs a block")
		return false
	}
	return true
}

func (a *asm) unique() int {
	a.uniq++
	return a.uniq
}

func itoa(n int) string { return strconv.Itoa(n) }

// newZone opens a new anonymous zone scope below the root.
func (a *asm) newZone() *scope {
	a.zoneN++
	return a.root.kid("#"+itoa(int(a.zoneN)), "")
}

// anonChild returns an anonymous child scope of the current scope, the same
// one in every pass.
func (a *asm) anonChild() *scope {
	s := a.scope
	if s.anonP != a.pass {
		s.anonP, s.anonN = a.pass, 0
	}
	s.anonN++
	return s.kid("#"+itoa(int(s.anonN)), "")
}

func (a *asm) warn(st *Stmt, msg string) {
	a.diag(SevWarning, st.File.path, int(st.Line), int(st.Col), msg)
}
