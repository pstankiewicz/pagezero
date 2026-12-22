package gitdiff

import "testing"

func FuzzDiff(f *testing.F) {
	f.Add("a\nb\nc\n", "a\nx\nc\n")
	f.Add("", "x")
	f.Add("a\r\nb", "a\nb\n")
	f.Fuzz(func(t *testing.T, base, cur string) {
		r := Diff(base, cur)
		if r == nil {
			return
		}
		if len(r.Cur) < 1 {
			t.Fatal("no marks for the current text")
		}
	})
}
