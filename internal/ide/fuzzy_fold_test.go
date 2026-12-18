package ide

import "testing"

func TestFuzzyFoldsPolishLetters(t *testing.T) {
	for _, c := range []struct{ pat, text string }{
		{"przelacz", "Przełącz widok"}, {"przełącz", "Przelacz widok"}, {"ZOLC", "żółć"}, {"zazolc gesla", "Zażółć gęślą"},
	} {
		if _, _, ok := Fuzzy(c.pat, c.text); !ok {
			t.Errorf("%q does not match %q", c.pat, c.text)
		}
	}
	if _, _, ok := Fuzzy("e", "ą"); ok {
		t.Error("e matched ą")
	}
}
