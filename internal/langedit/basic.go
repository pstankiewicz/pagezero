package langedit

// BASIC V2 (.bas) and structured BASIC (.sbas): hover, completion, go to
// line or label, and the jumps to a line or label. The hover texts, the
// keyword help and the choice of what is looked up follow
// c64_asm/basicsupport.py of the C64 Studio plugin (MIT License, see
// THIRD_PARTY_NOTICES.md).

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/helpref"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/machine"
)

// BASIC tokens whose number argument is a memory address.
const (
	tokWait = 0x92
	tokPoke = 0x97
	tokSys  = 0x9E
	tokPeek = 0xC2
)

// maxVars bounds the variable names offered by completion.
const maxVars = 500

type basicProv struct {
	env  Env
	sbas bool

	dialect *basic.Dialect // the dialect of the file name (.sbs, .tsb); a #dialect directive overrides it
	dver    uint64
	dhave   bool
	dcur    *basic.Dialect

	ver  uint64
	have bool
	prog *basic.Program // .bas
	res  *sbasic.Result // .sbas
	vars []string       // .bas: the variables used, lower case
	subs map[string]int // .sbas: sub names found by a quick scan
	scan map[string]int // .sbas: labels found by a quick scan (completion)

	hintAt time.Time // .sbas: when the hints last compiled
}

func newBasic(env Env, sbas bool) *basicProv {
	p := &basicProv{env: env, sbas: sbas, dialect: basic.V2}
	if !sbas {
		p.dialect = basic.DialectForPath("x" + env.Suffix)
	}
	return p
}

// maxDirectiveLines is how many leading lines are searched for #dialect.
const maxDirectiveLines = 64

// dialectOf is the dialect of the document: a #dialect directive in its
// leading lines, else the one of the file name. Read once for each version.
func (p *basicProv) dialectOf(t Text) *basic.Dialect {
	if p.dhave && p.dver == t.Version() {
		return p.dcur
	}
	var head []byte
	for i := 0; i < t.Lines() && i < maxDirectiveLines; i++ {
		b := t.Line(i, nil)
		if len(b) > MaxLineChars {
			break
		}
		head = append(head, b...)
		head = append(head, '\n')
	}
	p.dver, p.dhave = t.Version(), true
	def := p.dialect
	if def.IsV2() && !p.sbas {
		def = basic.DialectFor(p.env.machine()) // BASIC 3.5 in a Plus/4 project
	}
	p.dcur = basic.ResolveDialect(head, def)
	return p.dcur
}

// analyse reads the whole text, once for each version of it. ok is false for
// a file over MaxLiveChars.
func (p *basicProv) analyse(t Text) bool {
	if t.Len() > MaxLiveChars {
		return false
	}
	if p.have && p.ver == t.Version() {
		return true
	}
	src := t.Bytes()
	p.ver, p.have = t.Version(), true
	p.prog, p.res, p.vars, p.scan = nil, nil, nil, nil
	if p.sbas {
		r, _ := sbasic.Compile(src, sbasic.Options{Path: sbasMain, Dialect: p.dialectOf(t), Defines: p.env.defines()})
		p.res = &r
		return true
	}
	d := p.dialectOf(t)
	p.prog = basic.AnalyseDialect(src, d)
	seen := map[string]bool{}
	for pos := 0; pos < len(src) && len(p.vars) < maxVars; {
		end := pos
		for end < len(src) && src[end] != '\n' {
			end++
		}
		if end-pos <= MaxLineChars {
			l := basic.CrunchDialect(src[pos:end], d)
			for _, pc := range l.Pieces {
				if pc.Kind == basic.PieceVariable && len(p.vars) < maxVars {
					v := strings.ToLower(string(src[pos+pc.Start : pos+pc.End]))
					if !seen[v] {
						seen[v] = true
						p.vars = append(p.vars, v)
					}
				}
			}
		}
		pos = end + 1
	}
	return true
}

// ---- hover ----

