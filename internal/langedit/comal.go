package langedit

// COMAL 80: hover (what a word is, the parameters of a procedure of the
// file), completion (the words of the language and the procedures and
// functions of the file and the project) and go to definition.

import (
	"sort"
	"strings"

	"pagezero/internal/lang/comal"
)

type comalProv struct{ env Env }

func newComal(env Env) *comalProv { return &comalProv{env: env} }

func comalNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '\'' || c == '$'
}

// comalWordAt returns the name around a column.
func comalWordAt(text []byte, col int) (start, end int) {
	if col > len(text) {
		return 0, 0
	}
	start, end = col, col
	for start > 0 && comalNameChar(text[start-1]) {
		start--
	}
	for end < len(text) && comalNameChar(text[end]) {
		end++
	}
	return start, end
}

func (p *comalProv) Hover(t Text, off int) (Hover, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Hover{}, false
	}
	s, e := comalWordAt(text, col)
	if s == e {
		return Hover{}, false
	}
	word := strings.ToLower(string(text[s:e]))
	if w, ok := comal.Lookup(word); ok {
		md := "**" + strings.ToUpper(w.Name) + "** " + w.Group
		if w.Package != "" {
			md += "\n\n`USE " + strings.ReplaceAll(w.Package, " or ", "` or `USE ") + "`"
		}
		return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
	}
	if t.Len() > MaxLiveChars {
		return Hover{}, false
	}
	for _, d := range comal.Definitions(t.Bytes()) {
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

func (p *comalProv) Complete(t Text, off int) (Completion, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Completion{}, false
	}
	s := col
	for s > 0 && comalNameChar(text[s-1]) {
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
		for _, d := range comal.Definitions(t.Bytes()) {
			add(Item{Label: d.Name, Detail: strings.TrimSpace(d.Kind + " " + d.Detail), Insert: d.Name})
		}
	}
	for _, w := range comal.All() {
		d := w.Group
		if w.Package != "" {
			d += " [USE " + w.Package + "]"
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
	return Completion{Anchor: ls + s, Items: items, Keep: "'$"}, true
}

func (p *comalProv) Definition(t Text, off int) (Location, Reason) {
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return Location{}, ReasonLongLine
	}
	if t.Len() > MaxLiveChars {
		return Location{}, ReasonTooBig
	}
	s, e := comalWordAt(text, col)
	if s == e {
		return Location{}, ReasonNoTarget
	}
	word := string(text[s:e])
	defs := comal.Definitions(t.Bytes())
	for i := len(defs) - 1; i >= 0; i-- {
		if strings.EqualFold(defs[i].Name, word) {
			return Location{Line: defs[i].Line, Col: defs[i].Col}, ReasonNone
		}
	}
	return Location{}, ReasonNoTarget
}

func (p *comalProv) References(Text, int) ([]Ref, string, Reason) {
	return nil, "", ReasonNoTarget
}
