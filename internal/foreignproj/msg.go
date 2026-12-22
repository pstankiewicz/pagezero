package foreignproj

import (
	"fmt"
	"strconv"

	"pagezero/internal/plural"
)

// Translator renders a message of the import report in the language of the
// user. It is satisfied by the i18n localizer; the package imports no UI.
// A nil Translator (the command line, tests) gives the English text that
// every note carries.
type Translator interface {
	TF(id string, data map[string]any) string
}

// Msg is one note of the report: the English text, and the locale key with
// the arguments that give the same text in another language. The arguments
// are named A, B, C ... in the locale message; an argument that is itself a
// Msg is rendered first.
type Msg struct {
	Key  string
	Args []any
	text string
}

// msg makes a note. format is the English text with the arguments in it.
func msg(key, format string, args ...any) Msg {
	return Msg{Key: key, Args: args, text: fmt.Sprintf(format, args...)}
}

// String is the English text.
func (m Msg) String() string { return m.text }

// Render gives the text in the language of tr, or English when tr is nil or
// does not know the key.
func (m Msg) Render(tr Translator) string {
	if tr == nil || m.Key == "" {
		return m.text
	}
	data := make(map[string]any, len(m.Args))
	for i, a := range m.Args {
		if sub, ok := a.(Msg); ok {
			a = sub.Render(tr)
		}
		data[string(rune('A'+i))] = a
	}
	if s := tr.TF(m.Key, data); s != "" && s != m.Key {
		return s
	}
	return m.text
}

// q quotes a name for a note, like %q.
func q(s string) string { return strconv.Quote(s) }

// say records a note of the result and returns its English text. The report
// finds the message again by that text.
func (r *Result) say(m Msg) string {
	if r.msgs == nil {
		r.msgs = map[string]Msg{}
	}
	r.msgs[m.text] = m
	return m.text
}

// line renders a recorded note; a text that has no message stays as it is.
func (r *Result) line(text string, tr Translator) string {
	if m, ok := r.msgs[text]; ok {
		return m.Render(tr)
	}
	return text
}

// count is a note that is a number and a noun; the locale message picks the
// plural form of the language.
func count(key string, n int, one, other string) Msg {
	return Msg{Key: key, Args: []any{n}, text: plural.Count(n, one, other)}
}
