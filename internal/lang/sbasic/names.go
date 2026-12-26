package sbasic

import (
	"strings"

	"pagezero/internal/lang/basic"
)

// systemNames are the C64's own TI, TI$ and ST.
var systemNames = map[string]bool{"ti": true, "st": true}

// twoLetterKeywords cannot be variable names.
var twoLetterKeywords = func() map[string]bool {
	m := map[string]bool{}
	for k := range keywords {
		if len(k) == 2 {
			m[k] = true
		}
	}
	return m
}()

func isAlnum(c byte) bool { return isLetter(c) || isDigit(c) }

func usable(code string, taken map[string]bool) bool {
	return usableIn(nil, code, taken)
}

func usableIn(dw *dialectInfo, code string, taken map[string]bool) bool {
	if dw != nil && dw.two[code] {
		return false
	}
	if taken[code] || twoLetterKeywords[code] || systemNames[code] || code == "" || !isLetter(code[0]) {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !isAlnum(code[i]) {
			return false
		}
	}
	return true
}

const letters = "abcdefghijklmnopqrstuvwxyz"
const alnums = letters + "0123456789"

// mapNames gives each name (without suffix, in order of appearance) a
// unique BASIC V2 name of one or two characters. Short valid names keep
// their spelling; long ones take their first letter and the next letter
// that is free, else any free pair. The second result lists names that
// found no code (BASIC V2 has about 900).
func mapNames(names []string, dw *dialectInfo) (map[string]string, []string) {
	out := make(map[string]string, len(names))
	taken := map[string]bool{}
	for _, s := range names {
		if len(s) <= 2 && (systemNames[s] || usableIn(dw, s, nil)) {
			out[s] = s
			taken[s] = true
		}
	}
	var failed []string
	for _, s := range names {
		if _, ok := out[s]; ok {
			continue
		}
		clean := make([]byte, 0, len(s))
		for i := 0; i < len(s); i++ {
			if isAlnum(s[i]) {
				clean = append(clean, s[i])
			}
		}
		first := byte('a')
		if len(clean) > 0 && isLetter(clean[0]) {
			first = clean[0]
		}
		code := ""
		try := func(o string) bool {
			if usableIn(dw, o, taken) {
				code = o
				return true
			}
			return false
		}
		for k := 1; k < len(clean) && code == ""; k++ {
			try(string([]byte{first, clean[k]}))
		}
		for k := 0; k < len(alnums) && code == ""; k++ {
			try(string([]byte{first, alnums[k]}))
		}
	outer:
		for a := 0; a < len(letters) && code == ""; a++ {
			for b := 0; b < len(alnums); b++ {
				if try(string([]byte{letters[a], alnums[b]})) {
					break outer
				}
			}
		}
		if code == "" {
			failed = append(failed, s)
			code = "zz"
		}
		out[s] = code
		taken[code] = true
	}
	return out, failed
}

// mapNames collects the names the program uses and maps them.
func (c *compiler) mapNames() {
	var names []string
	seen := map[string]bool{}
	var firstTok []tok
	for _, it := range c.items {
		for _, t := range it.toks {
			if t.kind != kName {
				continue
			}
			s := stem(t.text)
			// Only the bare name is a label: `title$` is a variable even
			// when `sub title` exists, and it must be shortened too.
			if c.isLabel(t.text) || seen[s] {
				continue
			}
			seen[s] = true
			names = append(names, s)
			firstTok = append(firstTok, t)
		}
	}
	m, failed := mapNames(names, c.dw)
	c.names = m
	if len(failed) > 0 {
		for i, s := range names {
			if s == failed[0] {
				c.problem(firstTok[i], Error, CodeName, "sb_too_many_vars", itoa(len(failed)))
				break
			}
		}
	}
	c.res.reverse = map[string]string{}
	for _, s := range names {
		if s != m[s] {
			c.res.reverse[m[s]] = s
		}
	}
}

