package scripts

import (
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// The string functions that take patterns, and the ones that can make a
// large string in one call, are replaced. gopher-lua's pattern matcher
// recurses once per character a repetition matches, so ".*" on a long string
// can grow the Go stack past its limit (a fatal error no recover catches),
// and it cannot be interrupted. This is a port of the matcher of Lua 5.1's
// lstrlib.c: it recurses once per pattern item, not per character, has a
// depth limit, and looks at the run's deadline every few thousand steps.
// string.rep, string.format, string.gsub and table.concat refuse results
// over MaxString.

const (
	maxCaptures   = 32
	maxMatchDepth = 200
	capUnfinished = -1
	capPosition   = -2
	// checkEvery is how many matcher steps pass between two looks at the
	// deadline.
	checkEvery = 4096
)

type capture struct{ init, len int }

type matchState struct {
	L       *lua.LState
	src     string
	pat     string
	level   int
	depth   int
	steps   int
	capture [maxCaptures]capture
}

func (ms *matchState) step() {
	ms.steps++
	if ms.steps%checkEvery == 0 {
		if ctx := ms.L.Context(); ctx != nil && ctx.Err() != nil {
			ms.L.RaiseError("%s", ctx.Err().Error())
		}
	}
}

func classEnd(ms *matchState, p int) int {
	pat := ms.pat
	c := pat[p]
	p++
	switch c {
	case '%':
		if p >= len(pat) {
			ms.L.RaiseError("malformed pattern (ends with '%%')")
		}
		return p + 1
	case '[':
		if p < len(pat) && pat[p] == '^' {
			p++
		}
		for { // look for a ']'
			if p >= len(pat) {
				ms.L.RaiseError("malformed pattern (missing ']')")
			}
			c := pat[p]
			p++
			if c == '%' && p < len(pat) {
				p++ // skip escapes (e.g. '%]')
			}
			if p < len(pat) && pat[p] == ']' {
				return p + 1
			}
		}
	}
	return p
}

func isalpha(c byte) bool  { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func isdigit(c byte) bool  { return c >= '0' && c <= '9' }
func islower(c byte) bool  { return c >= 'a' && c <= 'z' }
func isupper(c byte) bool  { return c >= 'A' && c <= 'Z' }
func isspace(c byte) bool  { return c == ' ' || c >= '\t' && c <= '\r' }
func iscntrl(c byte) bool  { return c < 0x20 || c == 0x7f }
func isalnum(c byte) bool  { return isalpha(c) || isdigit(c) }
func isxdigit(c byte) bool { return isdigit(c) || c|0x20 >= 'a' && c|0x20 <= 'f' }
func ispunct(c byte) bool  { return c > 0x20 && c < 0x7f && !isalnum(c) }

func matchClass(c, cl byte) bool {
	var res bool
	switch cl | 0x20 {
	case 'a':
		res = isalpha(c)
	case 'c':
		res = iscntrl(c)
	case 'd':
		res = isdigit(c)
	case 'l':
		res = islower(c)
	case 'p':
		res = ispunct(c)
	case 's':
		res = isspace(c)
	case 'u':
		res = isupper(c)
	case 'w':
		res = isalnum(c)
	case 'x':
		res = isxdigit(c)
	case 'z':
		res = c == 0
	default:
		return cl == c
	}
	if isalpha(cl) && isupper(cl) {
		return !res
	}
	return res
}

// matchBracketClass matches c against the set from pat[p] ('[') to pat[ec]
// (']').
func matchBracketClass(c byte, pat string, p, ec int) bool {
	sig := true
	if pat[p+1] == '^' {
		sig = false
		p++
	}
	for p++; p < ec; p++ {
		switch {
		case pat[p] == '%':
			p++
			if matchClass(c, pat[p]) {
				return sig
			}
		case pat[p+1] == '-' && p+2 < ec:
			p += 2
			if pat[p-2] <= c && c <= pat[p] {
				return sig
			}
		case pat[p] == c:
			return sig
		}
	}
	return !sig
}

func singleMatch(ms *matchState, s, p, ep int) bool {
	if s >= len(ms.src) {
		return false
	}
	c := ms.src[s]
	switch ms.pat[p] {
	case '.':
		return true
	case '%':
		return matchClass(c, ms.pat[p+1])
	case '[':
		return matchBracketClass(c, ms.pat, p, ep-1)
	}
	return ms.pat[p] == c
}

// doMatch returns the end of the match of pat[p:] at src[s:], or -1.
func doMatch(ms *matchState, s, p int) int {
	ms.depth++
	if ms.depth > maxMatchDepth {
		ms.L.RaiseError("pattern too complex")
	}
	defer func() { ms.depth-- }()
	pat, src := ms.pat, ms.src
	for {
		ms.step()
		if p >= len(pat) {
			return s // end of pattern
		}
		switch pat[p] {
		case '(':
			if p+1 < len(pat) && pat[p+1] == ')' {
				return startCapture(ms, s, p+2, capPosition)
			}
			return startCapture(ms, s, p+1, capUnfinished)
		case ')':
			return endCapture(ms, s, p+1)
		case '%':
			if p+1 < len(pat) {
				switch pat[p+1] {
				case 'b':
					s = matchBalance(ms, s, p+2)
					if s < 0 {
						return -1
					}
					p += 4
					continue
				case 'f':
					p += 2
					if p >= len(pat) || pat[p] != '[' {
						ms.L.RaiseError("missing '[' after '%%f' in pattern")
					}
					ep := classEnd(ms, p)
					var prev, cur byte
					if s > 0 {
						prev = src[s-1]
					}
					if s < len(src) {
						cur = src[s]
					}
					if matchBracketClass(prev, pat, p, ep-1) || !matchBracketClass(cur, pat, p, ep-1) {
						return -1
					}
					p = ep
					continue
				}
				if isdigit(pat[p+1]) {
					s = matchCapture(ms, s, pat[p+1])
					if s < 0 {
						return -1
					}
					p += 2
					continue
				}
			}
		case '$':
			if p+1 == len(pat) {
				if s == len(src) {
					return s
				}
				return -1
			}
		}
		// A single character class, maybe repeated.
		ep := classEnd(ms, p)
		m := singleMatch(ms, s, p, ep)
		if ep < len(pat) {
			switch pat[ep] {
			case '?':
				if m {
					if res := doMatch(ms, s+1, ep+1); res >= 0 {
						return res
					}
				}
				p = ep + 1
				continue
			case '*':
				return maxExpand(ms, s, p, ep)
			case '+':
				if !m {
					return -1
				}
				return maxExpand(ms, s+1, p, ep)
			case '-':
				return minExpand(ms, s, p, ep)
			}
		}
		if !m {
			return -1
		}
		s++
		p = ep
	}
}

func maxExpand(ms *matchState, s, p, ep int) int {
	i := 0
	for singleMatch(ms, s+i, p, ep) {
		i++
		ms.step()
	}
	for ; i >= 0; i-- {
		if res := doMatch(ms, s+i, ep+1); res >= 0 {
			return res
		}
	}
	return -1
}

func minExpand(ms *matchState, s, p, ep int) int {
	for {
		if res := doMatch(ms, s, ep+1); res >= 0 {
			return res
		}
		if !singleMatch(ms, s, p, ep) {
			return -1
		}
		s++
	}
}

func startCapture(ms *matchState, s, p, what int) int {
	if ms.level >= maxCaptures {
		ms.L.RaiseError("too many captures")
	}
	ms.capture[ms.level] = capture{s, what}
	ms.level++
	res := doMatch(ms, s, p)
	if res < 0 {
		ms.level--
	}
	return res
}

func endCapture(ms *matchState, s, p int) int {
	l := -1
	for i := ms.level - 1; i >= 0; i-- {
		if ms.capture[i].len == capUnfinished {
			l = i
			break
		}
	}
	if l < 0 {
		ms.L.RaiseError("invalid pattern capture")
	}
	ms.capture[l].len = s - ms.capture[l].init
	res := doMatch(ms, s, p)
	if res < 0 {
		ms.capture[l].len = capUnfinished
	}
	return res
}

func matchBalance(ms *matchState, s, p int) int {
	if p+1 >= len(ms.pat) {
		ms.L.RaiseError("unbalanced pattern")
	}
	if s >= len(ms.src) || ms.src[s] != ms.pat[p] {
		return -1
	}
	b, e, cont := ms.pat[p], ms.pat[p+1], 1
	for s++; s < len(ms.src); s++ {
		ms.step()
		switch ms.src[s] {
		case e:
			cont--
			if cont == 0 {
				return s + 1
			}
		case b:
			cont++
		}
	}
	return -1
}

func matchCapture(ms *matchState, s int, l byte) int {
	i := int(l) - '1'
	if i < 0 || i >= ms.level || ms.capture[i].len == capUnfinished {
		ms.L.RaiseError("invalid capture index")
	}
	c := ms.capture[i]
	if len(ms.src)-s >= c.len && ms.src[c.init:c.init+c.len] == ms.src[s:s+c.len] {
		return s + c.len
	}
	return -1
}

// captureValue is capture i of a match from s to e.
func (ms *matchState) captureValue(i, s, e int) lua.LValue {
	if i >= ms.level {
		if i != 0 {
			ms.L.RaiseError("invalid capture index")
		}
		return lua.LString(ms.src[s:e])
	}
	c := ms.capture[i]
	switch c.len {
	case capUnfinished:
		ms.L.RaiseError("unfinished capture")
	case capPosition:
		return lua.LNumber(c.init + 1)
	}
	return lua.LString(ms.src[c.init : c.init+c.len])
}

// pushCaptures pushes the captures of a match (the whole match when the
// pattern has none and wholeIfNone is set) and returns how many.
func (ms *matchState) pushCaptures(s, e int, wholeIfNone bool) int {
	n := ms.level
	if n == 0 && wholeIfNone {
		n = 1
	}
	for i := 0; i < n; i++ {
		ms.L.Push(ms.captureValue(i, s, e))
	}
	return n
}

// posRelat turns a Lua string position (negative counts from the end) into a
// 0-based offset, clamped to [0, len].
func posRelat(pos, n int) int {
	if pos < 0 {
		pos += n + 1
	}
	pos--
	return max(0, min(pos, n))
}

const specials = "^$*+?.([%-"

func strFindAux(L *lua.LState, find bool) int {
	s := L.CheckString(1)
	p := L.CheckString(2)
	init := posRelat(L.OptInt(3, 1), len(s))
	if find && (L.ToBool(4) || !strings.ContainsAny(p, specials)) {
		if i := strings.Index(s[init:], p); i >= 0 {
			L.Push(lua.LNumber(init + i + 1))
			L.Push(lua.LNumber(init + i + len(p)))
			return 2
		}
		L.Push(lua.LNil)
		return 1
	}
	anchor := strings.HasPrefix(p, "^")
	if anchor {
		p = p[1:]
	}
	ms := &matchState{L: L, src: s, pat: p}
	for s1 := init; ; s1++ {
		ms.level, ms.depth = 0, 0
		if e := doMatch(ms, s1, 0); e >= 0 {
			if find {
				L.Push(lua.LNumber(s1 + 1))
				L.Push(lua.LNumber(e))
				return ms.pushCaptures(-1, -1, false) + 2
			}
			return ms.pushCaptures(s1, e, true)
		}
		if s1 >= len(s) || anchor {
			break
		}
	}
	L.Push(lua.LNil)
	return 1
}

func strFind(L *lua.LState) int  { return strFindAux(L, true) }
func strMatch(L *lua.LState) int { return strFindAux(L, false) }

func strGmatch(L *lua.LState) int {
	s := L.CheckString(1)
	p := L.CheckString(2)
	pos := 0
	L.Push(L.NewFunction(func(L *lua.LState) int {
		ms := &matchState{L: L, src: s, pat: p}
		for src := pos; src <= len(s); src++ {
			ms.level, ms.depth = 0, 0
			if e := doMatch(ms, src, 0); e >= 0 {
				pos = e
				if e == src {
					pos++ // an empty match: go on at least one character
				}
				return ms.pushCaptures(src, e, true)
			}
		}
		pos = len(s) + 1
		return 0
	}))
	return 1
}

func strGsub(L *lua.LState) int {
	src := L.CheckString(1)
	p := L.CheckString(2)
	L.CheckTypes(3, lua.LTNumber, lua.LTString, lua.LTTable, lua.LTFunction)
	repl := L.Get(3)
	maxN := L.OptInt(4, len(src)+1)
	anchor := strings.HasPrefix(p, "^")
	if anchor {
		p = p[1:]
	}
	ms := &matchState{L: L, src: src, pat: p}
	var b strings.Builder
	grow := func(n int) {
		if b.Len()+n > MaxString {
			L.RaiseError("string too large")
		}
	}
	s, n := 0, 0
loop:
	for n < maxN {
		ms.level, ms.depth = 0, 0
		e := doMatch(ms, s, 0)
		if e >= 0 {
			n++
			addValue(ms, &b, repl, s, e, grow)
		}
		switch {
		case e > s:
			s = e
		case s < len(src):
			grow(1)
			b.WriteByte(src[s])
			s++
		default:
			break loop
		}
		if anchor {
			break
		}
	}
	grow(len(src) - s)
	b.WriteString(src[s:])
	L.Push(lua.LString(b.String()))
	L.Push(lua.LNumber(n))
	return 2
}

func addValue(ms *matchState, b *strings.Builder, repl lua.LValue, s, e int, grow func(int)) {
	L := ms.L
	var v lua.LValue
	switch r := repl.(type) {
	case lua.LString, lua.LNumber:
		news := lua.LVAsString(r)
		for i := 0; i < len(news); i++ {
			c := news[i]
			if c != '%' || i+1 >= len(news) {
				grow(1)
				b.WriteByte(c)
				continue
			}
			i++
			c = news[i]
			switch {
			case !isdigit(c):
				grow(1)
				b.WriteByte(c)
			case c == '0':
				grow(e - s)
				b.WriteString(ms.src[s:e])
			default:
				cv := lua.LVAsString(ms.captureValue(int(c-'1'), s, e))
				grow(len(cv))
				b.WriteString(cv)
			}
		}
		return
	case *lua.LTable:
		v = L.GetTable(r, ms.captureValue(0, s, e))
	case *lua.LFunction:
		top := L.GetTop()
		L.Push(r)
		n := ms.pushCaptures(s, e, true)
		L.Call(n, 1)
		v = L.Get(-1)
		L.SetTop(top)
	}
	switch x := v.(type) {
	case *lua.LNilType:
		grow(e - s)
		b.WriteString(ms.src[s:e]) // keep the original text
	case lua.LBool:
		if x {
			L.RaiseError("invalid replacement value (a boolean)")
		}
		grow(e - s)
		b.WriteString(ms.src[s:e])
	case lua.LString, lua.LNumber:
		t := lua.LVAsString(x)
		grow(len(t))
		b.WriteString(t)
	default:
		L.RaiseError("invalid replacement value (a %s)", v.Type().String())
	}
}

func strRep(L *lua.LState) int {
	s := L.CheckString(1)
	n := L.CheckInt(2)
	if n <= 0 || s == "" {
		L.Push(lua.LString(""))
		return 1
	}
	if n > MaxString/len(s) {
		L.RaiseError("string too large")
	}
	L.Push(lua.LString(strings.Repeat(s, n)))
	return 1
}

// strFormat is Lua 5.1's string.format: flags "-+ #0", a width and a
// precision of at most two digits each, and the conversions c d i o u x X e
// E f g G q s.
func strFormat(L *lua.LState) int {
	f := L.CheckString(1)
	arg := 1
	var b strings.Builder
	for i := 0; i < len(f); i++ {
		if b.Len() > MaxString {
			L.RaiseError("string too large")
		}
		c := f[i]
		if c != '%' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(f) {
			L.RaiseError("invalid option '%%' to 'format'")
		}
		if f[i] == '%' {
			b.WriteByte('%')
			continue
		}
		start := i
		for i < len(f) && strings.IndexByte("-+ #0", f[i]) >= 0 {
			i++
		}
		if i-start > 5 {
			L.RaiseError("invalid format (repeated flags)")
		}
		digits := func() {
			for n := 0; n < 2 && i < len(f) && isdigit(f[i]); n++ {
				i++
			}
		}
		digits()
		prec := false
		if i < len(f) && f[i] == '.' {
			prec = true
			i++
			digits()
		}
		if i < len(f) && isdigit(f[i]) {
			L.RaiseError("invalid format (width or precision too long)")
		}
		if i >= len(f) {
			L.RaiseError("invalid option '%%' to 'format'")
		}
		spec := "%" + f[start:i]
		arg++
		switch conv := f[i]; conv {
		case 'c':
			b.WriteByte(byte(L.CheckInt(arg)))
		case 'd', 'i':
			b.WriteString(sprintf(spec+"d", int64(float64(L.CheckNumber(arg)))))
		case 'o', 'u', 'x', 'X':
			v := uint64(int64(float64(L.CheckNumber(arg))))
			if conv == 'u' {
				conv = 'd'
			}
			b.WriteString(sprintf(spec+string(conv), v))
		case 'e', 'E', 'f', 'g', 'G':
			if !prec && (conv == 'g' || conv == 'G') {
				spec += ".6" // C's default; Go's %g is the shortest form
			}
			b.WriteString(sprintf(spec+string(conv), float64(L.CheckNumber(arg))))
		case 'q':
			addQuoted(&b, L.CheckString(arg))
		case 's':
			s := L.CheckString(arg)
			if !prec && len(s) >= 100 {
				b.WriteString(s) // no precision and a long string: as it is
			} else {
				b.WriteString(sprintf(spec+"s", s))
			}
		default:
			L.RaiseError("invalid option '%%%c' to 'format'", conv)
		}
	}
	if b.Len() > MaxString {
		L.RaiseError("string too large")
	}
	L.Push(lua.LString(b.String()))
	return 1
}

func addQuoted(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\n':
			b.WriteString("\\\n")
		case '\r':
			b.WriteString(`\r`)
		case 0:
			b.WriteString(`\000`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
}

// tableConcat is table.concat without the value stack: the parts are
// counted as they are added, and a result over MaxString is an error.
func tableConcat(L *lua.LState) int {
	t := L.CheckTable(1)
	sep := L.OptString(2, "")
	i := L.OptInt(3, 1)
	j := L.OptInt(4, t.Len())
	var b strings.Builder
	for k := i; k <= j; k++ {
		v := t.RawGetInt(k)
		if !lua.LVCanConvToString(v) {
			L.RaiseError("invalid value (at index %d) in table for 'concat'", k)
		}
		s := lua.LVAsString(v)
		n := len(s)
		if k < j {
			n += len(sep)
		}
		if b.Len()+n > MaxString {
			L.RaiseError("string too large")
		}
		b.WriteString(s)
		if k < j {
			b.WriteString(sep)
		}
		if k == j {
			break // j may be the largest int
		}
	}
	L.Push(lua.LString(b.String()))
	return 1
}

func sprintf(format string, a any) string { return fmt.Sprintf(format, a) }
