package main

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/cli"
)

// Every error path of mcp, lsp and dap is in one language, never a mix.
func TestServerUsageErrorsFollowOneLanguage(t *testing.T) {
	t.Cleanup(func() { cli.SetLang("") })
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	empty := t.TempDir()
	missing := filepath.Join(t.TempDir(), "nonexist")
	enWords := []string{"unknown flag", "more than one", "does not exist", "there is no", "not supported", "Give the", "usage:"}
	plWords := []string{"nieznana flaga", "więcej niż", "nie istnieje", "nie ma pliku", "nie jest obsługiwane", "Podaj", "użycie:"}
	for _, lang := range []string{"en", "pl"} {
		cli.SetLang(lang)
		mine, other := enWords, plWords
		if lang == "pl" {
			mine, other = plWords, enWords
		}
		for _, sub := range []string{"mcp", "lsp", "dap"} {
			cases := map[string][]string{
				"unknown flag": {"-bogus"},
				"two folders":  {"a", "b"},
			}
			want := map[string]string{"unknown flag": mine[0], "two folders": mine[1]}
			if sub != "lsp" {
				cases["missing folder"] = []string{missing}
				cases["no toml"] = []string{empty}
				want["missing folder"] = mine[2]
				want["no toml"] = mine[3]
			} else {
				cases["transport"] = []string{"--socket=1"}
				want["transport"] = mine[4]
			}
			for name, args := range cases {
				var out, errOut strings.Builder
				code := runCommand(append([]string{sub}, args...), strings.NewReader(""), &out, &errOut, "t")
				got := errOut.String()
				if code != cli.ExitUsage || !strings.Contains(got, want[name]) {
					t.Errorf("%s %s %s: code %d, lacks %q in %q", lang, sub, name, code, want[name], got)
				}
				for _, k := range other {
					if strings.Contains(got, k) {
						t.Errorf("%s %s %s: foreign %q in %q", lang, sub, name, k, got)
					}
				}
				if out.Len() != 0 {
					t.Errorf("%s %s %s: output %q", lang, sub, name, out.String())
				}
			}
		}
	}
}
