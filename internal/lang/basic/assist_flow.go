package basic

import (
	"sort"
	"strconv"
	"strings"
)

// ---- the flow of the program: GOSUB, RETURN, lines nothing reaches ----

// lineFlow is where a line can go.
type lineFlow struct {
	jumps  []int // GOTO, THEN, ON ... GOTO, RUN: line numbers
	calls  []callSite
	fall   bool   // runs on into the next line
	stopKw uint16 // the keyword that ends it when it does not run on
	rets   []atok // RETURN statements
	code   bool   // has a statement other than REM and DATA
}

type callSite struct {
	target int
	s, e   int // the number after GOSUB
}

// flowOf reads the flow of a line.
func flowOf(l *aLine) lineFlow {
	f := lineFlow{fall: true}
	stop := func(cond bool, tok uint16) {
		if !cond && f.fall {
			f.fall, f.stopKw = false, tok
		}
	}
	for si, st := range l.stmts {
		cond := l.conds[si]
		if len(st) == 0 {
			continue
		}
		if !(isKw(st[0], tokenRem) || isKw(st[0], tokenData)) {
			f.code = true
		}
		// THEN 100: a jump
		if st[0].kind == tNum && si > 0 && cond {
			if n, ok := lineNumberTok(st[0]); ok {
				f.jumps = append(f.jumps, n)
			}
			continue
		}
		for i, t := range st {
			if t.kind != tKw {
				continue
			}
			switch t.tok {
			case tokenGoto, tokenGo:
				n := i + 1
				if t.tok == tokenGo {
					if n >= len(st) || !isKw(st[n], tokenTo) {
						continue
					}
					n++
				}
				nums := targetNums(st[n:])
				f.jumps = append(f.jumps, nums...)
				// ON X GOTO runs on when X is out of range; IF X GOTO only
				// jumps when X holds
				if i == 0 {
					stop(cond, tokenGoto)
				}
			case tokenGosub:
				for k, n := range targetNums(st[i+1:]) {
					tk := st[i+1+2*k]
					f.calls = append(f.calls, callSite{target: n, s: tk.s, e: tk.e})
				}
			case tokenReturn:
				f.rets = append(f.rets, t)
				if i == 0 {
					stop(cond, tokenReturn)
				}
			case tokenEnd, tokenStop, tokenNew, tokenList:
				if i == 0 {
					stop(cond, t.tok)
				}
			case tokenRun:
				if i == 0 {
					f.jumps = append(f.jumps, targetNums(st[i+1:])...)
					stop(cond, tokenRun)
				}
			}
		}
	}
	return f
}

// targetNums reads a list of line numbers: 10,20,30.
func targetNums(ts []atok) []int {
	var out []int
	for i := 0; i < len(ts); i += 2 {
		n, ok := lineNumberTok(ts[i])
		if !ok {
			break
		}
		out = append(out, n)
		if i+1 >= len(ts) || ts[i+1].kind != tOp || ts[i+1].op != ',' {
			break
		}
	}
	return out
}

func lineNumberTok(t atok) (int, bool) {
	if t.kind != tNum || !t.numOK || t.num < 0 || t.num > 63999 || t.num != float64(int(t.num)) {
		return 0, false
	}
	return int(t.num), true
}

