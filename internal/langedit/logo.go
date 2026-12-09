package langedit

// C64 Logo: hover (a primitive and its inputs, a procedure of the file),
// completion (primitives, the procedures the file and the project define),
// go to definition and references. Words are compared without case.

import (
	"sort"
	"strings"

	"pagezero/internal/lang/logo"
)

type logoProv struct{ env Env }

func newLogo(env Env) *logoProv { return &logoProv{env: env} }

func logoDelim(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '[', ']', '(', ')', '"', ':', '+', '*', '/', '=', '<', '>', ';':
		return true
	}
	return false
}

// logoWordAt returns the word around col; a leading " or : is not part of it.
func logoWordAt(text []byte, col int) (start, end int) {
	if col > len(text) {
		return 0, 0
	}
	start, end = col, col
	for start > 0 && !logoDelim(text[start-1]) {
		start--
	}
	for end < len(text) && !logoDelim(text[end]) {
		end++
	}
	return start, end
}

func (p *logoProv) Hover(t Text, off int) (Hover, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Hover{}, false
	}
	s, e := logoWordAt(text, col)
	if s == e {
		return Hover{}, false
	}
	word := strings.ToLower(string(text[s:e]))
	if w, ok := logo.Lookup(word); ok {
		md := "**" + strings.ToUpper(w.Name) + "**"
		if w.Alias != "" {
			md += " (" + strings.ToUpper(w.Alias) + ")"
		}
		if w.Args != "" {
			md += " `" + w.Args + "`"
		}
		return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
	}
	if t.Len() > MaxLiveChars {
		return Hover{}, false
	}
	for _, d := range logo.Definitions(t.Bytes()) {
		if d.Kind == "proc" && strings.EqualFold(d.Name, word) {
			md := "**" + d.Name + "**"
			if d.Detail != "" {
				md += " `" + d.Detail + "`"
			}
			return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
		}
	}
	return Hover{}, false
}

func (p *logoProv) Complete(t Text, off int) (Completion, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Completion{}, false
	}
	s := col
	for s > 0 && !logoDelim(text[s-1]) {
		s--
	}
	prefix := strings.ToLower(string(text[s:col]))
	seen := map[string]bool{}
	var items []Item
	add := func(it Item) {
		k := strings.ToLower(it.Label)
		if seen[k] || !strings.HasPrefix(k, prefix) || k == prefix {
			return
		}
		seen[k] = true
		items = append(items, it)
	}
	if t.Len() <= MaxLiveChars {
		for _, d := range logo.Definitions(t.Bytes()) {
			if d.Kind == "proc" {
				add(Item{Label: d.Name, Detail: strings.TrimSpace("procedure " + d.Detail), Insert: d.Name})
			}
		}
	}
	for _, w := range logo.All() {
		d := w.Group
		if w.Args != "" {
			d += " " + w.Args
		}
		add(Item{Label: strings.ToUpper(w.Name), Detail: d, Insert: strings.ToUpper(w.Name)})
	}
	items = appendExtraItems(items, p.env, seen)
	sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Label) < strings.ToLower(items[j].Label) })
	if len(items) > 200 {
		items = items[:200]
	}
	if len(items) == 0 {
		return Completion{}, false
	}
	return Completion{Anchor: ls + s, Items: items, Keep: "?.0123456789"}, true
}

func (p *logoProv) Definition(t Text, off int) (Location, Reason) {
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return Location{}, ReasonLongLine
	}
	if t.Len() > MaxLiveChars {
		return Location{}, ReasonTooBig
	}
	s, e := logoWordAt(text, col)
	if s == e {
		return Location{}, ReasonNoTarget
	}
	word := string(text[s:e])
	defs := logo.Definitions(t.Bytes())
	for i := len(defs) - 1; i >= 0; i-- {
		if defs[i].Kind == "proc" && strings.EqualFold(defs[i].Name, word) {
			return Location{Line: defs[i].Line, Col: defs[i].Col}, ReasonNone
		}
	}
	return Location{}, ReasonNoTarget
}

func (p *logoProv) References(t Text, off int) ([]Ref, string, Reason) {
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return nil, "", ReasonLongLine
	}
	if t.Len() > MaxLiveChars {
		return nil, "", ReasonTooBig
	}
	s, e := logoWordAt(text, col)
	if s == e {
		return nil, "", ReasonNoTarget
	}
	word := strings.ToLower(string(text[s:e]))
	var refs []Ref
	logo.Scan(t.Bytes(), func(ln int, line []byte, toks []logo.Token) {
		for _, tk := range toks {
			if (tk.Kind == logo.KWord || tk.Kind == logo.KName) && strings.EqualFold(string(line[tk.Start:tk.End]), word) && len(refs) < 500 {
				refs = append(refs, Ref{Line: ln, Col: tk.Start, Text: strings.TrimSpace(string(line))})
			}
		}
	})
	if len(refs) == 0 {
		return nil, word, ReasonNoUses
	}
	return refs, word, ReasonNone
}
