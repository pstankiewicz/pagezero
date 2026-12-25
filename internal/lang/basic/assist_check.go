package basic

import (
	"math"
	"strconv"
	"strings"
)

// BASIC V2 tokens the checks look at.
const (
	tokenEnd     = 0x80
	tokenNext    = 0x82
	tokenDim     = 0x86
	tokenRead    = 0x87
	tokenLet     = 0x88
	tokenRestore = 0x8c
	tokenReturn  = 0x8e
	tokenStop    = 0x90
	tokenOn      = 0x91
	tokenWait    = 0x92
	tokenDef     = 0x96
	tokenPoke    = 0x97
	tokenSys     = 0x9e
	tokenNew     = 0xa2
	tokenStep    = 0xa9
	tokenNot     = 0xa8
	tokenSgn     = 0xb4
	tokenPeek    = 0xc2
	tokenStrS    = 0xc4
	tokenChrS    = 0xc7
	tokenMidS    = 0xca
	maxBasicNum  = 1.70141183e38
)

// check runs the assistant's own checks.
func (p *program) check(which Checks) []Finding {
	var out []Finding
	if which&CheckValues != 0 {
		out = append(out, p.checkValues()...)
	}
	if which&CheckArrays != 0 {
		out = append(out, p.checkArrays()...)
	}
	if which&CheckFn != 0 {
		out = append(out, p.checkFn()...)
	}
	if which&CheckLoops != 0 {
		out = append(out, p.checkLoops()...)
	}
	if which&CheckData != 0 {
		out = append(out, p.checkData()...)
	}
	if which&CheckFlow != 0 {
		out = append(out, p.checkFlow()...)
	}
	return out
}

// ---- helpers over tokens ----

// splitArgs splits tokens at the commas outside parentheses.
func splitArgs(ts []atok) [][]atok {
	var out [][]atok
	depth, from := 0, 0
	for i, t := range ts {
		if t.kind != tOp {
			continue
		}
		switch t.op {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, ts[from:i])
				from = i + 1
			}
		}
	}
	return append(out, ts[from:])
}

// parenArg returns the tokens inside the parentheses that open at ts[i] and
// the index after the closing one; ok is false without them.
func parenArg(ts []atok, i int) (in []atok, next int, ok bool) {
	if i >= len(ts) || ts[i].kind != tOp || ts[i].op != '(' {
		return nil, i, false
	}
	depth := 0
	for j := i; j < len(ts); j++ {
		if ts[j].kind != tOp {
			continue
		}
		switch ts[j].op {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return ts[i+1 : j], j + 1, true
			}
		}
	}
	return ts[i+1:], len(ts), true
}

// constant reads tokens that are one number, perhaps with a sign.
func constant(ts []atok) (float64, bool) {
	neg := false
	if len(ts) == 2 && ts[0].kind == tOp && (ts[0].op == '-' || ts[0].op == '+') {
		neg = ts[0].op == '-'
		ts = ts[1:]
	}
	if len(ts) != 1 || ts[0].kind != tNum || !ts[0].numOK {
		return 0, false
	}
	if neg {
		return -ts[0].num, true
	}
	return ts[0].num, true
}

func span(ts []atok) (int, int) { return ts[0].s, ts[len(ts)-1].e }

// numString writes a value the way it was meant: whole numbers without a
// point.
func numString(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'g', 10, 64)
}

// isKw reports whether t is the keyword tok.
func isKw(t atok, tok uint16) bool { return t.kind == tKw && t.tok == tok }

// stmtBody drops a leading LET.
func stmtBody(st []atok) []atok {
	if len(st) > 0 && isKw(st[0], tokenLet) {
		return st[1:]
	}
	return st
}

// ---- values ----

func (p *program) checkValues() []Finding {
	var out []Finding
	for _, l := range p.lines {
		for _, t := range l.toks {
			switch {
			case t.kind == tNum && t.numOK && math.Abs(t.num) > maxBasicNum:
				out = append(out, p.newFinding(l, t.s, t.e, Error, CodeRange, "bas_overflow", "bas_why_number", "",
					string(l.text[t.s:t.e])))
			case t.kind == tStr && t.slen > 255:
				out = append(out, p.newFinding(l, t.s, t.e, Error, CodeRange, "bas_string_long", "bas_why_string", "",
					strconv.Itoa(t.slen)))
			}
		}
		for _, st := range l.stmts {
			out = append(out, p.stmtValues(l, st)...)
		}
	}
	return out
}