// checkFlow follows the program from its first line. It runs only on BASIC
// V2 (a dialect has words of its own that jump) with every jump to a
// number, line numbers that go up, and a size it can walk.
func (p *program) checkFlow() []Finding {
	n := len(p.lines)
	if n == 0 || n > maxFlowLines || !p.ordered || !p.d.IsV2() {
		return nil
	}
	for _, l := range p.lines {
		if l.gotoX {
			return nil
		}
	}
	flows := make([]lineFlow, n)
	entry := make([]bool, n) // a GOSUB leads here
	for i, l := range p.lines {
		flows[i] = flowOf(l)
	}
	for i := range flows {
		for _, c := range flows[i].calls {
			if j, ok := p.byNum[c.target]; ok {
				entry[j] = true
			}
		}
	}
	const (
		inMain = 1
		inSub  = 2
	)
	seen := make([]uint8, n)
	from := make([]int, n) // the line the main program came from, -1 none
	for i := range from {
		from[i] = -1
	}
	type item struct{ i, ctx int }
	queue := []item{{0, inMain}}
	seen[0] = inMain
	var out []Finding
	fellInto := make([]bool, n)
	visit := func(j, ctx, parent int) {
		if seen[j]&uint8(ctx) != 0 {
			return
		}
		seen[j] |= uint8(ctx)
		if ctx == inMain {
			from[j] = parent
		}
		queue = append(queue, item{j, ctx})
	}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		f := flows[it.i]
		for _, c := range f.calls {
			if j, ok := p.byNum[c.target]; ok {
				visit(j, inSub, -1)
			}
		}
		for _, t := range f.jumps {
			if j, ok := p.byNum[t]; ok {
				visit(j, it.ctx, it.i)
			}
		}
		if f.fall && it.i+1 < n {
			if it.ctx == inMain && entry[it.i+1] {
				fellInto[it.i] = true
				continue
			}
			visit(it.i+1, it.ctx, it.i)
		}
	}
	for i, l := range p.lines {
		f := flows[i]
		if fellInto[i] {
			sub := p.lines[i+1]
			fd := p.newFinding(l, l.numS, len(l.text), Warning, CodeFallInto, "bas_fall_into", "bas_why_flow", "end",
				numText(l.num), numText(sub.num))
			if e, ok := p.endAfter(i); ok {
				fd.Fixes = append(fd.Fixes, newFix("fix_insert_end", []Edit{e}, numText(l.num)))
			}
			out = append(out, fd)
		}
		if seen[i]&inMain != 0 && len(f.rets) > 0 {
			via := i
			if from[i] >= 0 {
				via = from[i]
			}
			r := f.rets[0]
			out = append(out, p.newFinding(l, r.s, r.e, Warning, CodeReturnNoGosub, "bas_return_main", "bas_why_return", "return",
				numText(p.lines[via].num)))
		}
	}
	// lines nothing reaches: the first of each run, when it has code
	for i := 1; i < n; i++ {
		if seen[i] != 0 || seen[i-1] == 0 {
			continue
		}
		j := i
		code := false
		for ; j < n && seen[j] == 0; j++ {
			code = code || flows[j].code
		}
		if !code {
			continue
		}
		k := i
		for !flows[k].code {
			k++
		}
		l := p.lines[k]
		prev := p.lines[i-1]
		why := kwName(flows[i-1].stopKw)
		if why == "" {
			why = "GOSUB" // the line before only runs on into a subroutine
		}
		out = append(out, p.newFinding(l, l.numS, len(l.text), Info, CodeUnreachable, "bas_unreachable", "bas_why_flow", "goto",
			numText(l.num), numText(prev.num), why))
	}
	out = append(out, p.checkGosubs(flows, entry)...)
	return out
}

