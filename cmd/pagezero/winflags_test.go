package main

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/cli"
)

// The window-mode help and flag errors are in one language, never a mix.
func TestWindowHelpAndErrorsFollowOneLanguage(t *testing.T) {
	t.Cleanup(func() { cli.SetLang("") })
	enWords := []string{"usage:", "exit after", "print the version", "UI language", "the flag", "does not fit", "unknown flag", "commands (no window", " value\n"}
	plWords := []string{"użycie:", "kończy po", "wypisuje wersję", "język interfejsu", "wymaga wartości", "nie pasuje", "nieznana flaga", "polecenia (okno", " wartość\n"}
	for _, lang := range []string{"en", "pl"} {
		t.Setenv("LC_ALL", "en_US.UTF-8")
		cli.SetLang("")
		pinLang([]string{"-lang=" + lang})
		mine, other := enWords, plWords
		if lang == "pl" {
			mine, other = plWords, enWords
		}
		var b bytes.Buffer
		w := newWindowFlags(&b)
		w.usage(&b)
		help := b.String()
		for _, k := range []string{mine[0], mine[1], mine[2], mine[3], mine[7], mine[8]} {
			if !strings.Contains(help, k) {
				t.Errorf("%s help lacks %q:\n%s", lang, k, help)
			}
		}
		var msgs []string
		for _, args := range [][]string{{"-bogus"}, {"-lang"}, {"-bench-keys=abc"}, {"-version=maybe"}} {
			_, err := newWindowFlags(&b).parse(args)
			if err == nil {
				t.Fatalf("%v: no error", args)
			}
			msgs = append(msgs, err.Error())
		}
		all := help + strings.Join(msgs, "\n")
		for _, k := range other {
			if strings.Contains(all, k) {
				t.Errorf("%s: foreign %q in\n%s", lang, k, all)
			}
		}
		if !strings.Contains(msgs[0], mine[6]) || !strings.Contains(msgs[1], mine[4]) || !strings.Contains(msgs[2], mine[5]) ||
			!strings.Contains(msgs[2], `"abc"`) || !strings.Contains(msgs[2], `"-bench-keys"`) || !strings.Contains(msgs[3], `"maybe"`) {
			t.Errorf("%s messages:\n%s", lang, strings.Join(msgs, "\n"))
		}
	}
}
