package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

// TestBuildDiagnosticsAreTranslated runs real BASIC and structured BASIC
// sources that give problems and checks that every one of them has a key that
// reads in Polish and in English with its values filled in.
func TestBuildDiagnosticsAreTranslated(t *testing.T) {
	type diag struct {
		key, msg string
		args     []string
	}
	var all []diag
	src := "10 goto 99\n10 print \"{bogus}\"\n5 print \"{\n70000 print\nfortune=1\nPRINT\n"
	bd := tokDiags(src)
	for _, d := range append(bd, basic.Lint([]byte(src))...) {
		all = append(all, diag{d.Key, d.Message, d.Args})
	}
	ss := "x = 1\ngoto nowhere\nif x then\nelse\nelse\nend sub\nconst a\ncall foo(1)\ninclude \"a\nwhile\n"
	_, sd := sbasic.Compile([]byte(ss), sbasic.Options{Path: "main.sbas"})
	for _, d := range sd {
		all = append(all, diag{d.Key, d.Message, d.Args})
	}
	if len(all) < 8 {
		t.Fatalf("only %d diagnostics: the sources do not give enough problems", len(all))
	}
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, d := range all {
			if d.key == "" {
				t.Errorf("%s: no key for %q", tag, d.msg)
				continue
			}
			got, ok := s.diagMessage(d.key, d.args)
			if !ok || got == d.key || strings.Contains(got, "{{") || strings.Contains(got, "<no value>") {
				t.Errorf("%s: %s gives %q", tag, d.key, got)
			}
			if tag == "en" && got != d.msg {
				t.Errorf("en: %s: %q differs from the fallback %q", d.key, got, d.msg)
			}
		}
	}
}

// TestEveryStructuredMessageIsTranslated checks every message key of the
// structured BASIC compiler, with placeholder arguments, in both languages.
func TestEveryStructuredMessageIsTranslated(t *testing.T) {
	args := []string{"A1", "A2", "A3", "A4", "A5"}
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, key := range sbasic.MessageKeys() {
			got, ok := s.diagMessage(key, args)
			if !ok || got == key || strings.Contains(got, "{{") || strings.Contains(got, "<no value>") {
				t.Errorf("%s: %s gives %q", tag, key, got)
			}
		}
	}
}

func tokDiags(src string) []basic.Diagnostic {
	_, _, d := basic.Tokenize([]byte(src), basic.Options{LoadAddress: 0x801})
	return d
}

// The counts of the loop-jump messages take the Polish plural forms: 202 to
// 204 lines are "linie", 205 are "linii".
func TestLoopJumpMessagePolishPlural(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	for _, tc := range []struct{ lines, want string }{
		{"202", "przez 202 linie,"}, {"204", "przez 204 linie,"}, {"205", "przez 205 linii,"},
		{"222", "przez 222 linie,"}, {"300", "przez 300 linii,"},
	} {
		for _, key := range []string{"sb_loop_jump", "sb_loop_jump_subs"} {
			got, ok := s.diagMessage(key, []string{"DO", "3010", tc.lines, "11110", "150"})
			if !ok || !strings.Contains(got, tc.want) || !strings.Contains(got, "około 11110 cykli") {
				t.Errorf("%s %s: %q", key, tc.lines, got)
			}
		}
	}
}