// checkGosubs finds subroutines that can call themselves again before their
// RETURN, and chains of GOSUBs deep enough to fill the stack.
func (p *program) checkGosubs(flows []lineFlow, entry []bool) []Finding {
	n := len(p.lines)
	var subs []int
	index := map[int]int{} // line index -> sub number
	for i := range entry {
		if entry[i] {
			if len(subs) == maxSubs {
				return nil
			}
			index[i] = len(subs)
			subs = append(subs, i)
		}
	}
	type edge struct {
		to   int // sub number
		line int // line index of the GOSUB
		site callSite
	}
	calls := make([][]edge, len(subs))
	budget := 4 * maxFlowLines
	mark := make([]int, n) // the sub number + 1 that saw a line last
	for k, start := range subs {
		stack := []int{start}
		mark[start] = k + 1
		for len(stack) > 0 {
			if budget--; budget < 0 {
				return nil
			}
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			f := flows[i]
			for _, c := range f.calls {
				if j, ok := p.byNum[c.target]; ok {
					calls[k] = append(calls[k], edge{to: index[j], line: i, site: c})
				}
			}
			next := func(j int) {
				if mark[j] != k+1 {
					mark[j] = k + 1
					stack = append(stack, j)
				}
			}
			for _, t := range f.jumps {
				if j, ok := p.byNum[t]; ok {
					next(j)
				}
			}
			if f.fall && i+1 < n {
				next(i + 1)
			}
		}
	}
	var out []Finding
	// recursion: a call that leads back to a sub that is still running
	state := make([]uint8, len(subs)) // 0 new, 1 on the path, 2 done
	depth := make([]int, len(subs))
	said := map[int]bool{}
	var dfs func(k int) int
	steps := 0
	dfs = func(k int) int {
		state[k] = 1
		best := 1
		for _, e := range calls[k] {
			if steps++; steps > 4*maxFlowLines {
				break
			}
			switch state[e.to] {
			case 1:
				if !said[e.line] {
					said[e.line] = true
					l := p.lines[e.line]
					out = append(out, p.newFinding(l, e.site.s, e.site.e, Warning, CodeGosubRecursion, "bas_gosub_recursive", "bas_why_gosub_stack", "gosub",
						numText(p.lines[subs[e.to]].num), numText(p.lines[subs[k]].num)))
				}
			case 0:
				best = max(best, dfs(e.to)+1)
			default:
				best = max(best, depth[e.to]+1)
			}
		}
		state[k] = 2
		depth[k] = best
		return best
	}
	for k := range subs {
		if state[k] == 0 {
			dfs(k)
		}
	}
	for k, start := range subs {
		if depth[k] > maxGosubDepth {
			l := p.lines[start]
			out = append(out, p.newFinding(l, l.numS, l.numE, Warning, CodeGosubRecursion, "bas_gosub_deep", "bas_why_gosub_stack", "gosub",
				numText(l.num), strconv.Itoa(depth[k])))
			break
		}
	}
	return out
}

// ---- edits that add lines and statements ----

// lineEnd is the offset of the end of line l's text.
func (l *aLine) end() int { return l.off + len(l.text) }

// listLen estimates how long a line lists: the number, a blank, the text.
func listLen(num int, body string) int { return len(strconv.Itoa(num)) + 1 + len(body) }

// insertLine makes an edit that adds the line "num body" where its number
// belongs; ok is false when the number is taken.
func (p *program) insertLine(num int, body string) (Edit, bool) {
	if num < 0 || num > 63999 || p.lineOf(num) != nil || !p.ordered {
		return Edit{}, false
	}
	text := strconv.Itoa(num) + " " + body
	// the lines go up (p.ordered): the first one after num by bisection
	if k := sort.Search(len(p.lines), func(i int) bool { return p.lines[i].num > num }); k < len(p.lines) {
		l := p.lines[k]
		return Edit{l.off, l.off, text + "\n"}, true
	}
	if len(p.lines) == 0 {
		return Edit{}, false
	}
	last := p.lines[len(p.lines)-1]
	return Edit{last.end(), last.end(), "\n" + text}, true
}

// atStart makes an edit that runs a statement before the rest of the
// program: in front of the first line's statements, or as a line of its
// own before it when something jumps to the first line (the statement
// would run again) or the line would get too long.
func (p *program) atStart(stmt string) (Edit, bool) {
	if len(p.lines) == 0 || !p.ordered {
		return Edit{}, false
	}
	first := p.lines[0]
	jumped := false
	for _, l := range p.lines {
		for _, t := range l.target {
			if t.number == first.num {
				jumped = true
			}
		}
	}
	body := string(first.text[first.start:])
	if !jumped && listLen(first.num, stmt+":"+body) <= maxListLen {
		at := first.off + first.start
		return Edit{at, at, stmt + ":"}, true
	}
	if first.num > 0 {
		return p.insertLine(first.num-1, stmt)
	}
	return Edit{}, false
}