func (p *basicProv) Hover(t Text, off int) (Hover, bool) {
	if t.Len() > MaxLiveChars {
		return Hover{}, false
	}
	text, _, col, start, ok := lineAt(t, off)
	if !ok {
		return Hover{}, false
	}
	if p.sbas {
		return p.hoverSBas(t, text, col, start)
	}
	d := p.dialectOf(t)
	l := basic.CrunchDialect(text, d)
	pc, found := l.PieceAt(col)
	if !found {
		return Hover{}, false
	}
	h := Hover{Start: start + pc.Start, End: start + pc.End}
	word := string(text[pc.Start:pc.End])
	switch pc.Kind {
	case basic.PieceKeyword:
		h.Markdown = p.keywordMarkdown(d, pc.Value, word)
	case basic.PieceControl:
		h.Markdown = p.controlMarkdown(word, byte(pc.Value))
	case basic.PieceNumber:
		if tg, ok := l.TargetAt(col, false); ok {
			if !p.analyse(t) {
				return Hover{}, false
			}
			h.Markdown = p.targetMarkdown(t, tg.Number)
			break
		}
		kw, ok := l.KeywordBefore(text, pc.Start)
		if !ok || !memoryKeyword(kw) {
			return Hover{}, false
		}
		h.Markdown = p.addressMarkdown(p.machineOf(d), word, word, kw)
	case basic.PieceLineNo:
		if !l.HasNumber || !p.analyse(t) {
			h.Markdown = p.env.TF("lang_hover_line", map[string]any{"N": l.Number})
			break
		}
		n := len(p.prog.Uses[l.Number])
		if n == 1 {
			h.Markdown = p.env.TF("lang_hover_line_refs_one", map[string]any{"N": l.Number, "Count": n})
		} else {
			h.Markdown = p.env.TF("lang_hover_line_refs_other", map[string]any{"N": l.Number, "Count": n})
		}
	case basic.PieceVariable:
		h.Markdown = p.variableMarkdown(word)
	default:
		return Hover{}, false
	}
	return h, true
}

func memoryKeyword(tok int) bool {
	return tok == tokPoke || tok == tokSys || tok == tokWait || tok == tokPeek
}

func (p *basicProv) keywordMarkdown(d *basic.Dialect, token int, written string) string {
	if d.IsMachine() { // BASIC 3.5, 7.0: one table, one or two byte tokens
		text, ok := d.TokenText(uint16(token))
		if !ok {
			return written
		}
		tok := "$" + hex2(token&0xff)
		if token > 0xff {
			tok = "$" + hex2(token>>8) + " " + tok
		}
		md := "**" + strings.ToUpper(text) + "** · " + d.Name + " · token " + tok
		if !strings.EqualFold(written, text) {
			md += p.env.TF("lang_hover_keyword_written", map[string]any{"Word": written})
		}
		if h := p.machineHelp(d, text); h != "" {
			md += "\n\n" + h
		}
		return md
	}
	if token > 0xff { // $64 and the number of a word of the dialect
		text, _ := d.WordFor(byte(token))
		md := "**" + strings.ToUpper(text) + "** · " + d.Name + " · token $64 $" + hex2(token&0xff)
		if !strings.EqualFold(written, text) {
			md += p.env.TF("lang_hover_keyword_written", map[string]any{"Word": written})
		}
		if h := p.wordHelp(text); h != "" {
			md += "\n\n" + h
		}
		return md
	}
	kw := basic.Keywords[token-0x80]
	md := "**" + strings.ToUpper(kw.Text) + "** · token $" + hex2(token)
	if !strings.EqualFold(written, kw.Text) {
		md += p.env.TF("lang_hover_keyword_written", map[string]any{"Word": written})
	}
	if d := p.v2Help(kw.Text); d != "" {
		md += "\n\n" + d
	}
	return md
}

func (p *basicProv) controlMarkdown(written string, code byte) string {
	md := p.env.TF("lang_hover_petscii", map[string]any{"Written": written, "Hex": hex2(int(code)), "Dec": int(code)})
	if h := p.ctlHelp(code); h != "" {
		md += "\n\n" + upperFirst(h)
	}
	if c, ok := basic.TextColour(code); ok {
		md += "\n\n" + p.env.TF("lang_hover_text_colour", map[string]any{"N": c, "Name": colourName(c)})
	}
	return md
}

