package search

import (
	"os"
	"path/filepath"
	"testing"
)

// An open document with unsaved text is searched in that text, and every
// file of an open document says which one it is.
func TestFindInFilesUsesTheOpenDocuments(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a.asm": "start\n\tnop\n",   // open, edited: start only in the buffer
		"b.asm": "\tjmp start\n",    // open, edited: start gone from the buffer
		"c.asm": "x\n\tjsr start\n", // open, clean
		"d.asm": "start\n",          // not open
		"e.asm": "nothing\n",        // open, edited, over the cap
	})
	open := []OpenDoc{
		{Path: filepath.Join(root, "a.asm"), Text: []byte("\tnop\n\tnop\nstart\n")},
		{Path: filepath.Join(root, "b.asm"), Text: []byte("\tjmp begin\n")},
		{Path: filepath.Join(root, "c.asm")},
		{Path: filepath.Join(root, "e.asm"), Text: append(make([]byte, MaxFileSize), "start"...)},
	}
	files, st := runSearch(t, compile(t, "start", Options{}), FilesOptions{Root: root, Open: open})
	if got := rels(files); got != "a.asm c.asm d.asm" {
		t.Fatalf("files %q", got)
	}
	if h := files[0].Hits[0]; h.Line != 3 || h.Start != 10 || files[0].Doc != 1 {
		t.Fatalf("a.asm hit %+v doc %d", h, files[0].Doc)
	}
	if files[1].Doc != 3 || files[2].Doc != 0 {
		t.Fatalf("docs %d %d", files[1].Doc, files[2].Doc)
	}
	if st.SkippedLarge != 1 {
		t.Fatalf("stats %+v", st)
	}
}

// A document opened through a linked folder is found by file identity.
func TestFindInFilesFindsALinkedOpenDocument(t *testing.T) {
	real := t.TempDir()
	writeTree(t, real, map[string]string{"a.asm": "old\n"})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symbolic links:", err)
	}
	open := []OpenDoc{{Path: filepath.Join(link, "a.asm"), Text: []byte("new\n")}}
	files, _ := runSearch(t, compile(t, "new", Options{}), FilesOptions{Root: real, Open: open})
	if len(files) != 1 || files[0].Doc != 1 {
		t.Fatalf("files %+v", files)
	}
}