func (p *program) stmtValues(l *aLine, st []atok) []Finding {
	var out []Finding
	addr := func(kw string, arg []atok) {
		if len(arg) == 0 {
			return
		}
		if v, ok := constant(arg); ok && (v < 0 || v > 65535) {
			s, e := span(arg)
			f := p.newFinding(l, s, e, Error, CodeRange, "bas_address", "bas_why_range", strings.ToLower(kw), kw, numString(v))
			out = append(out, f)
		}
	}
	// at is the constant address the byte goes to, for its documentation
	byteArg := func(kw string, arg []atok, at int) {
		if v, ok := constant(arg); ok && (v < 0 || v >= 256) {
			s, e := span(arg)
			f := p.newFinding(l, s, e, Error, CodeRange, "bas_byte", "bas_why_range", strings.ToLower(kw), kw, numString(v))
			f.Addr = at
			if v >= 256 && v < 65536 && len(arg) == 1 {
				f.Fixes = append(f.Fixes, newFix("fix_low_byte", []Edit{{l.off + s, l.off + e, numString(math.Mod(math.Trunc(v), 256))}},
					numString(math.Mod(math.Trunc(v), 256))))
			}
			out = append(out, f)
		}
	}
	if len(st) > 0 && st[0].kind == tKw {
		args := splitArgs(st[1:])
		at := -1
		if v, ok := constant(args[0]); ok && v >= 0 && v < 65536 {
			at = int(v)
		}
		switch st[0].tok {
		case tokenPoke:
			addr("POKE", args[0])
			if len(args) > 1 {
				byteArg("POKE", args[1], at)
			}
		case tokenSys:
			addr("SYS", args[0])
		case tokenWait:
			addr("WAIT", args[0])
			for _, a := range args[1:] {
				byteArg("WAIT", a, at)
			}
		}
	}
	for i, t := range st {
		switch {
		case t.kind == tKw && (t.tok == tokenPeek || t.tok == tokenChrS):
			arg, _, ok := parenArg(st, i+1)
			if !ok || len(arg) == 0 {
				continue
			}
			if t.tok == tokenPeek {
				addr("PEEK", arg)
			} else if v, ok := constant(arg); ok && (v < 0 || v >= 256) {
				s, e := span(arg)
				out = append(out, p.newFinding(l, s, e, Error, CodeRange, "bas_byte", "bas_why_range", "chr$", "CHR$", numString(v)))
			}
		case t.kind == tOp && t.op == '/' && i+1 < len(st) && st[i+1].kind == tNum && st[i+1].numOK && st[i+1].num == 0:
			n := st[i+1]
			out = append(out, p.newFinding(l, t.s, n.e, Error, CodeRange, "bas_div_zero", "bas_why_div", ""))
		}
	}
	// assignments: integer range and types
	body := stmtBody(st)
	if len(body) < 3 || body[0].kind != tVar {
		return out
	}
	lhs := body[0]
	j := 1
	if lhs.arr {
		_, next, ok := parenArg(body, 1)
		if !ok {
			return out
		}
		j = next
	}
	if j >= len(body) || body[j].kind != tOp || body[j].op != '=' {
		return out
	}
	rhs := body[j+1:]
	if len(rhs) == 0 {
		return out
	}
	if strings.HasSuffix(lhs.name, "%") {
		if v, ok := constant(rhs); ok && (math.Trunc(v) < -32768 || math.Trunc(v) > 32767) {
			s, e := span(rhs)
			out = append(out, p.newFinding(l, s, e, Error, CodeRange, "bas_int_range", "bas_why_number", "", lhs.name, numString(v)))
		}
	}
	out = append(out, p.typeCheck(l, lhs, rhs)...)
	return out
}

// valueType is the type of the first operand of an expression: 's' string,
// 'n' number, 0 unknown.
func valueType(t atok) byte {
	switch t.kind {
	case tStr:
		return 's'
	case tNum:
		return 'n'
	case tVar:
		if strings.HasSuffix(t.name, "$") {
			return 's'
		}
		return 'n'
	case tOp:
		if t.op == '-' || t.op == '+' {
			return 'n'
		}
	case tKw:
		switch {
		case t.tok == tokenStrS || t.tok >= tokenChrS && t.tok <= tokenMidS:
			return 's'
		case t.tok >= tokenSgn && t.tok < tokenChrS, t.tok == tokenFn, t.tok == tokenNot:
			return 'n'
		}
	}
	return 0
}

