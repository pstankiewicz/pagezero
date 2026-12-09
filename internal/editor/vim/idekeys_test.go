package vim

import (
	"strings"
	"testing"
)

func TestParseIDEKey(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want byte
		ok   bool
	}{
		{"ctrl+p", 'P', true},
		{" Ctrl+F ", 'F', true},
		{"CTRL-b", 'B', true},
		{"ctrl+1", 0, false},
		{"ctrl+", 0, false},
		{"ctrl+pp", 0, false},
		{"alt+p", 0, false},
		{"p", 0, false},
		{"", 0, false},
		{"ctrl+é", 0, false},
		{strings.Repeat("ctrl+p", 100), 0, false},
	} {
		got, ok := ParseIDEKey(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%q: %q %v, want %q %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestIDEKeysConfig(t *testing.T) {
	c, probs, err := ParseConfig([]byte(`ide_keys = ["ctrl+p", "Ctrl+F", "ctrl+9", "nonsense", "ctrl+g"]`))
	if err != nil || len(probs) != 0 {
		t.Fatalf("%v %+v", err, probs)
	}
	sh := NewShared()
	probs = sh.ApplyConfig(c)
	if len(probs) != 2 || probs[0].Key != "ide_keys" || probs[0].Msg.ID != MsgInvalidArgument || probs[0].Msg.S != "ctrl+9" || probs[1].Msg.S != "nonsense" {
		t.Fatalf("problems %+v", probs)
	}
	for _, n := range []string{"P", "F", "G"} {
		if !sh.PassesToIDE(n) {
			t.Errorf("Ctrl+%s is not handed over", n)
		}
	}
	for _, n := range []string{"B", "O", "", "PP", "p", "9"} {
		if sh.PassesToIDE(n) {
			t.Errorf("Ctrl+%s is handed over", n)
		}
	}
	// A later load replaces the list.
	sh.ApplyConfig(Config{IDEKeys: []string{"ctrl+b"}})
	if sh.PassesToIDE("P") || !sh.PassesToIDE("B") {
		t.Error("the list is not replaced")
	}
	var nilShared *Shared
	if nilShared.PassesToIDE("P") {
		t.Error("nil Shared hands over")
	}
}

func TestIDEKeysCapped(t *testing.T) {
	keys := make([]string, 1000)
	for i := range keys {
		keys[i] = "ctrl+x"
	}
	sh := NewShared()
	probs := sh.ApplyConfig(Config{IDEKeys: keys})
	if len(probs) != 1 || probs[0].Msg.ID != MsgTooManyLines {
		t.Fatalf("problems %+v", probs)
	}
}
