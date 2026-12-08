package i18n

import (
	"maps"
	"testing"

	"github.com/BurntSushi/toml"
)

// TestParseMessagesMatchesTOML checks the scanner against the TOML package
// on every embedded locale file.
func TestParseMessagesMatchesTOML(t *testing.T) {
	for _, f := range localeFiles {
		got, err := parseMessages(f.text())
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		var raw map[string]any
		if err := toml.Unmarshal([]byte(f.text()), &raw); err != nil {
			t.Fatalf("%s: toml: %v", f.name, err)
		}
		want := make(map[string]string, len(raw))
		for k, v := range raw {
			s, ok := v.(string)
			if !ok {
				t.Fatalf("%s: %s is not a string", f.name, k)
			}
			want[k] = s
		}
		if !maps.Equal(got, want) {
			for k, v := range want {
				if got[k] != v {
					t.Errorf("%s: %s = %q, want %q", f.name, k, got[k], v)
				}
			}
			t.Errorf("%s: %d messages, want %d", f.name, len(got), len(want))
		}
	}
}

func TestParseMessages(t *testing.T) {
	in := "# comment\r\n\r\na = \"x\"\r\nb_2 =\"q \\\"t\\\" \\\\ \\n\\t\\u00e9\\U0001F600\" # c\n  c-d\t=\t\"\"  \nlast = \"ż\""
	want := map[string]string{"a": "x", "b_2": "q \"t\" \\ \n\té\U0001F600", "c-d": "", "last": "ż"}
	got, err := parseMessages(in)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// The same file as TOML reads it.
	var raw map[string]string
	if err := toml.Unmarshal([]byte(in), &raw); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(raw, want) {
		t.Errorf("toml: got %q, want %q", raw, want)
	}
}

func TestParseMessagesRejects(t *testing.T) {
	for _, in := range []string{
		"[table]",
		"a = 1",
		"a = 'literal'",
		"a = \"\"\"multi\"\"\"",
		"a = \"x",
		"a = \"x\\",
		"a = \"x\" y",
		"a \"x\"",
		"= \"x\"",
		"a.b = \"x\"",
		"\"a\" = \"x\"",
		"a = \"x\"\na = \"y\"",
		"a = \"\\q\"",
		"a = \"\\u12\"",
		"a = \"\\uD800\"",
		"a = \"\\U00110000\"",
		"a = \"tab\tok but bell \x07\"",
		"a = \"x\" # bell \x07",
		"# bell \x07",
		"a = \"\xff\"",
		"a = \"x\"\rb = \"y\"",
	} {
		if m, err := parseMessages(in); err == nil {
			t.Errorf("parseMessages(%q) = %q, want an error", in, m)
		}
	}
}

// TestParseMessagesNoCopy checks that a text without escapes is a part of
// the file, not a copy: parsing allocates the map only.
func TestParseMessagesNoCopy(t *testing.T) {
	data := "k = \"value\"\nl = \"other\"\n"
	allocs := testing.AllocsPerRun(10, func() {
		m, err := parseMessages(data)
		if err != nil || m["k"] != "value" {
			t.Fatal(m, err)
		}
	})
	if allocs > 2 {
		t.Errorf("%v allocations, want at most 2 (the map)", allocs)
	}
}

// TestFallbackToEnglish checks that a message missing from a language comes
// from English.
func TestFallbackToEnglish(t *testing.T) {
	l, err := New("pl")
	if err != nil {
		t.Fatal(err)
	}
	en, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	delete(l.msgs, "btn_cancel")
	delete(l.msgs, "status_position")
	if got, want := l.T("btn_cancel"), en.T("btn_cancel"); got != want {
		t.Errorf("T(btn_cancel) = %q, want %q", got, want)
	}
	data := map[string]any{"Line": 1, "Col": 2}
	if got, want := l.TF("status_position", data), en.TF("status_position", data); got != want {
		t.Errorf("TF(status_position) = %q, want %q", got, want)
	}
}

// TestPlaceholdersAsBefore checks T on a message with placeholders and TF
// with missing values: go-i18n's answers, as before the scanner.
func TestPlaceholdersAsBefore(t *testing.T) {
	l, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := l.T("status_position"), "Ln <no value>, Col <no value>"; got != want {
		t.Errorf("T(status_position) = %q, want %q", got, want)
	}
	if got, want := l.TF("status_position", map[string]any{"Line": 4}), "Ln 4, Col <no value>"; got != want {
		t.Errorf("TF(status_position) = %q, want %q", got, want)
	}
	// Twice: the second use takes the template go-i18n keeps.
	for range 2 {
		if got, want := l.TF("status_position", map[string]any{"Line": 4, "Col": 5}), "Ln 4, Col 5"; got != want {
			t.Errorf("TF(status_position) = %q, want %q", got, want)
		}
	}
}

// TestConcurrentUse runs T and TF from several goroutines (for -race).
func TestConcurrentUse(t *testing.T) {
	l, err := New("pl")
	if err != nil {
		t.Fatal(err)
	}
	other, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan bool)
	for range 4 {
		go func() {
			for range 50 {
				l.T("btn_cancel")
				l.TF("status_position", map[string]any{"Line": 1, "Col": 2})
				l.T("no_such_message")
				l.Reword(l.T("btn_cancel"), other)
			}
			done <- true
		}()
	}
	for range 4 {
		<-done
	}
}