func (p *program) typeCheck(l *aLine, lhs atok, rhs []atok) []Finding {
	for _, t := range rhs {
		if t.kind == tOp && (t.op == '=' || t.op == '<' || t.op == '>') {
			return nil // a comparison gives a number whatever it compares
		}
	}
	want := byte('n')
	if strings.HasSuffix(lhs.name, "$") {
		want = 's'
	}
	got := valueType(rhs[0])
	if got == 0 || got == want {
		return nil
	}
	first := rhs[0]
	s, e := first.s, first.e
	if first.kind == tKw || first.kind == tVar && first.arr {
		// a function call or an array element: up to its closing parenthesis
		if _, next, ok := parenArg(rhs, 1); ok && next > 1 {
			e = rhs[next-1].e
		}
	}
	key, wrap := "bas_type_str_to_num", "val("
	if want == 's' {
		key, wrap = "bas_type_num_to_str", "str$("
	}
	f := p.newFinding(l, s, e, Error, CodeTypeMismatch, key, "bas_why_type", "", lhs.name)
	if first.kind == tStr || first.kind == tNum || first.kind == tVar && !first.arr {
		text := string(l.text[s:e])
		f.Fixes = append(f.Fixes, newFix("fix_wrap", []Edit{{l.off + s, l.off + e, wrap + text + ")"}}, strings.ToUpper(wrap)+strings.ToUpper(text)+")"))
	}
	return []Finding{f}
}

// ---- arrays ----

type arrayDim struct {
	line *aLine
	s, e int
	name string
	dims []int // -1: not a constant
}

func (p *program) checkArrays() []Finding {
	var out []Finding
	dims := map[string]arrayDim{}
	type use struct {
		line  *aLine
		order int // index of the line
		s, e  int
		name  string
		idx   []int // -1: not a constant
		max   []int
	}
	first := map[string]*use{}
	firstTop := map[string]*use{} // the first use outside subroutine bodies
	said := map[string]bool{}
	var noDim []struct {
		at  int
		key string
	}
	lastDim := lastDims(p)
	for li, l := range p.lines {
		for _, st := range l.stmts {
			inDim := len(st) > 0 && isKw(st[0], tokenDim)
			for i := 0; i < len(st); i++ {
				t := st[i]
				if t.kind != tVar || !t.arr {
					continue
				}
				arg, next, _ := parenArg(st, i+1)
				endCol := st[max(next-1, i)].e // after the closing parenthesis
				var idx []int
				for _, a := range splitArgs(arg) {
					if v, ok := constant(a); ok && v >= 0 && v < 65536 {
						idx = append(idx, int(v))
					} else {
						idx = append(idx, -1)
					}
				}
				if inDim {
					if d, again := dims[t.key]; again {
						f := p.newFinding(l, t.s, t.e, Warning, CodeRedim, "bas_redim", "bas_why_dim", "dim", t.name, numText(d.line.num))
						out = append(out, f)
					} else {
						dims[t.key] = arrayDim{line: l, s: t.s, e: t.e, name: t.name, dims: idx}
						u := firstTop[t.key]
						if p.routine[l.num] {
							u = first[t.key]
						}
						if u != nil && u.order <= li {
							out = append(out, p.newFinding(l, t.s, t.e, Warning, CodeRedim, "bas_dim_after_use", "bas_why_dim", "dim",
								t.name, numText(u.line.num)))
						}
					}
				} else {
					u := first[t.key]
					if u == nil {
						u = &use{line: l, order: li, s: t.s, e: t.e, name: t.name, idx: idx}
						first[t.key] = u
					}
					if firstTop[t.key] == nil && !p.routine[l.num] {
						firstTop[t.key] = &use{line: l, order: li}
					}
					for k, v := range idx {
						if k >= len(u.max) {
							u.max = append(u.max, -1)
						}
						if v > u.max[k] {
							u.max[k] = v
						}
					}
					if d, ok := dims[t.key]; ok || lastDim[t.key] > li {
						if ok {
							for k, v := range idx {
								if k < len(d.dims) && d.dims[k] >= 0 && v > d.dims[k] {
									out = append(out, p.newFinding(l, t.s, endCol, Error, CodeArrayNoDim, "bas_array_bound", "bas_why_dim", "dim",
										t.name, strconv.Itoa(v), numText(d.line.num), strconv.Itoa(d.dims[k])))
									break
								}
							}
						}
					} else {
						for _, v := range idx {
							if v > 10 && !said[t.key] {
								said[t.key] = true
								noDim = append(noDim, struct {
									at  int
									key string
								}{len(out), t.key})
								out = append(out, p.newFinding(l, t.s, endCol, Error, CodeArrayNoDim, "bas_array_no_dim", "bas_why_dim", "dim",
									t.name, strconv.Itoa(v)))
								break
							}
						}
					}
				}
				i = next - 1
			}
		}
	}
	// the fix of an array without DIM: DIM it at the start, as big as its
	// uses need
	for _, nd := range noDim {
		f := &out[nd.at]
		u := first[nd.key]
		parts := make([]string, len(u.max))
		for i, m := range u.max {
			parts[i] = strconv.Itoa(max(m, 10))
		}
		stmt := strings.ToLower(u.name) + "(" + strings.Join(parts, ",") + ")"
		if e, ok := p.atStart("dim " + stmt); ok {
			f.Fixes = append(f.Fixes, newFix("fix_add_dim", []Edit{e}, strings.ToUpper(stmt)))
		}
	}
	return dedupeFindings(out)
}

