// Package i18n holds the UI translations of PageZero.
//
// English is the base language. Each language is one TOML file in
// locales/, embedded in the binary. Message IDs are never translated, so
// key bindings and config files work in every language.
package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/BurntSushi/toml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed locales/*.toml
var locales embed.FS

// Base is the language every message must exist in.
var Base = language.English

// Localizer translates message IDs for one language.
type Localizer struct {
	l   *goi18n.Localizer
	tag language.Tag
	rw  *rewordIndex // built by the first Reword
}

// localeTags lists the embedded languages by the names of their files
// ("locales/pl.toml" is Polish), without reading the files.
func localeTags() (map[language.Tag]string, []language.Tag, error) {
	files, err := fs.Glob(locales, "locales/*.toml")
	if err != nil {
		return nil, nil, err
	}
	byTag := map[language.Tag]string{}
	var tags []language.Tag
	for _, f := range files {
		name := strings.TrimSuffix(path.Base(f), ".toml")
		t, err := language.Parse(name)
		if err != nil {
			return nil, nil, fmt.Errorf("i18n: %s: %w", f, err)
		}
		byTag[t] = f
		tags = append(tags, t)
	}
	return byTag, tags, nil
}

// newBundle reads the base language and the given others. Reading a
// language parses its whole file, which costs memory, so New reads only the
// language in use (the base is the fallback for a missing message).
func newBundle(files ...string) (*goi18n.Bundle, error) {
	b := goi18n.NewBundle(Base)
	b.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	for _, f := range files {
		if _, err := b.LoadMessageFileFS(locales, f); err != nil {
			return nil, fmt.Errorf("i18n: %s: %w", f, err)
		}
	}
	return b, nil
}

// New returns a Localizer for the best match of tag among the embedded
// languages. An empty or unknown tag gives English.
func New(tag string) (*Localizer, error) {
	byTag, tags, err := localeTags()
	if err != nil {
		return nil, err
	}
	want, err := language.Parse(tag)
	if err != nil {
		want = Base
	}
	_, idx, conf := language.NewMatcher(tags).Match(want)
	chosen := Base
	if conf != language.No {
		chosen = tags[idx]
	}
	files := []string{byTag[Base]}
	if chosen != Base {
		files = append(files, byTag[chosen])
	}
	b, err := newBundle(files...)
	if err != nil {
		return nil, err
	}
	return &Localizer{l: goi18n.NewLocalizer(b, chosen.String()), tag: chosen}, nil
}

// Language returns the language in use.
func (l *Localizer) Language() language.Tag { return l.tag }

// T returns the message for id. A missing message gives the id itself, so
// a missing translation is visible but never fatal.
func (l *Localizer) T(id string) string {
	s, err := l.l.Localize(&goi18n.LocalizeConfig{MessageID: id})
	if err != nil || s == "" {
		return id
	}
	return s
}

// TF returns the message for id with {{.Name}} placeholders filled from
// data. A missing message gives the id itself.
func (l *Localizer) TF(id string, data map[string]any) string {
	s, err := l.l.Localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: data})
	if err != nil || s == "" {
		return id
	}
	return s
}

// Languages returns the embedded languages.
func Languages() ([]language.Tag, error) {
	_, tags, err := localeTags()
	return tags, err
}

// messageIDs returns the message IDs of one embedded locale file, e.g. "en".
func messageIDs(lang string) (map[string]bool, error) {
	data, err := locales.ReadFile(path.Join("locales", lang+".toml"))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := toml.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(m))
	for k := range m {
		ids[k] = true
	}
	return ids, nil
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
