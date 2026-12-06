package settings

import "testing"

func TestVersionLess(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"vice-3.9", "vice-3.10", true},
		{"vice-3.10", "vice-3.9", false},
		{"vice-3.10", "vice-3.10", false},
		{"vice-3.09", "vice-3.10", true},
		{"vice-3", "vice-3.1", true},
		{"a", "b", true},
		{"vice-10", "vice-9a", false},
		{"", "x", true},
	} {
		if got := versionLess(c.a, c.b); got != c.want {
			t.Errorf("versionLess(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestSetUILanguage(t *testing.T) {
	p := t.TempDir() + "/settings.toml"
	if err := SetUILanguage(p, "pl"); err != nil {
		t.Fatal(err)
	}
	if err := SetUILanguage(p, "en"); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil || s.UI.Language != "en" {
		t.Fatalf("got %q, %v", s.UI.Language, err)
	}
	if err := SetUILanguage(p, "bad tag!"); err == nil {
		t.Fatal("bad tag accepted")
	}
}