func (p *basicProv) variableMarkdown(word string) string {
	name := strings.ToUpper(word)
	suffix := ""
	if n := len(name); n > 0 && (name[n-1] == '$' || name[n-1] == '%') {
		suffix = name[n-1:]
	}
	stem := name[:len(name)-len(suffix)]
	data := map[string]any{"Name": name}
	var md string
	switch suffix {
	case "$":
		md = p.env.TF("lang_hover_var_string", data)
	case "%":
		md = p.env.TF("lang_hover_var_integer", data)
	default:
		md = p.env.TF("lang_hover_var_float", data)
	}
	if len(stem) > 2 {
		md += "\n\n" + p.env.TF("lang_hover_var_two", map[string]any{"Short": stem[:2] + suffix})
	}
	return md
}

func (p *basicProv) targetMarkdown(t Text, number int) string {
	src, ok := p.prog.Numbered[number]
	if !ok {
		return p.env.TF("lang_hover_line_missing", map[string]any{"N": number})
	}
	if src >= t.Lines() {
		return p.env.TF("lang_hover_line", map[string]any{"N": number})
	}
	return p.env.TF("lang_hover_line_target", map[string]any{"N": number, "Src": src + 1, "Text": lineText(t, src)})
}

// machineOf is the machine whose memory a program in dialect d addresses:
// the Plus/4 or the C128 for BASIC 3.5 and 7.0, else the project's machine.
func (p *basicProv) machineOf(d *basic.Dialect) machine.Profile {
	if d.IsMachine() {
		return d.Machine()
	}
	return p.env.machine()
}

// addressMarkdown is the hover of a number that is a memory address in the
// memory of m: word is as written, value the text to work out ("$d020",
// "%101", "53280").
func (p *basicProv) addressMarkdown(m machine.Profile, word, value string, kw int) string {
	v, ok := basicNumber(value)
	if !ok {
		return word
	}
	md := numberMarkdown(p.env, m, word, v)
	if kw == tokSys && p.env.Labels != nil {
		if names := p.env.Labels(v); len(names) > 0 {
			md += "\n\n" + p.env.TF("lang_hover_asm_labels", map[string]any{"Names": strings.Join(names, ", ")})
		}
	}
	return md
}

// basicNumber reads 53280, $d020 and %101 (the last two in structured BASIC).
func basicNumber(s string) (int, bool) {
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		base, s = 16, s[1:]
	case strings.HasPrefix(s, "%"):
		base, s = 2, s[1:]
	}
	if s == "" || len(s) > 18 {
		return 0, false
	}
	n, err := strconv.ParseInt(s, base, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return int(n), true
}

// sbasMain is the path a structured file is analysed as.
const sbasMain = "main.sbas"

// sbasWords are the words of structured BASIC the completion offers.
var sbasWords = []string{
	"do", "loop", "while", "wend", "end while", "until", "repeat", "exit do", "exit", "else", "elseif", "else if", "end if",
	"const", "var const", "sub", "end sub", "call", "include", "proc", "end proc", "exit proc", "function", "end function",
	"local", "select case", "case", "case else", "end select",
}

// sbasLocalOwner returns the PROC or FUNCTION whose parameter or local a
// name written on a line (1-based) of the analysed file is, or "".
func sbasLocalOwner(res *sbasic.Result, line int, name string) string {
	if res == nil {
		return ""
	}
	low := strings.ToLower(name)
	for _, s := range res.Subs {
		if s.File == sbasMain && s.Line <= line && (line <= s.End || s.End == 0) && s.Owns(low) {
			return s.Name
		}
	}
	return ""
}

