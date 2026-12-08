package search

import (
	"path/filepath"
	"testing"
)

// fakeHome points the home folder at a fresh folder for one test.
func fakeHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	return h
}

func TestFindInFilesRefusesHomeAndAbove(t *testing.T) {
	h := fakeHome(t)
	writeTree(t, h, map[string]string{"a.txt": "needle", "sub/b.txt": "needle"})
	m, err := Compile("needle", Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{h, filepath.Dir(h)} {
		files, st := runSearch(t, m, FilesOptions{Root: root})
		if len(files) != 0 || !st.Refused {
			t.Errorf("%s: files %q refused %v", root, rels(files), st.Refused)
		}
	}
	files, st := runSearch(t, m, FilesOptions{Root: filepath.Join(h, "sub")})
	if rels(files) != "b.txt" || st.Refused {
		t.Errorf("sub: files %q refused %v", rels(files), st.Refused)
	}
}
