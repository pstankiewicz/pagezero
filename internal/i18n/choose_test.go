package i18n

import (
	"strings"
	"testing"
)

func TestPickPrecedence(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	sys := func() string { return "de-DE" }
	cases := []struct {
		name          string
		flag, setting string
		env           map[string]string
		want          string
	}{
		{"flag wins", "pl", "en", map[string]string{"LANG": "de_DE.UTF-8"}, "pl"},
		{"setting over env and system", "", "pl", map[string]string{"LANG": "en_US.UTF-8"}, "pl"},
		{"env over system", "", "", map[string]string{"LANG": "pl_PL.UTF-8"}, "pl-PL"},
		{"system last", "", "", nil, "de-DE"},
		{"bad flag falls through", "p l!", "pl", nil, "pl"},
		{"too long setting ignored", "", strings.Repeat("a", 40), nil, "de-DE"},
	}
	for _, c := range cases {
		if got := pick(c.flag, c.setting, env(c.env), sys); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	hostile := func() string { return "pl\x00;rm" }
	if got := pick("", "", env(nil), hostile); got != "" {
		t.Errorf("hostile system value accepted: %q", got)
	}
}

func TestChooseSettingBeatsSystem(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")
	if got := Choose("", "pl"); got != "pl" {
		t.Errorf("Choose = %q, want pl", got)
	}
	if got := Choose("en", "pl"); got != "en" {
		t.Errorf("Choose = %q, want en", got)
	}
}
