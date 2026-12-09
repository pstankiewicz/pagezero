package langedit

// durexForth: hover (the stack effect of a word of the system, the stack
// comment of a word of the file), completion (the words of the system and
// the words the file and the project define) and go to definition.

import (
	"sort"
	"strings"

	"pagezero/internal/lang/forth"
)

type forthProv struct{ env Env }

func newForth(env Env) *forthProv { return &forthProv{env: env} }

// forthWordAt returns the whitespace-delimited word around offset.
func forthWordAt(text []byte, col int) (start, end int) {
	if col > len(text) {
		return 0, 0
	}
	start, end = col, col
	for start > 0 && text[start-1] > ' ' {
		start--
	}
	for end < len(text) && text[end] > ' ' {
		end++
	}
	return start, end
}

func (p *forthProv) Hover(t Text, off int) (Hover, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Hover{}, false
	}
	s, e := forthWordAt(text, col)
	if s == e {
		return Hover{}, false
	}
	word := strings.ToLower(string(text[s:e]))
	if w, ok := forth.Lookup(word); ok {
		md := "**" + w.Name + "**"
		if w.Effect != "" {
			md += " `( " + w.Effect + " )`"
		}
		if w.Module != "" {
			md += "\n\nmodule `" + w.Module + "` (include " + w.Module + ")"
		}
		return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
	}
	if t.Len() > MaxLiveChars {
		return Hover{}, false
	}
	defs, _ := forth.Definitions(t.Bytes())
	for _, d := range defs {
		if strings.EqualFold(d.Name, word) {
			md := "**" + d.Name + "**"
			if d.Detail != "" {
				md += " `" + d.Detail + "`"
			}
			return Hover{Start: ls + s, End: ls + e, Markdown: md}, true
		}
	}
	return Hover{}, false
}

func (p *forthProv) Complete(t Text, off int) (Completion, bool) {
	text, _, col, ls, ok := lineAt(t, off)
	if !ok {
		return Completion{}, false
	}
	s := col
	for s > 0 && text[s-1] > ' ' {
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
		defs, _ := forth.Definitions(t.Bytes())
		for _, d := range defs {
			add(Item{Label: d.Name, Detail: strings.TrimSpace("word " + d.Detail), Insert: d.Name})
		}
	}
	for _, w := range forth.All() {
		d := w.Group
		if w.Effect != "" {
			d = "( " + w.Effect + " )"
		}
		if w.Module != "" {
			d += " [include " + w.Module + "]"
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
	return Completion{Anchor: ls + s, Items: items, Keep: "!@#$%&'()*+,-./:;<=>?[]\\^_|~\"0123456789"}, true
}

// appendExtraItems adds the project's symbols the file does not have.
func appendExtraItems(items []Item, env Env, seen map[string]bool) []Item {
	if env.Extra == nil {
		return items
	}
	for _, it := range env.Extra() {
		k := strings.ToLower(it.Label)
		if !seen[k] {
			seen[k] = true
			items = append(items, it)
		}
	}
	return items
}

func (p *forthProv) Definition(t Text, off int) (Location, Reason) {
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return Location{}, ReasonLongLine
	}
	if t.Len() > MaxLiveChars {
		return Location{}, ReasonTooBig
	}
	s, e := forthWordAt(text, col)
	if s == e {
		return Location{}, ReasonNoTarget
	}
	word := strings.ToLower(string(text[s:e]))
	defs, _ := forth.Definitions(t.Bytes())
	for i := len(defs) - 1; i >= 0; i-- { // the latest definition is the one in force
		if strings.EqualFold(defs[i].Name, word) {
			return Location{Line: defs[i].Line, Col: defs[i].Col}, ReasonNone
		}
	}
	return Location{}, ReasonNoTarget
}

func (p *forthProv) References(t Text, off int) ([]Ref, string, Reason) {
	text, _, col, _, ok := lineAt(t, off)
	if !ok {
		return nil, "", ReasonLongLine
	}
	if t.Len() > MaxLiveChars {
		return nil, "", ReasonTooBig
	}
	s, e := forthWordAt(text, col)
	if s == e {
		return nil, "", ReasonNoTarget
	}
	word := strings.ToLower(string(text[s:e]))
	var refs []Ref
	forth.Scan(t.Bytes(), func(ln int, line []byte, toks []forth.Token) {
		for _, tk := range toks {
			if (tk.Kind == forth.KWord || tk.Kind == forth.KName) && strings.EqualFold(string(line[tk.Start:tk.End]), word) && len(refs) < 500 {
				refs = append(refs, Ref{Line: ln, Col: tk.Start, Text: strings.TrimSpace(string(line))})
			}
		}
	})
	if len(refs) == 0 {
		return nil, word, ReasonNoUses
	}
	return refs, word, ReasonNone
}