// checkEmitted is the last check on the names the listing will hold. BASIC
// V2 reads only the first two characters of a name and finds keywords
// anywhere inside it, so an emitted variable must be at most two characters,
// must not be a reserved variable (TI, TI$, ST ...) and must not contain a
// keyword. A hit is an error naming the source variable and the emitted name.
func (c *compiler) checkEmitted() {
	done := map[string]bool{}
	for _, it := range c.items {
		for _, t := range it.toks {
			if t.kind != kName || strings.Contains(t.text, "#") || c.isLabel(t.text) {
				continue
			}
			s := stem(t.text)
			if systemNames[s] || done[t.text] {
				continue
			}
			done[t.text] = true
			out := c.basicName(t.text)
			os := stem(out)
			up := strings.ToUpper(out)
			switch {
			case len(os) > 2:
				c.problem(t, Error, CodeName, "sb_emit_long", t.text, up)
				continue
			case basic.ReservedVarIn(c.dialect, up):
				c.problem(t, Error, CodeName, "sb_emit_reserved", t.text, up)
				continue
			}
			if kw, ok := basic.KeywordIn(c.dialect, os); ok {
				c.problem(t, Error, CodeName, "sb_emit_keyword", t.text, up, kw)
			}
		}
	}
}

func (c *compiler) basicName(name string) string {
	s := stem(name)
	suffix := name[len(s):]
	if m, ok := c.names[s]; ok {
		s = m
	}
	return s + suffix
}

// checkAssigned warns about variables read before any assignment, in the
// order of the text.
//
// A global read inside a SUB, PROC or FUNCTION body is not reported when the
// program assigns it somewhere: the check follows the text, not the calls,
// and a routine placed early is called after the variables are set.
func (c *compiler) checkAssigned() {
	ever := map[string]bool{}
	locals := map[string]bool{}
	for _, d := range c.subs {
		if d.kind == dSub {
			continue
		}
		for v := range d.vars {
			locals[mangle(d, v)] = true
		}
		locals[resultName(d)] = true
	}
	for _, it := range c.items {
		start := 0
		for k := 0; k <= len(it.toks); k++ {
			if k == len(it.toks) || it.toks[k].kind == kColon || isKw(it.toks[k], "then") {
				c.assignStatement(it.toks[start:k], ever, nil, nil, nil)
				start = k + 1
			}
		}
	}
	assigned := map[string]bool{}
	warned := map[string]bool{}
	for _, d := range c.subs {
		for _, p := range d.params {
			if d.kind == dSub {
				assigned[p.text] = true
			} else {
				assigned[mangle(d, p.text)] = true
			}
		}
		if d.kind == dFunc {
			assigned[resultName(d)] = true
		}
	}
	for _, it := range c.items {
		start := 0
		for k := 0; k <= len(it.toks); k++ {
			if k == len(it.toks) || it.toks[k].kind == kColon || isKw(it.toks[k], "then") {
				var skip map[string]bool
				if it.inSub {
					skip = ever
				}
				c.assignStatement(it.toks[start:k], assigned, warned, skip, locals)
				start = k + 1
			}
		}
	}
}

// assignStatement records the variables stmt assigns in assigned and warns
// about those it reads first. With warned nil it only records (the first
// pass). Names in skip, except locals, are not reported.
func (c *compiler) assignStatement(stmt []tok, assigned, warned, skip, locals map[string]bool) {
	if len(stmt) == 0 {
		return
	}
	head := stmt[0]
	targets := map[int]bool{}
	switch {
	case head.kind == kName:
		targets[0] = true
	case head.kind == kKw && (head.text == "let" || head.text == "for") && len(stmt) > 1:
		targets[1] = true
	case head.kind == kKw && (head.text == "input" || head.text == "input#" || head.text == "read" || head.text == "get" || head.text == "dim"):
		depth := 0
		for k, t := range stmt[1:] {
			switch {
			case isOp(t, "("):
				depth++
			case isOp(t, ")"):
				depth--
			case t.kind == kName && depth == 0:
				targets[k+1] = true
			}
		}
	case isKw(head, "def"):
		return // DEF FN name(x)=…: x is the function's own
	}
	for k, t := range stmt {
		if t.kind != kName {
			continue
		}
		switch {
		case targets[k]:
			assigned[t.text] = true
		case warned == nil:
		case skip[t.text] && !locals[t.text]:
		case !assigned[t.text] && !warned[t.text] && !systemNames[stem(t.text)] && !strings.Contains(t.text, "#"):
			if k > 0 && isKw(stmt[k-1], "fn") {
				continue
			}
			warned[t.text] = true
			key := "sb_unassigned_n"
			if stem(t.text) != t.text && t.text[len(t.text)-1] == '$' {
				key = "sb_unassigned_s"
			}
			c.problem(t, Warning, CodeUnassigned, key, t.text)
		}
	}
}
