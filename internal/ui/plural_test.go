package ui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"pagezero/internal/i18n"
	"pagezero/internal/routines"
)

// plForm is the Polish plural form written out independently of plCount:
// 0 for 1, 1 for 2-4 (not 12-14, also 22-24 ...), 2 for the rest.
func plForm(n int) int {
	last2, last := n%100, n%10
	switch {
	case n == 1:
		return 0
	case last >= 2 && last <= 4 && !(last2 >= 12 && last2 <= 14):
		return 1
	}
	return 2
}

func localeMap(t *testing.T, lang string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../i18n/locales/" + lang + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	if _, err := toml.Decode(string(raw), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Every plural key triple gives the right form for 1..135 in both languages.
func TestPluralKeysRenderTheRightForm(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		m := localeMap(t, lang)
		bases := 0
		for k := range m {
			base, ok := strings.CutSuffix(k, "_one")
			if !ok || m[base+"_few"] == "" || m[base+"_many"] == "" {
				continue
			}
			if !strings.Contains(m[k], "{{.N}}") {
				continue
			}
			if strings.Count(m[k], "{{.") != strings.Count(m[k], "{{.N}}") {
				continue // takes other values: pluralWith, see TestWarningMessagesPlural
			}
			bases++
			for n := 1; n <= 135; n++ {
				want := []string{m[base+"_one"], m[base+"_few"], m[base+"_many"]}[plForm(n)]
				want = strings.ReplaceAll(want, "{{.N}}", strconv.Itoa(n))
				if got := s.plural(base, n); got != want {
					t.Fatalf("%s %s n=%d: %q, want %q", lang, base, n, got, want)
				}
			}
		}
		if bases < 20 {
			t.Fatalf("%s: only %d plural keys found", lang, bases)
		}
	}
}

// Every cycle count of the Game Routines library has the right Polish noun
// (A13-P2: 22, 23, 32, 33, 34, 132 ... need "cykle").
func TestRoutineCycleCountsPolishPlural(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	seen := 0
	for _, r := range routines.All() {
		for _, f := range r.Funcs {
			for _, c := range f.Cycles {
				seen++
				got := s.plural("cycles", c.N)
				noun := []string{"cykl", "cykle", "cykli"}[plForm(c.N)]
				if got != fmt.Sprintf("%d %s", c.N, noun) {
					t.Errorf("%d: %q", c.N, got)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no cycle rows")
	}
	if got := s.plural("cycles", 33); got != "33 cykle" {
		t.Fatalf("33: %q", got)
	}
	if got := s.plural("blocks", 22); got != "22 bloki" {
		t.Fatalf("22: %q", got)
	}
}

// The Flow lane header says "263 linie" (NTSC) and "312 linii" (PAL).
func TestFlowLaneTitlePolishPlural(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	for n, want := range map[int]string{263: "263 linie", 312: "312 linii"} {
		got := s.tr.TF("flow_lane_title", map[string]any{"Timing": "PAL", "Lines": s.plural("flow_lane_lines", n)})
		if got != "PAL, "+want {
			t.Errorf("%d: %q", n, got)
		}
	}
}
