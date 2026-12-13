package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// No message sends the user to "tools.X in the settings": the Tools window
// is the place, in both languages.
func TestMessagesPointToToolsWindow(t *testing.T) {
	re := regexp.MustCompile(`(?:tools|vice)\.[a-z0-9_]+ (?:in the settings|w ustawieniach)|Set tools\.|Ustaw tools\.`)
	for _, l := range []string{"en", "pl"} {
		b, err := os.ReadFile("../i18n/locales/" + l + ".toml")
		if err != nil {
			t.Fatal(err)
		}
		for i, ln := range strings.Split(string(b), "\n") {
			if re.MatchString(ln) {
				t.Errorf("%s.toml:%d still names a settings key: %s", l, i+1, ln)
			}
		}
	}
}

func TestMentionsTools(t *testing.T) {
	for _, l := range []string{"en", "pl"} {
		tr, err := i18n.New(l)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		if !s.mentionsTools(tr.T("status_git_no_git")) || !s.mentionsTools(tr.T("status_no_vice")) {
			t.Errorf("%s: messages do not name the Tools window", l)
		}
		if strings.HasPrefix(tr.T("status_no_vice"), "Set ") {
			t.Errorf("%s: VICE line leads with the key", l)
		}
	}
}
