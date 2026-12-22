package langedit

// Pascal (Oxford Pascal and Pascal 64): hover (what a word is, the parameters
// of a procedure of the file), completion (the words of the language and the
// definitions of the file and the project) and go to definition.

import (
	"sort"
	"strings"

	"pagezero/internal/lang/pascal"
)

type pascalProv struct {
	env  Env
	ver  uint64
	have bool
	defs []pascal.Def
}

// definitions returns the definitions of the text, cached per version.
func (p *pascalProv) definitions(t Text) []pascal.Def {
	if p.have && p.ver == t.Version() {
		return p.defs
	}
	p.defs, p.ver, p.have = pascal.Definitions(t.Bytes()), t.Version(), true
	return p.defs
}

func newPascal(env Env) *pascalProv { return &pascalProv{env: env} }

func pascalNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// pascalWordAt returns the name around a column.
func pascalWordAt(text []byte, col int) (start, end int) {
	if col > len(text) {
		return 0, 0
	}
	start, end = col, col
	for start > 0 && pascalNameChar(text[start-1]) {
		start--
	}
	for end < len(text) && pascalNameChar(text[end]) {
		end++
	}
	return start, end
}

func (p *pascalProv) Hover(t Text, off int) (Hover, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Hover{}, false
	}
	s, e := pascalWordAt(text, col)
	if s == e {
		return Hover{}, false
	}
	word := strings.ToLower(string(text[s:e]))
	if w, ok := pascal.Lookup(word); ok {
		md := "**" + strings.ToUpper(w.Name) + "** " + w.Group
		switch {
		case w.Both:
			md += " (Oxford Pascal, Pascal 64)"
		case w.Dialect == pascal.Oxford:
			md += " (Oxford Pascal)"
		case w.Dialect == pascal.Pascal64:
			md += " (Pascal 64)"
		}
		return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
	}
	if t.Len() > MaxLiveChars {
		return Hover{}, false
	}
	for _, d := range p.definitions(t) {
		if strings.EqualFold(d.Name, word) {
			md := "**" + d.Name + "** " + d.Kind
			if d.Detail != "" {
				md += " `" + d.Detail + "`"
			}
			return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
		}
	}
	return Hover{}, false
}

func (p *pascalProv) Complete(t Text, off int) (Completion, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Completion{}, false
	}
	s := col
	for s > 0 && pascalNameChar(text[s-1]) {
		s--
	}
	prefix := strings.ToLower(string(text[s:col]))
	if prefix == "" {
		return Completion{}, false
	}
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
		for _, d := range p.definitions(t) {
			add(Item{Label: d.Name, Detail: strings.TrimSpace(d.Kind + " " + d.Detail), Insert: d.Name})
		}
	}
	for _, w := range pascal.All() {
		d := w.Group
		if w.Dialect != "" && !w.Both {
			d += " [" + w.Dialect + "]"
		}
		add(Item{Label: w.Name, Detail: d, Insert: w.Name})
	}
	items = appendExtraItems(items, p.env, seen)
	sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Label) < strings.ToLower(items[j].Label) })
	if len(items) > 200 {
		items = items[:200]
	}
	if len(items) == 0 {
		return Completion{}, false
	}
	return Completion{Anchor: ls + s, Items: items, Keep: "_"}, true
}

func (p *pascalProv) Definition(t Text, off int) (Location, Reason) {
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return Location{}, ReasonLongLine
	}
	if t.Len() > MaxLiveChars {
		return Location{}, ReasonTooBig
	}
	s, e := pascalWordAt(text, col)
	if s == e {
		return Location{}, ReasonNoTarget
	}
	word := string(text[s:e])
	defs := p.definitions(t)
	for i := len(defs) - 1; i >= 0; i-- {
		if strings.EqualFold(defs[i].Name, word) {
			return Location{Line: defs[i].Line, Col: defs[i].Col}, ReasonNone
		}
	}
	return Location{}, ReasonNoTarget
}

func (p *pascalProv) References(Text, int) ([]Ref, string, Reason) {
	return nil, "", ReasonNoTarget
}
