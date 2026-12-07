package basic

import (
	"math"
	"strconv"
	"strings"
)

// Explaining a run time error: the interpreter says which error and in
// which line; the source and the variables when it stopped say why, and the
// assistant's checks give the fixes.

// CodeRuntime is the code of a finding made from a run time error.
const CodeRuntime = "runtime"

// RuntimeVar is a variable when the program stopped.
type RuntimeVar struct {
	Name  string // as BASIC lists it: "A", "B%", "C$"
	Array bool
	Dims  []int  // elements per dimension of an array
	Text  string // the value as BASIC prints it (a simple variable)
	Num   float64
	IsNum bool
}

// RuntimeError is a stop of a program: Err is the error number (1 to 30;
// 0 with End or Break), Line the BASIC line.
type RuntimeError struct {
	Err   int
	Text  string // "?BAD SUBSCRIPT ERROR"
	Line  int
	End   bool // END
	Break bool // STOP or the STOP key
	Vars  []RuntimeVar
}

// errorInfo is what the assistant knows about an error number: the reason
// key, the help topic and the codes of the checks that find its causes.
var errorInfo = map[int]struct {
	help  string
	codes []string
}{
	10: {"next", []string{CodeNextWithoutFor, CodeNextCross}},
	11: {"", []string{CodeKeywordName, CodeCapitals, CodeDialectWord}},
	12: {"return", []string{CodeFallInto, CodeReturnNoGosub}},
	13: {"data", []string{CodeOutOfData}},
	14: {"", []string{CodeRange}},
	15: {"", []string{CodeRange}},
	16: {"gosub", []string{CodeForDepth, CodeGosubRecursion}},
	17: {"goto", []string{CodeTarget}},
	18: {"dim", []string{CodeArrayNoDim}},
	19: {"dim", []string{CodeRedim}},
	20: {"", []string{CodeRange}},
	22: {"", []string{CodeTypeMismatch}},
	23: {"", []string{CodeRange}},
	27: {"def", []string{CodeFnUndefined}},
}

// maxRuntimeVars bounds the variables an explanation names.
const maxRuntimeVars = 8

// Explanation is a run time error explained: the finding (on the source
// line, the whole line, with the fixes), and the values of the variables
// the line uses ("A = 15").
type Explanation struct {
	Finding
	Vars []string
}

// ExplainError explains a stop of a BASIC program whose source is src (nil
// dialect: BASIC V2). The finding's Line is the 0-based source line of the
// BASIC line, or -1 when src has no such line.
func ExplainError(src []byte, d *Dialect, e RuntimeError) Explanation {
	if len(src) > MaxAssistBytes {
		src = nil
	}
	p := parseProgram(src, ResolveDialect(src, d))
	l := p.lineOf(e.Line)
	ln := strconv.Itoa(e.Line)
	f := Finding{Addr: -1}
	f.Line = -1
	if l != nil {
		f.Line = l.idx
	}
	f.Code = CodeRuntime
	switch {
	case e.End:
		f.Severity, f.Key, f.Args = Info, "bas_rt_end", []string{ln}
		f.WhyKey, f.Help = "bas_rt_why_end", "end"
	case e.Break:
		f.Severity, f.Key, f.Args = Info, "bas_rt_break", []string{ln}
		f.WhyKey, f.Help = "bas_rt_why_break", "stop"
	default:
		f.Severity = Error
		f.Key, f.Args = "bas_rt_plain", []string{e.Text, ln}
		f.WhyKey = "bas_rt_why_" + strconv.Itoa(e.Err)
		if _, ok := english[f.WhyKey]; !ok {
			f.WhyKey = "bas_rt_why_other"
		}
		info := errorInfo[e.Err]
		f.Help = info.help
		if l != nil {
			if key, args, fix := p.detail(l, e); key != "" {
				f.Key, f.Args = key, append([]string{e.Text, ln}, args...)
				if fix != nil {
					f.Fixes = append(f.Fixes, *fix)
				}
			}
			f.Fixes = append(f.Fixes, p.causeFixes(l, info.codes)...)
		}
	}
	f.Message = MessageText(f.Key, f.Args...)
	f.Why = MessageText(f.WhyKey)
	x := Explanation{Finding: f}
	if l != nil {
		x.Vars = lineVars(p, l, e.Vars)
	}
	return x
}

// causeFixes are the fixes of the assistant's findings that explain the
// error: on its line, or, for a RETURN without GOSUB, where the program
// runs into the subroutine.
func (p *program) causeFixes(l *aLine, codes []string) []Fix {
	if len(codes) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, c := range codes {
		want[c] = true
	}
	var out []Fix
	seen := map[string]bool{}
	add := func(f Finding) {
		for _, fx := range f.Fixes {
			if !seen[fx.Title] {
				seen[fx.Title] = true
				out = append(out, fx)
			}
		}
	}
	all := Assist(p.src, p.d)
	for _, f := range all {
		if want[f.Code] && f.Line == l.idx {
			add(f)
		}
	}
	if want[CodeFallInto] && len(out) == 0 {
		for _, f := range all {
			if f.Code == CodeFallInto {
				add(f)
			}
		}
	}
	return out
}

