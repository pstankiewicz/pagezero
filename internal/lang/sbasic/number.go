package sbasic

import (
	"sort"
	"strings"

	"pagezero/internal/lang/basic"
)

const (
	refWidth       = 5 // digits a line number may take: packing measures references so
	addrWidth      = 3 // digits of a POKEd address byte
	maxLineNumber  = 63999
	maxLineBytes   = 250 // tokenized text of a BASIC line, as the plugin warns
	maxBrace       = 24
	settleAttempts = 8
)

// Structured BASIC compiles to BASIC V2 for the C64, so the machine facts
// come from the C64's profile through basic.V2: the load address and what
// the screen editor takes per BASIC line.
var (
	screenLine  = basic.V2.ScreenLine()
	defaultLoad = int(basic.V2.LoadAddress())
)

// measure returns the bytes a line's text takes tokenized and the
// characters LIST shows for it (keywords spelled out, a {control code} as
// one). It follows the ROM tokenizer: keywords outside strings, REM text
// and DATA items stay as written.
func measure(d *basic.Dialect, text string) (tokenized, listed int) {
	b := []byte(text)
	quote := false
	mode := 0 // 0 code, 1 REM text, 2 DATA items
	for i := 0; i < len(b); {
		c := b[i]
		if c == '{' {
			for j := i + 1; j < len(b) && j <= i+maxBrace+1 && b[j] != '"'; j++ {
				if b[j] == '}' {
					tokenized++
					listed++
					i = j + 1
					goto next
				}
			}
		}
		switch {
		case c == '"' && mode != 1:
			quote = !quote
		case mode == 2 && c == ':' && !quote:
			mode = 0
		case mode == 0 && !quote:
			if text, size, ok := basic.MatchWord(d, b[i:]); ok {
				tokenized += size
				listed += len(text)
				i += len(text)
				switch text {
				case "rem":
					mode = 1
				case "data":
					mode = 2
				}
				continue
			}
		}
		tokenized++
		listed++
		i++
	next:
	}
	return tokenized, listed
}

type group struct {
	items []int // indexes into compiler.items
}

// landing: a label that starts a new line (the user's own, and generated
// ones that some jump goes to).
func (c *compiler) landing(label string) bool {
	return label[0] != 0 || c.used[label]
}

// render writes the BASIC text of tokens with a space only where two words
// would run together. numbers and addrs are nil when only measuring.
func (c *compiler) render(toks []tok, numbers, addrs map[string]int) string {
	var sb strings.Builder
	var prev byte
	for _, t := range toks {
		s := t.text
		switch t.kind {
		case kRef:
			s = strings.Repeat("9", refWidth)
			if numbers != nil {
				s = itoa(numbers[t.label])
			}
		case kAddr:
			s = strings.Repeat("9", addrWidth)
			if addrs != nil {
				a := addrs[t.label] - 1
				if t.hi {
					s = itoa(a >> 8 & 0xFF)
				} else {
					s = itoa(a & 0xFF)
				}
			}
		case kName:
			s = c.basicName(t.text)
		}
		switch {
		case t.kind == kRaw:
			switch {
			case strings.TrimSpace(s) == "":
				s = ""
			case prev != 0 && !strings.HasPrefix(s, " "):
				s = " " + strings.TrimLeft(s, " \t")
			}
		case prev != 0 && s != "" && (isAlnum(prev) || prev == '$' || prev == '%' || prev == '.') && (isAlnum(s[0]) || s[0] == '.'):
			s = " " + s
		}
		sb.WriteString(s)
		if s != "" {
			prev = s[len(s)-1]
		}
	}
	return sb.String()
}

// settleLabels finishes what the aliases of jumpOver started. A label that
// stands for another one makes it a jump target (landing). A GOTO whose whole
// job is to jump to the end of the program becomes END: the program ends
// there anyway, and when nothing else jumps to that end the line it needed
// is not made.
func (c *compiler) settleLabels() {
	for a := range c.alias {
		if c.used[a] {
			c.used[c.resolve(a)] = true
		}
	}
	ends := map[string]bool{}
	for _, l := range c.pending {
		if l[0] == 0 {
			ends[l] = true
		}
	}
	if len(ends) == 0 {
		return
	}
	for k := range c.items {
		it := &c.items[k]
		if len(it.toks) == 2 && isKw(it.toks[0], "goto") && it.toks[1].kind == kRef && ends[c.resolve(it.toks[1].label)] {
			it.toks = []tok{mk(kKw, "end", it.toks[0])}
		}
	}
	for l := range ends {
		c.used[l] = false
	}
	for a := range c.alias {
		if ends[c.resolve(a)] {
			c.used[a] = false
		}
	}
	for _, it := range c.items {
		for _, t := range it.toks {
			if t.kind == kRef || t.kind == kAddr {
				if r := c.resolve(t.label); ends[r] {
					c.used[r] = true
				}
			}
		}
	}
}

