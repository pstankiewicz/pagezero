package i18n

import (
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"golang.org/x/text/language"
)

func TestExpandPluralsEdgeCases(t *testing.T) {
	en := language.English
	data := map[string]any{"N": 2, "One": 1}
	cases := []struct{ in, want string }{
		{"[[N:a|b]]", "b"},
		{"[[One:a|b]]", "a"},
		{"[[tiles]] and [[N:a|b]]", "[[tiles]] and b"},
		{"[[ and [[N:a|b]]", "[[ and b"},
		{"[[N:a|b", "[[N:a|b"},
		{"[[:a|b]] [[N:a|b]]", "[[:a|b]] b"},
		{"[[bad key:a|b]] [[N:a|b]]", "[[bad key:a|b]] b"},
	}
	for _, c := range cases {
		if got := expandPlurals(c.in, data, en); got != c.want {
			t.Errorf("expandPlurals(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := expandPlurals("[[N:x|y|z]]", map[string]any{"N": 3}, language.Polish); got != "y" {
		t.Errorf("pl 3 = %q", got)
	}
}

// A value that holds the plural syntax is printed as it is.
func TestTFValueWithPluralSyntaxIsKept(t *testing.T) {
	l, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	got := l.TF("rename_done", map[string]any{"Old": "[[Count:a|b]]", "New": "x", "Count": 2, "Files": 1})
	if !strings.Contains(got, "[[Count:a|b]]") || !strings.Contains(got, "2 uses in 1 file") {
		t.Errorf("got %q", got)
	}
}

// Every [[Key:forms]] has 2 forms in English and 3 in Polish, a plain
// identifier key, and the keys in pl that en has too.
func TestPluralGroupsConsistent(t *testing.T) {
	load := func(f string) map[string]string {
		m := map[string]string{}
		if _, err := toml.DecodeFile("locales/"+f, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	en, pl := load("en.toml"), load("pl.toml")
	groups := func(t *testing.T, id, s string, want int) []string {
		var keys []string
		for {
			i := strings.Index(s, "[[")
			if i < 0 {
				return keys
			}
			j := strings.Index(s[i:], "]]")
			if j < 0 {
				t.Errorf("%s: unclosed [[ in %q", id, s)
				return keys
			}
			body := s[i+2 : i+j]
			s = s[i+j+2:]
			k, forms, ok := strings.Cut(body, ":")
			if !ok {
				continue // literal text such as "[[tiles]]"
			}
			if !isPluralKey(k) {
				t.Errorf("%s: bad plural key in [[%s]]", id, body)
				continue
			}
			if n := strings.Count(forms, "|") + 1; n != want {
				t.Errorf("%s: [[%s]] has %d forms, want %d", id, k, n, want)
			}
			keys = append(keys, k)
		}
	}
	seen := 0
	for id, s := range en {
		ke := groups(t, id, s, 2)
		seen += len(ke)
		p, ok := pl[id]
		if !ok {
			continue
		}
		kp := groups(t, id, p, 3)
		set := map[string]bool{}
		for _, k := range ke {
			set[k] = true
		}
		for _, k := range kp {
			if !set[k] {
				t.Errorf("%s: key %s in pl but not in en", id, k)
			}
		}
	}
	if seen < 30 {
		t.Errorf("only %d plural groups found", seen)
	}
	for id, s := range pl {
		if _, ok := en[id]; !ok && strings.Contains(s, "[[") {
			t.Errorf("%s: plural group in pl only", id)
		}
	}
}

// Repeated calls of a plural message parse no new template: the cache holds
// one entry per expansion, and the allocations per call stay small.
func TestTFPluralTemplateCached(t *testing.T) {
	l, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"Old": "a", "New": "b", "Count": 2, "Files": 1}
	l.TF("rename_done", data)
	if n := len(l.plTpl); n != 1 {
		t.Fatalf("cache has %d entries, want 1", n)
	}
	plain := map[string]any{"Old": "a", "New": "b"}
	l.TF("rename_confirm_title", plain)
	allocs := testing.AllocsPerRun(200, func() { l.TF("rename_done", data) })
	if len(l.plTpl) != 1 {
		t.Errorf("cache grew to %d entries", len(l.plTpl))
	}
	// A parse of this template costs well over 100 allocations.
	if allocs > 40 {
		t.Errorf("%v allocations per plural TF call", allocs)
	}
	for i := 0; i < 3*maxPluralTemplates; i++ {
		l.TF("rename_done", map[string]any{"Old": "a", "New": "b", "Count": 2, "Files": i % 2})
	}
	if len(l.plTpl) > maxPluralTemplates {
		t.Errorf("cache over its bound: %d", len(l.plTpl))
	}
}

func BenchmarkTFPlural(b *testing.B) {
	l, err := New("en")
	if err != nil {
		b.Fatal(err)
	}
	data := map[string]any{"Old": "a", "New": "b", "Count": 2, "Files": 1}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		l.TF("rename_done", data)
	}
}

// The Find in Files summary says "1 match in 1 file".
func TestFindFilesSummaryPlural(t *testing.T) {
	for tag, want := range map[string]string{"en": "1 match in 1 file", "pl": "1 trafienie w 1 pliku"} {
		l, err := New(tag)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.TF("findfiles_summary", map[string]any{"Matches": 1, "Files": 1}); got != want {
			t.Errorf("%s: %q, want %q", tag, got, want)
		}
	}
}