// runtimeVar finds the variable of a name as BASIC keeps it (SC$).
func runtimeVar(vars []RuntimeVar, key string, array bool) *RuntimeVar {
	for i := range vars {
		if vars[i].Name == key && vars[i].Array == array {
			return &vars[i]
		}
	}
	return nil
}

// value is the value of an index expression: a constant, or a simple
// variable whose value is known.
func value(ts []atok, vars []RuntimeVar) (float64, bool) {
	if v, ok := constant(ts); ok {
		return v, true
	}
	if len(ts) == 1 && ts[0].kind == tVar && !ts[0].arr {
		if rv := runtimeVar(vars, ts[0].key, false); rv != nil && rv.IsNum {
			return rv.Num, true
		}
		if !strings.HasSuffix(ts[0].key, "$") {
			return 0, true // a variable not yet set is 0
		}
	}
	return 0, false
}

// detail says more about an error from the line and the variables: the
// key and arguments of the message after "?ERROR IN line: ", and a fix.
func (p *program) detail(l *aLine, e RuntimeError) (string, []string, *Fix) {
	switch e.Err {
	case 18: // BAD SUBSCRIPT
		for _, st := range l.stmts {
			inDim := len(st) > 0 && isKw(st[0], tokenDim)
			for i, t := range st {
				if t.kind != tVar || !t.arr || inDim {
					continue
				}
				arg, _, _ := parenArg(st, i+1)
				dims := []int{11}
				if rv := runtimeVar(e.Vars, t.key, true); rv != nil && len(rv.Dims) > 0 {
					dims = rv.Dims
				}
				for k, a := range splitArgs(arg) {
					v, ok := value(a, e.Vars)
					n := 11
					if k < len(dims) {
						n = dims[k]
					}
					if !ok || v >= 0 && int(v) < n {
						continue
					}
					idx := numString(math.Trunc(v))
					return "bas_rt_subscript", []string{t.name, strconv.Itoa(n), strconv.Itoa(n - 1), idx}, p.growArray(t, int(v), k)
				}
			}
		}
	case 20: // DIVISION BY ZERO
		for _, st := range l.stmts {
			for i, t := range st {
				if t.kind != tOp || t.op != '/' || i+1 >= len(st) || st[i+1].kind != tVar || st[i+1].arr {
					continue
				}
				if v, ok := value(st[i+1:i+2], e.Vars); ok && v == 0 {
					return "bas_rt_zero", []string{st[i+1].name}, nil
				}
			}
		}
	case 19: // REDIM'D ARRAY
		for _, st := range l.stmts {
			if len(st) > 1 && isKw(st[0], tokenDim) {
				for _, t := range st[1:] {
					if t.kind == tVar && t.arr && runtimeVar(e.Vars, t.key, true) != nil {
						return "bas_rt_redim", []string{t.name}, nil
					}
				}
			}
		}
	}
	return "", nil, nil
}

// growArray is the fix of an index past the end: a DIM big enough at the
// start of the program, or a bigger first dimension in the DIM there is.
func (p *program) growArray(t atok, idx, dim int) *Fix {
	if idx < 0 || idx > 32767 {
		return nil
	}
	for _, l := range p.lines {
		for _, st := range l.stmts {
			if len(st) < 2 || !isKw(st[0], tokenDim) {
				continue
			}
			for i, u := range st[1:] {
				if u.kind != tVar || !u.arr || u.key != t.key {
					continue
				}
				arg, _, _ := parenArg(st, i+2)
				args := splitArgs(arg)
				if dim >= len(args) {
					return nil
				}
				if _, ok := constant(args[dim]); !ok || len(args[dim]) != 1 {
					return nil
				}
				a := args[dim][0]
				fx := newFix("fix_grow_dim", []Edit{{l.off + a.s, l.off + a.e, strconv.Itoa(idx)}}, u.name, strconv.Itoa(idx))
				return &fx
			}
		}
	}
	if dim != 0 {
		return nil
	}
	stmt := strings.ToLower(t.name) + "(" + strconv.Itoa(max(idx, 10)) + ")"
	if e, ok := p.atStart("dim " + stmt); ok {
		fx := newFix("fix_add_dim", []Edit{e}, strings.ToUpper(stmt))
		return &fx
	}
	return nil
}

// lineVars lists the values of the variables a line uses.
func lineVars(p *program, l *aLine, vars []RuntimeVar) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range p.vars {
		if v.line != l || seen[v.key+strconv.FormatBool(v.arr)] || len(out) == maxRuntimeVars {
			continue
		}
		seen[v.key+strconv.FormatBool(v.arr)] = true
		rv := runtimeVar(vars, v.key, v.arr)
		switch {
		case rv == nil && v.arr:
			// not made yet
		case rv == nil && strings.HasSuffix(v.key, "$"):
			out = append(out, v.name+` = ""`)
		case rv == nil:
			out = append(out, v.name+" = 0")
		case v.arr:
			dims := make([]string, len(rv.Dims))
			for i, n := range rv.Dims {
				dims[i] = strconv.Itoa(n - 1)
			}
			out = append(out, "DIM "+v.name+"("+strings.Join(dims, ",")+")")
		default:
			out = append(out, v.name+" = "+strings.TrimSpace(rv.Text))
		}
	}
	return out
}