// number groups the items into numbered lines, settles the line numbers
// and addresses, and builds the result.
func (c *compiler) number() {
	start, step := c.opts.Start, c.opts.Step
	c.settleLabels()
	var groups []group
	size := 0
	for k, it := range c.items {
		_, length := measure(c.dialect, c.render(it.toks, nil, nil))
		newLine := len(groups) == 0 || c.opts.NoPack || it.alone
		if !newLine {
			last := c.items[groups[len(groups)-1].items[len(groups[len(groups)-1].items)-1]]
			newLine = last.endsLine || last.alone || refWidth+1+size+1+length > screenLine
			for _, l := range it.labels {
				if c.landing(l) {
					newLine = true
				}
			}
		}
		if newLine {
			groups = append(groups, group{items: []int{k}})
			size = length
		} else {
			g := &groups[len(groups)-1]
			g.items = append(g.items, k)
			size += 1 + length
		}
	}
	// labels at the very end get an END to land on
	for _, l := range c.pending {
		if c.landing(l) {
			var at tok
			if n := len(c.items); n > 0 {
				at = tok{file: c.items[n-1].file, line: c.items[n-1].line}
			}
			c.items = append(c.items, item{toks: []tok{mk(kKw, "end", at)}, file: at.file, line: at.line, labels: c.pending})
			groups = append(groups, group{items: []int{len(c.items) - 1}})
			c.pending = nil
			break
		}
	}

	labelGroup := map[string]int{}
	for gi, g := range groups {
		for _, k := range g.items {
			for _, l := range c.items[k].labels {
				labelGroup[l] = gi
			}
		}
	}
	for a := range c.alias {
		if gi, ok := labelGroup[c.resolve(a)]; ok {
			labelGroup[a] = gi
		}
	}
	numbers := make(map[string]int, len(labelGroup))
	for l, gi := range labelGroup {
		numbers[l] = start + gi*step
	}
	c.backJumpChecks(groups, labelGroup, numbers)
	load := c.opts.LoadAddress
	bodies := make([][]string, len(groups))
	texts := make([]string, len(groups))
	addrs := map[string]int{}
	settled := false
	for attempt := 0; attempt < settleAttempts && !settled; attempt++ {
		starts := make([]int, len(groups)+1)
		starts[0] = load
		for gi, g := range groups {
			bodies[gi] = bodies[gi][:0]
			for _, k := range g.items {
				bodies[gi] = append(bodies[gi], c.render(c.items[k].toks, numbers, addrs))
			}
			texts[gi] = strings.Join(bodies[gi], ":")
			tl, _ := measure(c.dialect, texts[gi])
			starts[gi+1] = starts[gi] + 5 + tl
		}
		settled = true
		if c.usesAddr {
			next := make(map[string]int, len(labelGroup))
			for l, gi := range labelGroup {
				next[l] = starts[gi]
				if addrs[l] != starts[gi] {
					settled = false
				}
			}
			addrs = next
		}
	}
	if !settled {
		c.diag(0, 0, 0, 1, Error, CodeInternal, "sb_data_settle")
	}

	if n := len(groups); n > 0 && start+(n-1)*step > maxLineNumber {
		over := (maxLineNumber-start)/step + 1
		at := c.items[groups[over].items[0]]
		c.diag(at.file, at.line, 0, 1, Error, CodeLineNumber,
			"sb_line_over", itoa(start+(n-1)*step))
	}

	r := &c.res
	r.Names = c.names
	r.Labels = map[string]int{}
	r.LabelPos = map[string]Pos{}
	r.Consts = c.consts
	r.VarConsts = map[string]string{}
	for _, v := range c.varConsts {
		r.VarConsts[v.name.text] = v.val.text
	}
	r.Subs = map[string]Sub{}
	r.Refs = c.refs
	r.Files = c.files
	r.byNumber = map[int]int{}
	for l, n := range numbers {
		if l[0] != 0 {
			r.Labels[l] = n
		}
	}
	for l, t := range c.labelTok {
		r.LabelPos[l] = Pos{File: c.files[t.file], Line: t.line + 1, Col: t.col + 1}
	}
	for name, d := range c.subs {
		s := Sub{Name: name, Kind: [...]string{"sub", "proc", "function"}[d.kind], Pos: r.LabelPos[name]}
		for _, p := range d.params {
			s.Params = append(s.Params, p.text)
		}
		for _, p := range d.locals {
			s.Locals = append(s.Locals, p.text)
		}
		if d.endTok != nil && d.endTok.file == d.name.file {
			s.End = d.endTok.line + 1
		}
		r.Subs[name] = s
	}
	type key struct{ file, line int }
	seen := map[key]bool{}
	var sb strings.Builder
	for gi, g := range groups {
		num := start + gi*step
		line := Line{Number: num, Text: texts[gi]}
		off := 0
		for bi, k := range g.items {
			it := c.items[k]
			if bi > 0 {
				off++
			}
			line.Parts = append(line.Parts, Part{Start: off, End: off + len(bodies[gi][bi]), File: c.files[it.file], Line: it.line + 1})
			off += len(bodies[gi][bi])
			if kk := (key{it.file, it.line}); !seen[kk] {
				seen[kk] = true
				r.bySource = append(r.bySource, srcEntry{it.file, it.line, num})
			}
		}
		r.byNumber[num] = len(r.Lines)
		r.Lines = append(r.Lines, line)
		sb.WriteString(itoa(num))
		sb.WriteByte(' ')
		sb.WriteString(line.Text)
		sb.WriteByte('\n')
		c.lengthChecks(line, c.items[g.items[0]])
	}
	r.Text = sb.String()
	sort.Slice(r.bySource, func(i, j int) bool {
		a, b := r.bySource[i], r.bySource[j]
		if a.file != b.file {
			return a.file < b.file
		}
		return a.line < b.line
	})
}

