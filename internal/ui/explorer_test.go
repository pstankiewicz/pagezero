package ui

import "testing"

func TestFileChipProg8(t *testing.T) {
	if fileChip("main.p8") != chipC {
		t.Error(".p8 should get the compiled-language chip")
	}
	if fileChip("old.prg8") == chipC {
		t.Error(".prg8 is not a Prog8 extension")
	}
}

func TestExplorerRelistWhileLoading(t *testing.T) {
	var s state
	s.exp.init()
	s.wake = func() {}
	n := &node{name: "d", path: t.TempDir(), dir: true, open: true, loading: true}
	s.exp.root = n
	// Three asks while a listing runs: none starts a listing, one is kept.
	s.expLoad(n)
	s.expLoad(n)
	s.expLoad(n)
	if !n.again || len(s.exp.results) != 0 {
		t.Fatalf("again=%v results=%d", n.again, len(s.exp.results))
	}
	// The running listing ends: exactly one more starts, and the flag is gone.
	s.expApply(listResult{n: n})
	if n.again || !n.loading {
		t.Fatalf("after apply: again=%v loading=%v", n.again, n.loading)
	}
	r := <-s.exp.results
	if r.n != n {
		t.Fatal("the extra listing is for another node")
	}
	s.expApply(r)
	if n.loading || n.again {
		t.Fatalf("a second extra listing started: loading=%v again=%v", n.loading, n.again)
	}
}