func (p *basicProv) hoverSBas(t Text, text []byte, col, start int) (Hover, bool) {
	if !p.analyse(t) {
		return Hover{}, false
	}
	src := string(text)
	d := p.dialectOf(t)
	toks := sbasic.ScanLineDialect(src, d)
	k := -1
	for i, tk := range toks {
		if tk.Col <= col && col < max(tk.End, tk.Col+1) {
			k = i
			break
		}
	}
	if k < 0 {
		return Hover{}, false
	}
	tk := toks[k]
	h := Hover{Start: start + tk.Col, End: start + tk.End}
	res := p.res
	if tk.Kind == sbasic.TokKeyword && tk.Text == "end" && k+1 < len(toks) && toks[k+1].Text == "if" {
		h.End = start + toks[k+1].End
		h.Markdown = p.env.TF("lang_hover_sbas_endif", nil)
		return h, true
	}
	switch tk.Kind {
	case sbasic.TokKeyword:
		if w, ok := d.Lookup(tk.Text); ok {
			h.Markdown = p.keywordMarkdown(d, int(basic.PrefixToken)<<8|int(w.Sub), tk.Text)
			return h, true
		}
		for _, kw := range basic.Keywords {
			if kw.Text == tk.Text {
				h.Markdown = p.keywordMarkdown(basic.V2, int(kw.Token), tk.Text)
				return h, true
			}
		}
	case sbasic.TokWord:
		h.Markdown = p.env.TF("lang_hover_sbas_word", map[string]any{"Name": strings.ToUpper(tk.Text)})
		return h, true
	case sbasic.TokString:
		i := strings.LastIndexByte(src[tk.Col:min(col+1, len(src))], '{')
		if i < 0 {
			return Hover{}, false
		}
		i += tk.Col
		j := strings.IndexByte(src[i:], '}')
		if j < 0 || col >= i+j+1 || i+j+1 > tk.End {
			return Hover{}, false
		}
		out, why := basic.ParseControlCode([]byte(src[i+1 : i+j]))
		if why != "" || len(out) == 0 {
			return Hover{}, false
		}
		h.Start, h.End = start+i, start+i+j+1
		h.Markdown = p.controlMarkdown(src[i:i+j+1], out[0])
		return h, true
	case sbasic.TokNumber:
		prev := k - 1
		if prev >= 0 && toks[prev].Text == "(" && k > 1 {
			prev = k - 2
		}
		if prev < 0 || toks[prev].Kind != sbasic.TokKeyword {
			return Hover{}, false
		}
		for _, kw := range basic.Keywords {
			if kw.Text == toks[prev].Text && memoryKeyword(int(kw.Token)) {
				word := src[tk.Col:tk.End]
				h.Markdown = p.addressMarkdown(p.env.machine(), word, tk.Text, int(kw.Token))
				return h, true
			}
		}
	case sbasic.TokName:
		if s, ok := res.Subs[tk.Text]; ok && (s.Kind == "proc" || s.Kind == "function") {
			h.Markdown = p.env.TF("lang_hover_sbas_proc", map[string]any{"Name": s.Name, "Kind": s.Kind, "Params": strings.Join(s.Params, ", ")})
			return h, true
		}
		if line, ok := res.Labels[tk.Text]; ok {
			h.Markdown = p.env.TF("lang_hover_sbas_label", map[string]any{"Name": tk.Text, "N": line})
			return h, true
		}
		if v, ok := res.Consts[tk.Text]; ok {
			h.Markdown = p.env.TF("lang_hover_sbas_const", map[string]any{"Name": tk.Text, "Value": v})
			return h, true
		}
		if v, ok := res.VarConsts[tk.Text]; ok {
			h.Markdown = p.env.TF("lang_hover_sbas_varconst", map[string]any{"Name": tk.Text, "Value": v})
			return h, true
		}
		if s, ok := res.Subs[tk.Text]; ok {
			h.Markdown = p.env.TF("lang_hover_sbas_sub", map[string]any{"Name": s.Name, "Params": strings.Join(s.Params, ", ")})
			return h, true
		}
		line, _ := t.LineOf(start)
		if owner := sbasLocalOwner(res, line+1, tk.Text); owner != "" {
			h.Markdown = p.env.TF("lang_hover_sbas_local", map[string]any{"Name": tk.Text, "Proc": owner,
				"Basic": strings.ToUpper(res.BasicNameAt(sbasMain, line+1, tk.Text))})
			return h, true
		}
		h.Markdown = p.env.TF("lang_hover_sbas_name", map[string]any{"Name": tk.Text, "Basic": strings.ToUpper(res.BasicName(tk.Text))})
		return h, true
	}
	return Hover{}, false
}

