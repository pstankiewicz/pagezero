package ide

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseKeymapWarnsAboutUnknownTopLevel(t *testing.T) {
	_, warn, err := ParseKeymap([]byte("Presets = \"x\"\n[key]\na = 1\n[keys]\n\"Ctrl+K\" = \"edit.copy\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(warn, "|")
	for _, w := range []string{`"Presets"`, `"key"`} {
		if !strings.Contains(all, w) {
			t.Errorf("no warning naming %s in %q", w, all)
		}
	}
}

func TestParseKeymapCapsWarnings(t *testing.T) {
	var b strings.Builder
	b.WriteString("[keys]\n")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "\"nokey%d\" = \"edit.copy\"\n", i)
	}
	_, warn, err := ParseKeymap([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(warn) != maxKeymapWarnings+1 {
		t.Fatalf("%d warnings, want %d", len(warn), maxKeymapWarnings+1)
	}
	if last := warn[len(warn)-1]; !strings.HasPrefix(last, "and ") || !strings.HasSuffix(last, " more") {
		t.Fatalf("last warning %q", last)
	}
}
