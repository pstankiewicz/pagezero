package langedit

import (
	"strings"

	"pagezero/internal/lang/rascal"
)

// rascalProvider completes Turbo Rascal: reserved words, @directives after
// "@", the built-in methods and the symbols of the project. Hover,
// definition and references are not offered here (the symbol list of the
// window covers go to symbol).
type rascalProvider struct{ env Env }

func newRascal(env Env) Provider { return &rascalProvider{env: env} }

func (rascalProvider) Hover(Text, int) (Hover, bool) { return Hover{}, false }

func (rascalProvider) Definition(Text, int) (Location, Reason) { return Location{}, ReasonNoTarget }

func (rascalProvider) References(Text, int) ([]Ref, string, Reason) {
	return nil, "", ReasonNoTarget
}

func (p *rascalProvider) Complete(t Text, offset int) (Completion, bool) {
	text, _, col, start, ok := lineAt(t, offset)
	if !ok {
		return Completion{}, false
	}
	col = min(col, len(text))
	i := col
	for i > 0 && (text[i-1] == '_' || text[i-1] >= '0' && text[i-1] <= '9' || text[i-1] >= 'a' && text[i-1] <= 'z' || text[i-1] >= 'A' && text[i-1] <= 'Z') {
		i--
	}
	directive := i > 0 && text[i-1] == '@'
	if directive {
		i--
	}
	prefix := strings.ToLower(strings.TrimPrefix(string(text[i:col]), "@"))
	if prefix == "" {
		return Completion{}, false
	}
	has := func(label string) bool {
		return strings.HasPrefix(strings.ToLower(strings.TrimPrefix(label, "@")), prefix)
	}
	var items []Item
	if directive {
		for _, d := range rascal.Directives() {
			if has(d) {
				items = append(items, Item{Label: "@" + d, Detail: "directive", Insert: "@" + d})
			}
		}
	} else {
		own := map[string]bool{}
		for _, k := range rascal.Keywords() {
			if has(k) {
				items = append(items, Item{Label: k, Detail: "keyword", Insert: k})
				own[k] = true
			}
		}
		for _, b := range rascal.Builtins {
			if has(b.Name) {
				items = append(items, Item{Label: b.Name, Detail: b.Name + b.Sig, Insert: b.Name})
				own[b.Name] = true
			}
		}
		n := len(items)
		items = appendExtra(items, p.env, own)
		kept := items[:n]
		for _, it := range items[n:] {
			if has(it.Label) {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	if len(items) == 0 {
		return Completion{}, false
	}
	return Completion{Anchor: start + i, Items: items, Keep: "@"}, true
}
