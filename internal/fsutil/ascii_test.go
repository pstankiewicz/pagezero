package fsutil

import "testing"

func TestFoldASCII(t *testing.T) {
	for in, want := range map[string]string{
		"game": "game", "żółw": "zolw", "ĄĆĘŁŃÓŚŹŻ": "ACELNOSZZ", "straße": "strasse",
		"café": "cafe", "Ærø": "AEro", "日本": "日本",
	} {
		if got := FoldASCII(in); got != want {
			t.Errorf("FoldASCII(%q) = %q, want %q", in, got, want)
		}
	}
	if ShortHash("a") == ShortHash("b") || len(ShortHash("a")) != 3 {
		t.Error("ShortHash")
	}
}