// backJumpChecks reports the loop ends whose jump back makes BASIC V2 search
// many lines from the start of the program (see basic.LoopScanWarn). The
// message depends on what stands in front of the loop: SUB bodies or not.
func (c *compiler) backJumpChecks(groups []group, labelGroup, numbers map[string]int) {
	if len(c.backs) == 0 {
		return
	}
	groupOf := make([]int, len(c.items))
	for gi, g := range groups {
		for _, k := range g.items {
			groupOf[k] = gi
		}
	}
	// subLines[g] is how many of the BASIC lines before line group g hold SUB,
	// PROC or FUNCTION bodies (a line counts when any of its items does).
	subLines := make([]int, len(groups)+1)
	for gi, g := range groups {
		subLines[gi+1] = subLines[gi]
		for _, k := range g.items {
			if c.items[k].inSub {
				subLines[gi+1]++
				break
			}
		}
	}
	for _, b := range c.backs {
		tg, ok := labelGroup[b.label]
		if !ok {
			tg, ok = labelGroup[c.resolve(b.label)]
		}
		if !ok || b.item >= len(groupOf) || tg > groupOf[b.item] {
			continue // a jump forward starts its search at the running line
		}
		lines := basic.BackJumpLines(tg)
		if lines < basic.LoopScanWarn {
			continue
		}
		to, cyc := itoa(c.opts.Start+tg*c.opts.Step), itoa(basic.ScanCycles(lines))
		// When most of the lines in front of the loop are SUB, PROC or
		// FUNCTION bodies (the compiler keeps them where they are written, so
		// a program that declares its SUBs first has them before the main
		// code), "move the loop earlier" cannot be done: the loop is the main
		// loop. Then the advice is to write the SUBs after the main loop.
		if subs := subLines[tg]; subs*2 >= lines {
			c.problem(b.at, Info, CodeLoopJump, "sb_loop_jump_subs", b.kw, to, itoa(lines), cyc, itoa(subs))
			continue
		}
		c.problem(b.at, Info, CodeLoopJump, "sb_loop_jump", b.kw, to, itoa(lines), cyc)
	}
}