// endAfter makes an edit that ends the program after line i: a new line
// "n end" before the next one, or ":end" at the end of line i.
func (p *program) endAfter(i int) (Edit, bool) {
	l := p.lines[i]
	if i+1 < len(p.lines) {
		next := p.lines[i+1].num
		for _, step := range []int{10, 5, 1} {
			if n := (l.num/step + 1) * step; n < next {
				return p.insertLine(n, "end")
			}
		}
	}
	for si := range l.stmts {
		if l.conds[si] {
			return Edit{}, false // :END after an IF would only run with it
		}
	}
	if listLen(l.num, string(l.text[l.start:])+":end") > maxListLen {
		return Edit{}, false
	}
	return Edit{l.end(), l.end(), ":end"}, true
}

// ---- fixes for the checks of Lint ----

func (p *program) lintFinding(x Diagnostic) Finding {
	w := whyOf[x.Code]
	f := finding(x, w[0], w[1])
	var l *aLine
	// the lines are in source order: bisection by source line
	if k := sort.Search(len(p.lines), func(i int) bool { return p.lines[i].idx >= x.Line }); k < len(p.lines) && p.lines[k].idx == x.Line {
		l = p.lines[k]
	}
	if l == nil {
		return f
	}
	switch x.Code {
	case CodeTarget:
		f.Fixes = p.targetFixes(l, x)
	case CodeSameVariable:
		if len(x.Args) > 0 {
			arr := false
			for _, v := range p.vars {
				if v.line == l && v.s == x.Col {
					arr = v.arr
				}
			}
			f.Fixes = p.renameVar(x.Args[0], arr)
		}
	case CodeKeywordName:
		f.Fixes = p.renameWord(l, x.Col, x.End)
	case CodeDialectWord:
		if len(x.Args) > 2 && x.Args[2] == "cls" {
			f.Fixes = []Fix{newFix("fix_port_cls", []Edit{{l.off + x.Col, l.off + x.End, "print chr$(147)"}})}
		}
	}
	return f
}

// targetFixes offers the nearest line that exists and a new line with the
// number.
func (p *program) targetFixes(l *aLine, x Diagnostic) []Fix {
	var tg *target
	for k := range l.target {
		if l.target[k].start == x.Col {
			tg = &l.target[k]
		}
	}
	if tg == nil {
		return nil
	}
	var out []Fix
	best := p.nearestNum(tg.number)
	if best >= 0 {
		out = append(out, newFix("fix_nearest_line", []Edit{{l.off + tg.start, l.off + tg.end, strconv.Itoa(best)}}, strconv.Itoa(best)))
	}
	body := "rem"
	for _, t := range l.toks {
		if t.kind == tKw && t.e <= tg.start && t.tok == tokenGosub {
			body = "return"
		}
		if t.kind == tKw && t.e <= tg.start && (t.tok == tokenGoto || t.tok == tokenThen || t.tok == tokenGo) {
			body = "rem"
		}
	}
	if e, ok := p.insertLine(tg.number, body); ok {
		out = append(out, newFix("fix_create_line", []Edit{e}, strconv.Itoa(tg.number), strings.ToUpper(body)))
	}
	return out
}