// lastDims maps the arrays to 1 + the index of the last line with a DIM
// of them; an array with no DIM is not in it (and reads as 0).
func lastDims(p *program) map[string]int {
	out := map[string]int{}
	for li, l := range p.lines {
		for _, st := range l.stmts {
			if len(st) == 0 || !isKw(st[0], tokenDim) {
				continue
			}
			for _, t := range st[1:] {
				if t.kind == tVar && t.arr {
					out[t.key] = li + 1
				}
			}
		}
	}
	return out
}

// keyOf is the name BASIC stores for a name written in full.
func keyOf(name string) string {
	stem, suffix := name, ""
	if n := len(name); n > 0 && (name[n-1] == '$' || name[n-1] == '%') {
		stem, suffix = name[:n-1], name[n-1:]
	}
	if len(stem) > 2 {
		stem = stem[:2]
	}
	return stem + suffix
}

// dedupeFindings keeps one finding per code and key on each place.
func dedupeFindings(in []Finding) []Finding {
	type k struct {
		line, col int
		key       string
	}
	seen := map[k]bool{}
	out := in[:0]
	for _, f := range in {
		x := k{f.Line, f.Col, f.Key}
		if seen[x] {
			continue
		}
		seen[x] = true
		out = append(out, f)
	}
	return out
}

// ---- DEF FN ----

func (p *program) checkFn() []Finding {
	defs := map[string]bool{}
	for _, l := range p.lines {
		for _, st := range l.stmts {
			if len(st) >= 3 && isKw(st[0], tokenDef) && isKw(st[1], tokenFn) && st[2].kind == tFn {
				defs[st[2].key] = true
			}
		}
	}
	var out []Finding
	said := map[string]bool{}
	for _, l := range p.lines {
		for _, st := range l.stmts {
			for i, t := range st {
				if t.kind != tFn || defs[t.key] || said[t.key] || i >= 2 && isKw(st[i-2], tokenDef) {
					continue
				}
				said[t.key] = true
				f := p.newFinding(l, t.s, t.e, Error, CodeFnUndefined, "bas_fn_undefined", "bas_why_fn", "def", t.name)
				stmt := "def fn" + strings.ToLower(t.name) + "(x)=x"
				if e, ok := p.atStart(stmt); ok {
					f.Fixes = append(f.Fixes, newFix("fix_def_fn", []Edit{e}, strings.ToUpper(stmt)))
				}
				out = append(out, f)
			}
		}
	}
	return out
}

// ---- FOR and NEXT ----

type openFor struct {
	key  string
	name string
	line *aLine
	s, e int
}

func (p *program) checkLoops() []Finding {
	fors := map[string]bool{}
	anyFor := false
	for _, l := range p.lines {
		for _, st := range l.stmts {
			if len(st) >= 2 && isKw(st[0], tokenFor) && st[1].kind == tVar {
				fors[st[1].key] = true
				anyFor = true
			}
		}
	}
	var out []Finding
	var stack []openFor
	depthSaid := false
	for _, l := range p.lines {
		for _, st := range l.stmts {
			if len(st) == 0 || st[0].kind != tKw {
				continue
			}
			switch st[0].tok {
			case tokenFor:
				if len(st) < 2 || st[1].kind != tVar {
					continue
				}
				v := st[1]
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i].key == v.key { // FOR of an open loop's variable starts it again
						stack = stack[:i]
						break
					}
				}
				stack = append(stack, openFor{key: v.key, name: v.name, line: l, s: st[0].s, e: v.e})
				if len(stack) > maxForDepth && !depthSaid {
					depthSaid = true
					out = append(out, p.newFinding(l, st[0].s, v.e, Warning, CodeForDepth, "bas_for_depth", "bas_why_for_stack", "for",
						strconv.Itoa(len(stack))))
				}
			case tokenNext:
				vars := splitArgs(st[1:])
				if len(st) == 1 {
					vars = [][]atok{nil}
				}
				for _, a := range vars {
					if !anyFor {
						out = append(out, p.newFinding(l, st[0].s, st[0].e, Error, CodeNextWithoutFor, "bas_next_no_for_any", "bas_why_next", "next"))
						break
					}
					if len(a) == 0 {
						if len(stack) > 0 {
							stack = stack[:len(stack)-1]
						}
						continue
					}
					if a[0].kind != tVar {
						continue
					}
					v := a[0]
					if !fors[v.key] {
						out = append(out, p.newFinding(l, v.s, v.e, Error, CodeNextWithoutFor, "bas_next_no_for", "bas_why_next", "next", v.name))
						continue
					}
					at := -1
					for i := len(stack) - 1; i >= 0; i-- {
						if stack[i].key == v.key {
							at = i
							break
						}
					}
					if at < 0 {
						continue // the loop is opened elsewhere: GOTO decides
					}
					if at < len(stack)-1 {
						inner := stack[len(stack)-1]
						out = append(out, p.newFinding(l, v.s, v.e, Warning, CodeNextCross, "bas_next_cross", "bas_why_next", "next",
							v.name, inner.name, numText(inner.line.num)))
					}
					stack = stack[:at]
				}
			}
		}
	}
	return out
}

