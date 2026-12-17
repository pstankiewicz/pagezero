// Package i18n holds the UI translations of PageZero.
//
// English is the base language. Each language is one TOML file in
// locales/, embedded in the binary. Message IDs are never translated, so
// key bindings and config files work in every language.
//
// Only the language in use is read; English is read as well only when a
// message is missing from it. The files are flat tables of strings, read
// by a small scanner (messages.go) into one map per language, and go-i18n
// fills in the placeholders of a message the first time it is used. Going
// through go-i18n's own loader for every message at start-up cost about
// 5 MB of allocations per language before the first frame.
package i18n

import (
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	texttemplate "text/template"
	"unicode"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"

	"pagezero/internal/zdata"
)

// Base is the language every message must exist in.
var Base = language.English

//go:embed locales/en.toml.z
var enTOMLz []byte

//go:embed locales/pl.toml.z
var plTOMLz []byte

// locale is one embedded language file.
type locale struct {
	name string // file name without .toml, a BCP 47 tag
	z    []byte // the file, deflated (see zdata)
}

// text inflates the file. The result is not kept.
func (l locale) text() string { return zdata.String(l.z) }

// localeFiles lists the embedded languages. A test checks that it names
// every file in locales/.
var localeFiles = []locale{
	{"en", enTOMLz},
	{"pl", plTOMLz},
}

// Localizer translates message IDs for one language. It is safe for
// concurrent use.
type Localizer struct {
	tag  language.Tag
	msgs map[string]string // the language's messages

	mu     sync.Mutex
	base   map[string]string // English, read only when a message is missing
	bundle *goi18n.Bundle    // messages with placeholders, added on first use
	loc    *goi18n.Localizer
	rw     *rewordIndex // built by the first Reword

	tmu   sync.Mutex
	plTpl map[string]*texttemplate.Template // parsed plural expansions, by text
}

// localeTags returns the embedded languages, in the order of localeFiles.
func localeTags() ([]language.Tag, error) {
	tags := make([]language.Tag, 0, len(localeFiles))
	for _, f := range localeFiles {
		t, err := language.Parse(f.name)
		if err != nil {
			return nil, fmt.Errorf("i18n: locales/%s.toml: %w", f.name, err)
		}
		tags = append(tags, t)
	}
	return tags, nil
}

// readLocale parses the embedded file of language i of localeFiles.
func readLocale(i int) (map[string]string, error) {
	m, err := parseMessages(localeFiles[i].text())
	if err != nil {
		return nil, fmt.Errorf("i18n: locales/%s.toml: %w", localeFiles[i].name, err)
	}
	return m, nil
}

// New returns a Localizer for the best match of tag among the embedded
// languages. An empty or unknown tag gives English.
func New(tag string) (*Localizer, error) {
	tags, err := localeTags()
	if err != nil {
		return nil, err
	}
	want, err := language.Parse(tag)
	if err != nil {
		want = Base
	}
	_, idx, conf := language.NewMatcher(tags).Match(want)
	if conf == language.No {
		idx = baseIndex(tags)
	}
	if idx < 0 {
		return nil, fmt.Errorf("i18n: no file for the base language %v", Base)
	}
	msgs, err := readLocale(idx)
	if err != nil {
		return nil, err
	}
	l := &Localizer{tag: tags[idx], msgs: msgs}
	if l.tag == Base {
		l.base = msgs
	}
	return l, nil
}

// baseIndex returns the index of the base language in tags, or -1.
func baseIndex(tags []language.Tag) int {
	for i, t := range tags {
		if t == Base {
			return i
		}
	}
	return -1
}

// Language returns the language in use.
func (l *Localizer) Language() language.Tag { return l.tag }