// ---- completion ----

// wordChars are what a BASIC keyword being typed is made of.
func isBasicWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '$' || c == '#' || c == '('
}

func (p *basicProv) Complete(t Text, off int) (Completion, bool) {
	if t.Len() > MaxLiveChars {
		return Completion{}, false
	}
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return Completion{}, false
	}
	col = min(col, len(text))
	before := text[:col]
	// A control code in a string: {re
	if i := strings.LastIndexByte(string(before), '{'); i >= 0 && !strings.Contains(string(before[i:]), "}") &&
		strings.Count(string(before[:i]), `"`)%2 == 1 {
		typed := len(before) - i - 1
		return Completion{Anchor: off - typed, Items: p.controlItems()}, true
	}
	// A line number after GOTO, GOSUB, THEN ...
	k := len(before)
	for k > 0 && before[k-1] >= '0' && before[k-1] <= '9' {
		k--
	}
	if k < len(before) || k > 0 && before[k-1] == ' ' {
		if items := p.lineNumberItems(t, text[:k]); len(items) > 0 {
			return Completion{Anchor: off - (len(before) - k), Items: items}, true
		}
		if k < len(before) {
			return Completion{}, false
		}
	}
	k = len(before)
	for k > 0 && len(before)-k < 12 && isBasicWord(before[k-1]) {
		k--
	}
	var items []Item
	if md := p.dialectOf(t); md.IsMachine() {
		for _, w := range md.Words() {
			tok := "$" + hex2(int(w.Token&0xff))
			if w.Token > 0xff {
				tok = "$" + hex2(int(w.Token>>8)) + " " + tok
			}
			items = append(items, Item{Label: w.Text, Detail: tok + "  " + p.machineHelp(md, w.Text), Insert: w.Text})
		}
	}
	for _, w := range p.dialectOf(t).Words() {
		if p.dialectOf(t).IsMachine() {
			break
		}
		if p.sbas && !sbasic.DialectWordUsable(w.Text) {
			continue // the word is one of structured BASIC (loop, until, exit ...)
		}
		items = append(items, Item{Label: w.Text, Detail: d2(w.Sub) + "  " + p.wordHelp(w.Text), Insert: w.Text})
	}
	for _, kw := range basic.Keywords {
		if kw.Text[0] < 'a' || kw.Text[0] > 'z' {
			continue
		}
		items = append(items, Item{Label: kw.Text, Detail: "$" + hex2(int(kw.Token)) + "  " + p.v2Help(kw.Text), Insert: kw.Text})
	}
	if p.sbas {
		for _, w := range sbasWords {
			items = append(items, Item{Label: w, Detail: p.env.TF("lang_detail_structured", nil), Insert: w})
		}
		own := map[string]bool{}
		for _, name := range p.quickLabels(t) {
			own[name] = true
			items = append(items, Item{Label: name, Detail: p.env.TF("lang_detail_label", nil), Insert: name})
		}
		items = appendExtra(items, p.env, own)
	} else if t.Len() <= MaxLiveChars/4 && p.analyse(t) {
		for _, v := range p.vars {
			items = append(items, Item{Label: v, Detail: p.env.TF("lang_detail_variable", nil), Insert: v})
		}
	}
	return Completion{Anchor: off - (len(before) - k), Items: items, Keep: "$#("}, true
}

func (p *basicProv) controlItems() []Item {
	var withHelp, without []Item
	for _, c := range basic.ControlCodes() {
		if n, ok := basic.ControlName(c.Code); !ok || n != c.Name {
			continue // the canonical name of each code
		}
		help := p.ctlHelp(c.Code)
		it := Item{Label: c.Name, Detail: strings.TrimSpace("$" + hex2(int(c.Code)) + " " + help), Insert: c.Name + "}"}
		if help != "" {
			withHelp = append(withHelp, it)
		} else {
			without = append(without, it)
		}
	}
	return append(withHelp, without...)
}

