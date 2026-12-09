package langedit

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/machine"
)

func colourEnv(t *testing.T, lang string) Env {
	t.Helper()
	l, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	return Env{Tr: l.TF}
}

// The hover of a number names the colour in the machine's own palette.
func TestColourHoverUsesTheMachinePalette(t *testing.T) {
	for _, c := range []struct {
		lang string
		m    machine.Profile
		v    int
		want string // "" = no colour line
		not  string
	}{
		{"en", machine.C64, 9, "As a colour: brown", ""},
		{"en", machine.C64, 16, "", "As a colour"},
		{"en", machine.VIC20, 9, "light orange", "brown"},
		{"en", machine.VIC20, 9, "8-15 are for the background", ""},
		{"en", machine.VIC20, 7, "As a colour: yellow", "8-15"},
		{"en", machine.VIC20, 15, "light yellow", ""},
		{"en", machine.VIC20, 16, "", "As a colour"},
		{"en", machine.Plus4, 0x1F, "light green, luminance 1", ""},
		{"en", machine.Plus4, 0x71, "white, luminance 7", ""},
		{"en", machine.Plus4, 9, "brown, luminance 0", ""},
		{"en", machine.Plus4, 10, "yellow-green", ""},
		{"en", machine.Plus4, 128, "", "As a colour"},
		{"en", machine.C128, 2, "As a colour: red", ""},
		{"pl", machine.VIC20, 9, "jasnopomarańczowy", "light"},
		{"pl", machine.Plus4, 0x1E, "jasność 1", "luminance"},
		{"pl", machine.Plus4, 14, "ciemnoniebieski", ""},
		{"pl", machine.C64, 2, "Jako kolor: czerwony", "red"},
	} {
		got := numberMarkdown(colourEnv(t, c.lang), c.m, "x", c.v)
		if c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s %s %d: want %q in\n%s", c.lang, c.m.ID, c.v, c.want, got)
		}
		if c.not != "" && strings.Contains(got, c.not) {
			t.Errorf("%s %s %d: %q in\n%s", c.lang, c.m.ID, c.v, c.not, got)
		}
	}
}

// Every palette name exists in both languages.
func TestColourKeysTranslated(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		env := colourEnv(t, lang)
		for n := 0; n < 16; n++ {
			for name, f := range map[string]func(Env, int) string{"c64": c64Colour, "vic20": vic20Colour, "ted": tedHue} {
				got := f(env, n)
				if got == "" || strings.HasPrefix(got, "colour_") || strings.HasPrefix(got, "gfx_") {
					t.Errorf("%s: %s colour %d is %q", lang, name, n, got)
				}
			}
		}
	}
}