// lookup returns the text of message id: from the language in use, else
// from English.
func (l *Localizer) lookup(id string) (string, bool) {
	if s, ok := l.msgs[id]; ok {
		return s, true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.baseLocked()[id]
	return s, ok
}

// baseLocked returns the English messages, reading them on first use. A
// file that does not parse gives no messages (a test checks every file).
func (l *Localizer) baseLocked() map[string]string {
	if l.base == nil {
		l.base = map[string]string{}
		tags, err := localeTags()
		if err != nil {
			return l.base
		}
		if i := baseIndex(tags); i >= 0 {
			if m, err := readLocale(i); err == nil {
				l.base = m
			}
		}
	}
	return l.base
}

// T returns the message for id. A message missing from the language in use
// falls back to English; only a message missing from English too gives the
// id itself, so a missing key is visible but never fatal.
func (l *Localizer) T(id string) string {
	s, ok := l.lookup(id)
	if !ok || s == "" {
		return id
	}
	if !strings.Contains(s, "{{") {
		return s // what go-i18n returns for a message without actions
	}
	return l.execute(id, s, nil)
}

// TF returns the message for id with {{.Name}} placeholders filled from
// data. A missing message falls back to English, like T; only a message
// missing from English too gives the id itself.
func (l *Localizer) TF(id string, data map[string]any) string {
	s, ok := l.lookup(id)
	if !ok || s == "" {
		return id
	}
	if !strings.Contains(s, "[[") {
		return l.execute(id, s, data)
	}
	// Plural forms are chosen in the template, before any value is put in,
	// so a value that holds "[[" is never rewritten.
	t := l.pluralTemplate(id, expandPlurals(s, data, l.tag))
	if t == nil {
		return id
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil || b.Len() == 0 {
		return id
	}
	return b.String()
}

// maxPluralTemplates bounds the cache of parsed plural expansions. There is
// one entry per message and plural form, so the real count is far lower.
const maxPluralTemplates = 1024

// pluralTemplate returns the parsed template for an expanded message text,
// parsing it only the first time. It returns nil when the text does not parse.
func (l *Localizer) pluralTemplate(id, text string) *texttemplate.Template {
	l.tmu.Lock()
	defer l.tmu.Unlock()
	if t, ok := l.plTpl[text]; ok {
		return t
	}
	t, err := texttemplate.New(id).Parse(text)
	if err != nil {
		t = nil
	}
	if l.plTpl == nil || len(l.plTpl) >= maxPluralTemplates {
		l.plTpl = map[string]*texttemplate.Template{}
	}
	l.plTpl[text] = t
	return t
}

// expandPlurals replaces each [[Key:one|other]] (English) or
// [[Key:one|few|many]] (Polish) in a message template with the form for the
// number data[Key] has, so one message can hold several counts: "{{.Files}}
// [[Files:file|files]]". A form that is missing falls back to the last one.
// A "[[" that does not start a well-formed group (no key, no colon, no
// closing "]]") stays as text and the scan goes on after it.
func expandPlurals(s string, data map[string]any, tag language.Tag) string {
	if !strings.Contains(s, "[[") {
		return s
	}
	pl := false
	if base, _ := tag.Base(); base.String() == "pl" {
		pl = true
	}
	var b strings.Builder
	for {
		i := strings.Index(s, "[[")
		if i < 0 {
			break
		}
		j := strings.Index(s[i+2:], "]]")
		if j < 0 {
			break
		}
		j += i + 2
		colon := strings.IndexByte(s[i+2:j], ':')
		if colon < 0 || colon == 0 || !isPluralKey(s[i+2:i+2+colon]) {
			b.WriteString(s[:i+2])
			s = s[i+2:]
			continue
		}
		colon += i + 2
		b.WriteString(s[:i])
		forms := strings.Split(s[colon+1:j], "|")
		n, _ := strconv.Atoi(fmt.Sprint(data[s[i+2:colon]]))
		idx := 2
		if pl {
			if n < 0 {
				n = -n
			}
			switch {
			case n == 1:
				idx = 0
			case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
				idx = 1
			}
		} else if n == 1 {
			idx = 0
		} else {
			idx = 1
		}
		b.WriteString(forms[min(idx, len(forms)-1)])
		s = s[j+2:]
	}
	b.WriteString(s)
	return b.String()
}

// isPluralKey says whether k is an identifier (letters, digits, "_").
func isPluralKey(k string) bool {
	for _, r := range k {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return k != ""
}

// execute fills in the message's placeholders with go-i18n. The message is
// added to go-i18n's bundle on first use, which keeps its parsed template.
func (l *Localizer) execute(id, text string, data map[string]any) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bundle == nil {
		l.bundle = goi18n.NewBundle(l.tag)
		l.loc = goi18n.NewLocalizer(l.bundle, l.tag.String())
	}
	cfg := &goi18n.LocalizeConfig{MessageID: id, TemplateData: data}
	s, err := l.loc.Localize(cfg)
	if nf := (*goi18n.MessageNotFoundErr)(nil); errors.As(err, &nf) {
		if err := l.bundle.AddMessages(l.tag, &goi18n.Message{ID: id, Other: text}); err != nil {
			return id
		}
		s, err = l.loc.Localize(cfg)
	}
	if err != nil || s == "" {
		return id
	}
	return s
}

// Languages returns the embedded languages.
func Languages() ([]language.Tag, error) {
	return localeTags()
}

// posixLocaleTag turns a POSIX locale such as "pl_PL.UTF-8" or
// "pl_PL@euro" into a BCP 47 tag ("pl-PL"). "C" and "POSIX" give "".
func posixLocaleTag(s string) string {
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	if s == "" || s == "C" || s == "POSIX" {
		return ""
	}
	return strings.ReplaceAll(s, "_", "-")
}
