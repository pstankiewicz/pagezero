package debuginfo

// The JSON debug file of oscar64 (".dbj", written with -g).
//
// The layout below is read from oscar64's source (Compiler::WriteDbjFile in
// Compiler.cpp and Linker::WriteDbjFile in Linker.cpp, release 1.32) and its
// manual; no oscar64 was run for it. The file has four top-level members:
//
//	memory     [{name, xname, start, end, type, source, line}]  every referenced object
//	variables  [{name, start, end, typeid, references}]         placed globals and statics
//	functions  [{name, xname, start, end, typeid, source, line,
//	             lines:[{start, end, source, line}],            code address range -> line
//	             origins:[...],                                 inlined code, not used here
//	             variables:[{name, start, end, base?, enter?, leave?, typeid}]}]
//	types      [{name, typeid, size, type, ...}]
//
// oscar64 prints file names with printf("%s") and no escaping, so a Windows
// path has raw backslashes and the file is not valid JSON there. The reader
// here is therefore a small JSON reader of its own that takes a backslash in
// a string literally (only \" is an escape). It is linear, bounded in depth
// and in the number of values, and everything taken from it is validated.

import (
	"bytes"
	"strings"
)

const (
	maxJSONDepth = 24
	maxJSONNodes = 4 << 20
)

type jsonReader struct {
	b     []byte
	i     int
	nodes int
	bad   bool
}

func (r *jsonReader) ws() {
	for r.i < len(r.b) {
		switch r.b[r.i] {
		case ' ', '\t', '\r', '\n':
			r.i++
		default:
			return
		}
	}
}

// value reads one value: map[string]any, []any, string, float64, bool or nil.
func (r *jsonReader) value(depth int) any {
	r.ws()
	if r.bad || r.i >= len(r.b) || depth > maxJSONDepth {
		r.bad = true
		return nil
	}
	if r.nodes++; r.nodes > maxJSONNodes {
		r.bad = true
		return nil
	}
	switch c := r.b[r.i]; {
	case c == '{':
		r.i++
		m := map[string]any{}
		r.ws()
		if r.i < len(r.b) && r.b[r.i] == '}' {
			r.i++
			return m
		}
		for !r.bad {
			r.ws()
			if r.i >= len(r.b) || r.b[r.i] != '"' {
				r.bad = true
				break
			}
			k := r.str()
			r.ws()
			if r.i >= len(r.b) || r.b[r.i] != ':' {
				r.bad = true
				break
			}
			r.i++
			m[k] = r.value(depth + 1)
			r.ws()
			if r.i < len(r.b) && r.b[r.i] == ',' {
				r.i++
				continue
			}
			if r.i < len(r.b) && r.b[r.i] == '}' {
				r.i++
				return m
			}
			r.bad = true
		}
		return m
	case c == '[':
		r.i++
		var a []any
		r.ws()
		if r.i < len(r.b) && r.b[r.i] == ']' {
			r.i++
			return a
		}
		for !r.bad {
			a = append(a, r.value(depth+1))
			r.ws()
			if r.i < len(r.b) && r.b[r.i] == ',' {
				r.i++
				continue
			}
			if r.i < len(r.b) && r.b[r.i] == ']' {
				r.i++
				return a
			}
			r.bad = true
		}
		return a
	case c == '"':
		return r.str()
	case c == '-' || c >= '0' && c <= '9':
		j := r.i
		for j < len(r.b) && (r.b[j] == '-' || r.b[j] == '+' || r.b[j] == '.' || r.b[j] == 'e' || r.b[j] == 'E' || r.b[j] >= '0' && r.b[j] <= '9') {
			j++
		}
		n, ok := parseNumber(r.b[r.i:j])
		r.i = j
		if !ok {
			r.bad = true
		}
		return float64(n)
	default:
		for _, lit := range []string{"true", "false", "null"} {
			if bytes.HasPrefix(r.b[r.i:], []byte(lit)) {
				r.i += len(lit)
				return lit == "true"
			}
		}
		r.bad = true
		return nil
	}
}

// str reads a string literal; the reader is on the opening quote. A
// backslash is literal except in \" (see the file comment).
func (r *jsonReader) str() string {
	r.i++
	start := r.i
	escaped := false
	for r.i < len(r.b) {
		c := r.b[r.i]
		if c == '\\' && r.i+1 < len(r.b) && r.b[r.i+1] == '"' {
			escaped = true
			r.i += 2
			continue
		}
		if c == '"' {
			s := string(r.b[start:r.i])
			r.i++
			if escaped {
				s = strings.ReplaceAll(s, `\"`, `"`)
			}
			return s
		}
		r.i++
	}
	r.bad = true
	return ""
}

func jsonMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func jsonStr(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// jsonInt returns an integer member; ok is false when it is missing or not a
// number.
func jsonInt(m map[string]any, k string) (int64, bool) {
	f, ok := m[k].(float64)
	if !ok {
		return 0, false
	}
	return int64(f), true
}

// jsonAddr returns a member as an address (0 to $FFFF).
func jsonAddr(m map[string]any, k string) (uint32, bool) {
	n, ok := jsonInt(m, k)
	if !ok || n < 0 || n > 0xFFFF {
		return 0, false
	}
	return uint32(n), true
}

// ParseOscar64Debug reads the ".dbj" file of oscar64 -g: the code addresses
// of every C line of every function (from "lines"), the functions, the
// globals, the locals and parameters, and one symbol per linked object.
// oscar64 gives no assembly lines, so every line of the map is a C line
// (priority 2, as the C lines of ld65).
func (b *Builder) ParseOscar64Debug(data []byte) {
	r := &jsonReader{b: data}
	root := jsonMap(r.value(0))
	if r.bad || root == nil {
		b.Warn("oscar64 debug file: not readable (cut off or damaged)")
		if root == nil {
			return
		}
	}
	room := func(n int) bool {
		if n >= MaxRecords {
			b.limit("debug file records")
			return false
		}
		return true
	}

	mem, _ := root["memory"].([]any)
	for _, v := range mem {
		m := jsonMap(v)
		start, ok1 := jsonAddr(m, "start")
		end, ok2 := jsonInt(m, "end")
		name := jsonStr(m, "name")
		if m == nil || !ok1 || !ok2 || end < int64(start) || name == "" {
			continue
		}
		b.AddSymbol(Symbol{Name: name, Addr: uint16(start), Size: int(min(end-int64(start), 0x10000)), Segment: jsonStr(m, "type")})
	}

	vars, _ := root["variables"].([]any)
	for _, v := range vars {
		m := jsonMap(v)
		start, ok1 := jsonAddr(m, "start")
		end, ok2 := jsonInt(m, "end")
		name := jsonStr(m, "name")
		if m == nil || !ok1 || !ok2 || end <= int64(start) || name == "" || len(name) > maxName || !room(len(b.vars)) {
			continue
		}
		// A variable of the runtime (spentry in crt.h) or of a library header
		// is declared in a file outside the project.
		if refs, _ := m["references"].([]any); len(refs) > 0 {
			if src := jsonStr(jsonMap(refs[0]), "source"); src != "" {
				if _, ok := b.res.Resolve(src); !ok {
					continue
				}
			}
		}
		b.vars = append(b.vars, Variable{Name: name, Addr: uint16(start), Size: int(min(end-int64(start), 0x10000))})
	}

	// A function that was inlined everywhere is listed with the range 0 to its
	// size, though it was never placed (real oscar64 1.32.273 at -O1); the
	// "memory" list has only what the linker placed.
	placed := map[uint32]bool{}
	for _, v := range mem {
		if m := jsonMap(v); jsonStr(m, "type") == "NATIVE_CODE" {
			if start, ok := jsonAddr(m, "start"); ok {
				placed[start] = true
			}
		}
	}

	type fileLine struct {
		file string
		line int64
	}
	have := map[fileLine]bool{}
	lineLists := []struct {
		key  string
		prio int
	}{{"lines", 2}, {"origins", 1}}

	funcs, _ := root["functions"].([]any)
	for _, v := range funcs {
		m := jsonMap(v)
		name := jsonStr(m, "name")
		start, ok1 := jsonAddr(m, "start")
		end, ok2 := jsonInt(m, "end")
		if m == nil || !ok1 || !ok2 || end <= int64(start) || name == "" || len(name) > maxName || !room(len(b.funcs)) {
			continue
		}
		if len(placed) > 0 && !placed[start] {
			continue
		}
		fi := len(b.funcs)
		b.funcs = append(b.funcs, Function{Name: name, Start: uint16(start), End: uint16(min(end, 0x10000))})
		body := int64(-1) // the lowest address of the code of a source line

		// "lines" names the innermost source line of every stretch, so the
		// call of an inlined function belongs to the callee's file and the line
		// of the call has no code. "origins" lists the call too: it is added,
		// under the lines (priority 1, so it never owns an address), for the
		// lines "lines" does not have.
		clear(have)
		for _, list := range lineLists {
			items, _ := m[list.key].([]any)
			for _, lv := range items {
				lm := jsonMap(lv)
				ls, ok1 := jsonAddr(lm, "start")
				le, ok2 := jsonInt(lm, "end")
				ln, ok3 := jsonInt(lm, "line")
				if lm == nil || !ok1 || !ok2 || !ok3 || le <= int64(ls) || ln < 1 {
					continue
				}
				fl := fileLine{jsonStr(lm, "source"), ln}
				if list.prio == 2 {
					have[fl] = true
				} else if have[fl] {
					continue
				}
				if list.prio == 2 && int64(ls) >= int64(start) && (body < 0 || int64(ls) < body) {
					body = int64(ls)
				}
				b.AddLine(Line{File: fl.file, Line: int(min(ln, 1<<30)), Start: ls, End: uint32(min(le, 0x10000)), Prio: list.prio})
			}
		}
		if body > int64(start) && body < int64(min(end, 0x10000)) {
			b.funcs[fi].Body = uint16(body)
		}

		locals, _ := m["variables"].([]any)
		for _, lv := range locals {
			lm := jsonMap(lv)
			ln := jsonStr(lm, "name")
			ls, ok1 := jsonInt(lm, "start")
			le, ok2 := jsonInt(lm, "end")
			if lm == nil || ln == "" || len(ln) > maxName || !ok1 || !ok2 || le < ls || !room(len(b.locals)) {
				continue
			}
			l := Local{Name: ln, Func: name, Size: int(max(0, min(le-ls, 0x10000)))}
			_, hasBase := lm["base"]
			_, hasEnter := lm["enter"]
			switch {
			case hasBase: // on the software stack: start is the offset from the base register
				l.Class, l.Offset, l.HasOffset = "stack", int(max(min(ls, 1<<20), -1<<20)), true
				if base, ok := jsonAddr(lm, "base"); ok && base > 0 && base < 0xFF {
					l.FrameReg, l.HasFrameReg = uint16(base), true // the zero-page pointer (its "stack" or "locals" register)
				}
			case hasEnter: // a static local
				l.Class = "static"
				if ls >= 0 && ls <= 0xFFFF {
					l.Addr, l.HasAddr = uint16(ls), true
				}
			default: // a fast-call parameter lives in zero page registers
				l.Class = "param"
				l.CellUnsure = true
				if ls >= 0 && ls <= 0xFFFF {
					l.Addr, l.HasAddr = uint16(ls), true
				}
			}
			b.locals = append(b.locals, l)
		}
	}
}
