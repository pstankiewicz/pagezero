package i18n

import (
	"sort"
	"strings"
)

// Reword turns a text that l made (a note, a status line, a dialog text)
// into the same message in the language of to. The message and its
// {{.Name}} values are found again from the text itself: a message without
// placeholders by equality, one with placeholders by matching its fixed
// parts. The values are reworded the same way when they are messages too
// (an error text made from other messages). A text that is not a message of
// l (output of a tool, a file name) comes back unchanged. The first call
// builds an index of the language's messages (reading English as well);
// nothing is kept for a Localizer that never rewords.
func (l *Localizer) Reword(text string, to *Localizer) string {
	if l == nil || to == nil || text == "" || l == to {
		return text
	}
	return l.reword(text, to, 0)
}

const maxRewordDepth = 3

// userValue are the placeholders that carry what the user typed or chose: a
// macro, snippet or bookmark name, a file or folder name. They are never
// reworded, even when the text equals a message ("One" is a macro name, not
// the word of the menu).
var userValue = map[string]bool{"Name": true, "Names": true, "File": true, "Files": true, "Path": true, "Dir": true}

func (l *Localizer) reword(text string, to *Localizer, depth int) string {
	ix := l.index()
	if id, ok := ix.plain[text]; ok {
		return to.T(id)
	}
	var best *template
	var bestArgs map[string]string
	for _, t := range ix.tpls {
		args, ok := t.match(text)
		if ok && (best == nil || t.fixed > best.fixed) {
			best, bestArgs = t, args
		}
	}
	if best == nil {
		return text
	}
	data := make(map[string]any, len(bestArgs))
	for k, v := range bestArgs {
		if depth < maxRewordDepth && !userValue[k] {
			v = l.reword(v, to, depth+1)
		}
		data[k] = v
	}
	return to.TF(best.id, data)
}

// rewordIndex is the messages of one language (the base language fills in
// what is missing) ready for matching.
type rewordIndex struct {
	plain map[string]string // text of a message without placeholders -> id
	tpls  []*template       // messages with {{.Name}} placeholders
}

type template struct {
	id    string
	lits  []string // fixed parts: len(names)+1
	names []string
	fixed int // total length of the fixed parts: the more, the more specific
}

func (l *Localizer) index() *rewordIndex {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rw != nil {
		return l.rw
	}
	// The base language fills in what is missing from the language in use.
	base := l.baseLocked()
	msgs := make(map[string]string, len(base))
	for id, s := range base {
		msgs[id] = s
	}
	for id, s := range l.msgs {
		msgs[id] = s
	}
	ids := make([]string, 0, len(msgs))
	for id := range msgs {
		ids = append(ids, id)
	}
	sort.Strings(ids) // the same answer on every run when texts repeat
	ix := &rewordIndex{plain: map[string]string{}}
	for _, id := range ids {
		s := msgs[id]
		if !strings.Contains(s, "{{") {
			if _, dup := ix.plain[s]; !dup {
				ix.plain[s] = id
			}
			continue
		}
		if t := parseTemplate(id, s); t != nil {
			ix.tpls = append(ix.tpls, t)
		}
	}
	l.rw = ix
	return ix
}

// parseTemplate splits a message at its {{.Name}} placeholders. A message
// with any other action, or with two placeholders side by side (the split
// would be a guess), or with no fixed text, gives nil.
func parseTemplate(id, s string) *template {
	t := &template{id: id}
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			t.lits = append(t.lits, s)
			break
		}
		j := strings.Index(s[i:], "}}")
		if j < 0 {
			return nil
		}
		name, ok := strings.CutPrefix(strings.TrimSpace(s[i+2:i+j]), ".")
		if !ok || name == "" || strings.ContainsFunc(name, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
		}) {
			return nil
		}
		t.lits = append(t.lits, s[:i])
		t.names = append(t.names, name)
		s = s[i+j+2:]
	}
	for i, lit := range t.lits {
		t.fixed += len(lit)
		if i > 0 && i < len(t.lits)-1 && lit == "" {
			return nil // two placeholders side by side
		}
	}
	if t.fixed < 3 {
		return nil
	}
	return t
}

// match reports whether text is the message with some values, and which.
func (t *template) match(text string) (map[string]string, bool) {
	if len(text) < t.fixed || !strings.HasPrefix(text, t.lits[0]) {
		return nil, false
	}
	rest := text[len(t.lits[0]):]
	args := make(map[string]string, len(t.names))
	for i, name := range t.names {
		lit := t.lits[i+1]
		if i == len(t.names)-1 {
			if !strings.HasSuffix(rest, lit) {
				return nil, false
			}
			args[name] = rest[:len(rest)-len(lit)]
			break
		}
		k := strings.Index(rest, lit)
		if k < 0 {
			return nil, false
		}
		args[name] = rest[:k]
		rest = rest[k+len(lit):]
	}
	return args, true
}