// nearestNum returns the number of the line nearest to n (the first of two
// equally near), or -1 without lines. The lines go up when p.ordered, and
// then bisection finds it; else every line is looked at.
func (p *program) nearestNum(n int) int {
	best := -1
	if !p.ordered {
		for _, c := range p.lines {
			if best < 0 || abs(c.num-n) < abs(best-n) {
				best = c.num
			}
		}
		return best
	}
	k := sort.Search(len(p.lines), func(i int) bool { return p.lines[i].num >= n })
	if k > 0 {
		best = p.lines[k-1].num
	}
	if k < len(p.lines) && (best < 0 || abs(p.lines[k].num-n) < abs(best-n)) {
		best = p.lines[k].num
	}
	return best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// freshName finds a short name, starting with the letter of the old one if
// it can, that no variable of the program uses yet and that holds no
// keyword.
func (p *program) freshName(first byte) (string, bool) {
	used := map[string]bool{}
	for _, v := range p.vars {
		used[strings.TrimRight(v.key, "$%")] = true
	}
	for _, w := range p.words {
		k := strings.ToUpper(w.text)
		if len(k) > 2 {
			k = k[:2]
		}
		used[k] = true
	}
	ok := func(name string) bool {
		up := strings.ToUpper(name)
		if used[up] || up == "ST" || up == "TI" {
			return false
		}
		for i := range name {
			if _, kw := MatchKeyword([]byte(name[i:])); kw {
				return false
			}
			if _, kw := p.d.matchWord([]byte(name[i:]), false); kw {
				return false
			}
		}
		return true
	}
	if first < 'a' || first > 'z' {
		first = 'a'
	}
	if ok(string(first)) {
		return string(first), true
	}
	const second = "abcdefghijklmnopqrstuvwxyz0123456789"
	for _, f := range []byte{first, 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'j', 'k', 'm', 'p', 'q', 'u', 'w', 'x', 'y', 'z'} {
		for i := 0; i < len(second); i++ {
			if name := string([]byte{f, second[i]}); ok(name) {
				return name, true
			}
		}
	}
	return "", false
}

// renameVar renames every use of a variable written as name (upper case,
// with its suffix) to a name of its own.
func (p *program) renameVar(name string, arr bool) []Fix {
	if name == "" {
		return nil
	}
	suffix := ""
	if c := name[len(name)-1]; c == '$' || c == '%' {
		suffix = string(c)
	}
	fresh, ok := p.freshName(strings.ToLower(name)[0])
	if !ok {
		return nil
	}
	var edits []Edit
	for _, v := range p.vars {
		if v.name == name && v.arr == arr {
			if inWord(v.line.text, v.s, v.e) {
				return nil // SC of SCORE: renaming the word is the other fix
			}
			if len(edits) == maxRenameEdits {
				return nil
			}
			edits = append(edits, Edit{v.line.off + v.s, v.line.off + v.e, fresh + strings.ToLower(suffix)})
		}
	}
	if len(edits) == 0 {
		return nil
	}
	return []Fix{newFix("fix_rename", edits, name, strings.ToUpper(fresh)+suffix)}
}

// wordIsName reports whether a word is plainly meant as a name: it starts
// with one, or =, $, % or ( follows it.
func wordIsName(w wordUse) bool {
	if w.suf != 0 {
		return true
	}
	after := skipSpaces(w.line.text, w.e)
	if after < len(w.line.text) && strings.IndexByte("=(", w.line.text[after]) >= 0 {
		return true
	}
	for _, t := range w.line.toks {
		if (t.kind == tKw || t.kind == tOp) && t.s == w.s {
			return false
		}
	}
	return true
}

// inWord reports whether letters or digits touch s..e: the name is part of
// a longer word.
func inWord(text []byte, s, e int) bool {
	alnum := func(c byte) bool { return isLowerLetter(c) || isDigitByte(c) }
	return s > 0 && alnum(text[s-1]) || e < len(text) && alnum(text[e])
}

// renameWord renames a word that holds a keyword, everywhere it is written,
// when it is plainly a name: it starts with a name, or is followed by =, $,
// % or (.
func (p *program) renameWord(l *aLine, s, e int) []Fix {
	var w *wordUse
	for k := range p.words {
		if p.words[k].line == l && p.words[k].s == s && p.words[k].e == e {
			w = &p.words[k]
		}
	}
	if w == nil {
		return nil
	}
	named := false
	for _, o := range p.words {
		if o.text == w.text && o.suf == w.suf && wordIsName(o) {
			named = true
			break
		}
	}
	if !named {
		return nil
	}
	fresh, ok := p.freshName(w.text[0])
	if !ok {
		return nil
	}
	var edits []Edit
	for _, o := range p.words {
		if o.text == w.text && o.suf == w.suf {
			if len(edits) == maxRenameEdits {
				return nil
			}
			edits = append(edits, Edit{o.line.off + o.s, o.line.off + o.e, fresh})
		}
	}
	suf := ""
	if w.suf != 0 {
		suf = string(w.suf)
	}
	return []Fix{newFix("fix_rename", edits, strings.ToUpper(w.text)+suf, strings.ToUpper(fresh)+suf)}
}
