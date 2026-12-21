package gitrepo

import "testing"

func FuzzParseTags(f *testing.F) {
	f.Add([]byte("v1\x1ftag\x1fabc1234\x1fRelease\nv0\x1fcommit\x1fdef\x1fold\n"))
	f.Add([]byte("\x1f\x1f\x1f\n\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if got := ParseTags(b); len(got) > MaxTags {
			t.Fatalf("%d tags", len(got))
		}
	})
}

func FuzzParseStashes(f *testing.F) {
	f.Add([]byte("stash@{0}\x1fWIP on main: abc msg\nstash@{1}\x1fOn x: y\n"))
	f.Add([]byte("\x1f\n"))
	f.Fuzz(func(t *testing.T, b []byte) { _ = ParseStashes(b) })
}

func FuzzParseCommitDetail(f *testing.F) {
	f.Add("abc123", "commit abc123\nAuthor: A <a@b>\n\n    msg\n\n a | 1 +\n 1 file changed\n", false)
	f.Add("", "", true)
	f.Fuzz(func(t *testing.T, hash, text string, trunc bool) {
		_ = ParseCommitDetail(hash, text, trunc)
	})
}
