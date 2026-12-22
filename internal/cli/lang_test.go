package cli

import (
	"os"
	"pagezero/internal/testenv"
	"strings"
	"testing"
)

// The texts must not depend on the language of the machine that runs the tests.
func TestMain(m *testing.M) {
	os.Setenv("LC_ALL", "en_US.UTF-8")
	testenv.Exit(m.Run())
}

// With no [ui] language the command line follows the system language, as the
// app does.
func TestLanguageFollowsSystemWhenNotSet(t *testing.T) {
	bad := mkProject(t, map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "* = $0801\n lda #$zz\n"})
	_, out := execBoth(t, Env{}, "build", bad)
	if !strings.Contains(out, "build failed") {
		t.Fatalf("English system:\n%s", out)
	}
	t.Setenv("LC_ALL", "pl_PL.UTF-8")
	_, out = execBoth(t, Env{}, "build", bad)
	if !strings.Contains(out, "budowanie nie powiodło się") {
		t.Fatalf("Polish system:\n%s", out)
	}
}

// One language per run: under Polish no English usage line, and the other
// way round.
func TestUsageTextsFollowOneLanguage(t *testing.T) {
	en := []string{"usage:", "commands (no window", "unknown flag", "Run \"pagezero help\"", "the target to use", "Exit codes"}
	pl := []string{"użycie:", "polecenia (okno", "nieznana flaga", "Lista poleceń", "cel do użycia", "Kody wyjścia"}
	cases := [][]string{
		{"build", "-h"}, {"test", "-h"}, {"run", "-h"}, {"help", "build"}, {"help", "test"}, {"help", "run"},
		{"help", "mcp"}, {"help", "lsp"}, {"help", "dap"}, {"help"}, {"help", "help"},
		{"build", "-bogus"}, {"test", "-bogus"}, {"run", "-bogus"}, {"frobnicate"}, {"help", "a", "b"},
	}
	for _, lang := range []string{"en_US.UTF-8", "pl_PL.UTF-8"} {
		t.Setenv("LC_ALL", lang)
		mine, other := en, pl
		if lang[:2] == "pl" {
			mine, other = pl, en
		}
		for _, args := range cases {
			code, out, errOut := exec(t, Env{}, args...)
			all := out + errOut
			if code != ExitOK && code != ExitUsage {
				t.Errorf("%s %v: code %d", lang, args, code)
			}
			for _, w := range other {
				if strings.Contains(all, w) {
					t.Errorf("%s %v: foreign text %q in\n%s", lang, args, w, all)
				}
			}
			if strings.Contains(all, "project-dir") && lang[:2] == "pl" {
				t.Errorf("%s %v: English project-dir in\n%s", lang, args, all)
			}
			_ = mine
		}
		_, out, _ := exec(t, Env{}, "help", "build")
		if !strings.Contains(out, mine[0]) || !strings.Contains(out, mine[4]) {
			t.Errorf("%s help build:\n%s", lang, out)
		}
		_, _, errOut := exec(t, Env{}, "build", "-bogus")
		if !strings.Contains(errOut, mine[2]) || !strings.Contains(errOut, mine[0]) || !strings.Contains(errOut, mine[4]) {
			t.Errorf("%s bad flag:\n%s", lang, errOut)
		}
	}
}

func TestHelpHelpIsTheGeneralHelp(t *testing.T) {
	code, out, errOut := exec(t, Env{}, "help", "help")
	_, want, _ := exec(t, Env{}, "help")
	if code != ExitOK || out != want || errOut != "" {
		t.Errorf("help help: %d %q %q", code, out, errOut)
	}
}