// ---- READ and DATA ----

func (p *program) checkData() []Finding {
	items := 0
	type read struct {
		line *aLine
		s, e int
		n    int
	}
	var reads []read
	countable := true
	var mult []int // the trip counts of the open FOR loops; -1 unknown
	trips := 0     // reads so far, times the loops
	firstOver := -1
	stopped := false
	for _, l := range p.lines {
		for _, t := range l.toks {
			if t.kind == tData {
				items += t.items
			}
		}
	}
	for _, l := range p.lines {
		if l.gotoX || len(l.target) > 0 {
			countable = false
		}
		for si, st := range l.stmts {
			if len(st) == 0 || st[0].kind != tKw {
				continue
			}
			switch st[0].tok {
			case tokenRestore, tokenOn, tokenGosub, tokenReturn, tokenRun:
				countable = false
			case tokenEnd, tokenStop:
				if !l.conds[si] && len(mult) == 0 {
					stopped = true
				}
			case tokenFor:
				mult = append(mult, forTrips(st))
			case tokenNext:
				n := len(splitArgs(st[1:]))
				if len(st) == 1 {
					n = 1
				}
				mult = mult[:max(len(mult)-n, 0)]
			case tokenRead:
				n := len(splitArgs(st[1:]))
				reads = append(reads, read{l, st[0].s, st[len(st)-1].e, n})
				if stopped {
					continue
				}
				f := 1
				for _, m := range mult {
					if m < 0 {
						countable = false
					}
					f *= max(m, 1)
					if f > 1<<20 {
						countable = false
						f = 1 << 20
					}
				}
				if l.conds[si] {
					countable = false
				}
				trips += n * f
				if trips > items && firstOver < 0 {
					firstOver = len(reads) - 1
				}
			}
		}
	}
	if len(reads) == 0 {
		return nil
	}
	if items == 0 {
		r := reads[0]
		return []Finding{p.newFinding(r.line, r.s, r.e, Error, CodeOutOfData, "bas_no_data", "bas_why_data", "read")}
	}
	if !countable || firstOver < 0 {
		return nil
	}
	r := reads[firstOver]
	return []Finding{p.newFinding(r.line, r.s, r.e, Error, CodeOutOfData, "bas_out_of_data", "bas_why_data", "read",
		strconv.Itoa(trips), strconv.Itoa(items))}
}

// forTrips is how often a FOR loop with constant bounds runs; -1 when the
// bounds are not constants.
func forTrips(st []atok) int {
	// FOR v = a TO b [STEP c]
	if len(st) < 4 || st[1].kind != tVar || st[2].kind != tOp || st[2].op != '=' {
		return -1
	}
	rest := st[3:]
	to := -1
	stp := -1
	for i, t := range rest {
		if isKw(t, tokenTo) && to < 0 {
			to = i
		}
		if isKw(t, tokenStep) {
			stp = i
		}
	}
	if to < 0 {
		return -1
	}
	a, ok1 := constant(rest[:to])
	endT := rest[to+1:]
	step := 1.0
	ok3 := true
	if stp > to {
		endT = rest[to+1 : stp]
		step, ok3 = constant(rest[stp+1:])
	}
	b, ok2 := constant(endT)
	if !ok1 || !ok2 || !ok3 || step == 0 {
		return -1
	}
	n := math.Floor((b-a)/step) + 1
	if n < 1 {
		return 1 // the body runs once anyway
	}
	if n > 1<<20 {
		return -1
	}
	return int(n)
}