// lineNumberItems lists the line numbers of the program when the text before
// the number being typed ends in GOTO, GOSUB, THEN, RUN or LIST.
func (p *basicProv) lineNumberItems(t Text, head []byte) []Item {
	if p.sbas || t.Len() > MaxLiveChars/4 || !p.analyse(t) {
		return nil
	}
	h := strings.ToLower(strings.TrimRight(string(head), " "))
	ok := false
	for _, kw := range []string{"goto", "gosub", "then", "run", "list", "to", ","} {
		if strings.HasSuffix(h, kw) {
			ok = kw != "to" && kw != "," || strings.Contains(h, "goto") || strings.Contains(h, "gosub")
			break
		}
	}
	if !ok {
		return nil
	}
	items := make([]Item, 0, len(p.prog.Lines))
	for _, l := range p.prog.Lines {
		if len(items) >= 2000 {
			break
		}
		n := strconv.Itoa(l.Number)
		items = append(items, Item{Label: n, Detail: l.Text, Insert: n})
	}
	return items
}

// quickLabels finds the labels and subs of a structured file by a plain
// scan, as typing must not wait for a compile.
func (p *basicProv) quickLabels(t Text) []string {
	if t.Len() > MaxLiveChars/4 {
		return nil
	}
	var names []string
	seen := map[string]bool{}
	for ln := 0; ln < t.Lines() && len(names) < 2000; ln++ {
		b := t.Line(ln, nil)
		if len(b) > MaxLineChars {
			continue
		}
		s := strings.TrimLeft(string(b), " \t")
		i := 0
		for i < len(s) && (s[i] == '_' || s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z' || i > 0 && s[i] >= '0' && s[i] <= '9') {
			i++
		}
		var name string
		switch {
		case i > 0 && i < len(s) && s[i] == ':':
			name = strings.ToLower(s[:i])
		case (strings.EqualFold(s[:i], "sub") || strings.EqualFold(s[:i], "proc") || strings.EqualFold(s[:i], "function")) && len(s) > i+1:
			rest := strings.TrimLeft(s[i:], " \t")
			j := 0
			for j < len(rest) && (rest[j] == '_' || rest[j] >= 'a' && rest[j] <= 'z' || rest[j] >= 'A' && rest[j] <= 'Z' || j > 0 && rest[j] >= '0' && rest[j] <= '9') {
				j++
			}
			if j > 0 && j < len(rest) && rest[j] == '$' && strings.EqualFold(s[:i], "function") {
				j++
			}
			name = strings.ToLower(rest[:j])
		}
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// ---- go to ----

func (p *basicProv) Definition(t Text, off int) (Location, Reason) {
	if t.Len() > MaxLiveChars {
		return Location{}, ReasonTooBig
	}
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return Location{}, ReasonLongLine
	}
	if !p.analyse(t) {
		return Location{}, ReasonTooBig
	}
	var found int
	if p.sbas {
		var name string
		for _, tk := range sbasic.ScanLineDialect(string(text), p.dialectOf(t)) {
			if tk.Kind == sbasic.TokName && tk.Col <= col && col <= tk.End {
				name = tk.Text
				break
			}
		}
		pos, ok := p.res.LabelPos[name]
		if !ok {
			s, isSub := p.res.Subs[name]
			if !isSub {
				return Location{}, ReasonNoTarget
			}
			pos = s.Pos
		}
		found = pos.Line - 1
	} else {
		l := basic.CrunchDialect(text, p.dialectOf(t))
		tg, ok := l.TargetAt(col, true)
		if !ok {
			return Location{}, ReasonNoTarget
		}
		src, ok := p.prog.Numbered[tg.Number]
		if !ok {
			return Location{}, ReasonNoTarget
		}
		found = src
	}
	// The analysis may be older than the text it was made of.
	if found < 0 || found >= t.Lines() {
		return Location{}, ReasonNoTarget
	}
	return Location{Line: found}, ReasonNone
}

func (p *basicProv) References(t Text, off int) ([]Ref, string, Reason) {
	if t.Len() > MaxLiveChars {
		return nil, "", ReasonTooBig
	}
	text, line, col, _, ok := lineAt(t, off)
	if !ok {
		return nil, "", ReasonLongLine
	}
	if !p.analyse(t) {
		return nil, "", ReasonTooBig
	}
	var refs []Ref
	what := ""
	if p.sbas {
		name := ""
		for _, tk := range sbasic.ScanLineDialect(string(text), p.dialectOf(t)) {
			if tk.Kind == sbasic.TokName && tk.Col <= col && col <= tk.End {
				name = tk.Text
				break
			}
		}
		if _, ok := p.res.Labels[name]; !ok {
			name = ""
			for n, pos := range p.res.LabelPos {
				if pos.Line-1 == line && (len(p.res.Files) == 0 || pos.File == p.res.Files[0]) {
					name = n
					break
				}
			}
		}
		if name == "" {
			return nil, "", ReasonNoTarget
		}
		what = name
		for _, r := range p.res.Refs {
			if r.Label == name && r.Line-1 < t.Lines() && (len(p.res.Files) == 0 || r.File == p.res.Files[0]) {
				refs = append(refs, Ref{Line: r.Line - 1, Col: max(r.Col-1, 0), Text: lineText(t, r.Line-1)})
			}
		}
	} else {
		l := basic.CrunchDialect(text, p.dialectOf(t))
		number := l.Number
		if tg, ok := l.TargetAt(col, true); ok {
			number = tg.Number
		} else if !l.HasNumber {
			return nil, "", ReasonNoTarget
		}
		what = p.env.TF("lang_what_line", map[string]any{"N": number})
		for _, u := range p.prog.Uses[number] {
			if u.Line < t.Lines() {
				refs = append(refs, Ref{Line: u.Line, Col: u.Target.Start, Text: lineText(t, u.Line)})
			}
		}
	}
	if len(refs) == 0 {
		return nil, what, ReasonNoUses
	}
	return refs, what, ReasonNone
}

// d2 spells the token of a dialect word for the completion list.
func d2(sub byte) string { return "$64 " + hex2(int(sub)) }

// machineHelp is the help text of a word of BASIC 3.5 or 7.0: the page of
// the F1 reference for a word of the machine, the text of BASIC V2 for the
// others.
func (p *basicProv) machineHelp(d *basic.Dialect, word string) string {
	lang := "en"
	if p.env.Lang != nil {
		lang = p.env.Lang()
	}
	if h := helpref.Summary(lang, d, word); h != "" {
		return h
	}
	return p.v2Help(word)
}

// wordHelp is the help text of a word of a dialect, in the window's
// language; "" when there is none.
func (p *basicProv) wordHelp(word string) string {
	id := "basic_kw_" + strings.NewReplacer(" ", "_", "(", "_paren", "!", "_bang").Replace(word)
	h := p.env.TF(id, nil)
	if h == id { // no message
		return ""
	}
	return h
}

// v2Help is the help text of a BASIC V2 keyword, in the window's language;
// "" when there is none.
func (p *basicProv) v2Help(word string) string {
	slug := map[string]string{"+": "plus", "-": "minus", "*": "star", "/": "slash", "^": "caret", ">": "gt", "=": "eq", "<": "lt"}[word]
	if slug == "" {
		slug = strings.NewReplacer("#", "_hash", "$", "_dollar", "(", "_paren").Replace(word)
	}
	id := "basic_v2_" + slug
	h := p.env.TF(id, nil)
	if h == id {
		return ""
	}
	return h
}

// ctlHelp is the help text of a control code ("clear screen"), in the
// window's language; "" when the code has none.
func (p *basicProv) ctlHelp(code byte) string {
	if basic.ControlHelp(code) == "" {
		return ""
	}
	id := strings.ToLower("basic_ctl_" + hex2(int(code)))
	h := p.env.TF(id, nil)
	if h == id {
		return ""
	}
	return h
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