func (c *compiler) lengthChecks(l Line, first item) {
	tl, listed := measure(c.dialect, l.Text)
	listed += len(itoa(l.Number)) + 1
	switch {
	case tl > maxLineBytes:
		c.diag(first.file, first.line, 0, 1, Warning, CodeLong,
			"sb_long", itoa(l.Number), itoa(tl))
	case listed > screenLine:
		c.diag(first.file, first.line, 0, 1, Warning, CodeScreen,
			"sb_screen", itoa(l.Number), itoa(listed))
	}
}

// Compile compiles structured BASIC source into numbered BASIC V2. The
// result is returned even with errors; check the diagnostics.
func Compile(src []byte, opts Options) (Result, []Diagnostic) {
	res, ds, skipped := compileOnce(src, opts)
	if len(skipped) == 0 {
		return res, ds
	}
	// A profile define whose name the program binds is left out, with one
	// warning each: profile defines are shared by every target.
	rest := make(map[string]int64, len(opts.Defines))
	for k, v := range opts.Defines {
		rest[k] = v
	}
	sort.Strings(skipped)
	for _, n := range skipped {
		delete(rest, strings.ToLower(n))
		for k := range rest {
			if strings.EqualFold(k, n) {
				delete(rest, k)
			}
		}
	}
	opts.Defines = rest
	res, ds, _ = compileOnce(src, opts)
	var warn []Diagnostic
	for _, n := range skipped {
		warn = append(warn, Diagnostic{Pos: Pos{File: NormalizePath(opts.Path), Line: 1, Col: 1}, EndCol: 2,
			Severity: Warning, Code: CodeName, Message: text("sb_define_skipped", []string{n}), Key: "sb_define_skipped", Args: []string{n}})
	}
	return res, append(warn, ds...)
}

func compileOnce(src []byte, opts Options) (Result, []Diagnostic, []string) {
	if opts.Start <= 0 {
		opts.Start = 10
	}
	if opts.Step <= 0 {
		opts.Step = 10
	}
	if opts.LoadAddress <= 0 {
		opts.LoadAddress = defaultLoad
	}
	main := []byte(strings.TrimPrefix(string(src), "\xef\xbb\xbf"))
	opts.Defines, _ = foldNames(opts.Defines)
	var dupOver []string
	opts.Overrides, dupOver = foldNames(opts.Overrides)
	dialect := basic.ResolveDialect(main, opts.Dialect)
	c := &compiler{
		opts:       opts,
		dialect:    dialect,
		dw:         infoFor(dialect),
		dirs:       map[int]basic.Directive{},
		used:       map[string]bool{},
		labelTok:   map[string]tok{},
		dropped:    map[string]bool{},
		consts:     map[string]string{},
		overridden: map[string]bool{},
		implicit:   map[string]bool{},
		dupOver:    dupOver,
		subs:       map[string]*subDef{},
	}
	for _, dir := range basic.Directives(main) {
		c.dirs[dir.Line] = dir
	}
	c.res.Dialect = dialect
	if dialect.IsMachine() {
		// The spec's structured BASIC gives numbered BASIC V2 for a C64; the
		// BASIC of another machine is not its target. Refuse, and go on as V2
		// so that the rest of the source is still checked.
		c.diag(0, 0, 0, 1, Error, CodeDialect, "sb_machine_dialect", dialect.Name)
		c.dialect, c.dw, c.res.Dialect = basic.V2, nil, basic.V2
	}
	c.loadFile(NormalizePath(opts.Path), src, 0, nil)
	if opts.Start > maxLineNumber {
		c.diag(0, 0, 0, 1, Error, CodeLineNumber, "sb_first_line")
		opts.Start = 10
		c.opts.Start = 10
	}
	c.compile()
	sort.SliceStable(c.diags, func(i, j int) bool {
		a, b := c.diags[i], c.diags[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	return c.res, c.diags, c.skipDefs
}

// foldNames lower-cases the names of a define map, as the lexer does for
// const names. Names that differ only in case collapse into one; those
// names are returned sorted, and the smallest original name's value wins.
func foldNames(m map[string]int64) (map[string]int64, []string) {
	if len(m) == 0 {
		return m, nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]int64, len(m))
	var dup []string
	for _, k := range keys {
		l := strings.ToLower(k)
		if _, seen := out[l]; seen {
			dup = append(dup, l)
			continue
		}
		out[l] = m[k]
	}
	return out, dup
}
