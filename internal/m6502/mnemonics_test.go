package m6502

import "testing"

func TestMnemonics(t *testing.T) {
	if len(legal) != 56 {
		t.Errorf("%d legal mnemonics, want 56", len(legal))
	}
	for _, w := range []string{"lda", "LDA", "Rts", "lax", "SLO", "anc2"} {
		if !IsMnemonicFold([]byte(w)) {
			t.Errorf("%s not a mnemonic", w)
		}
	}
	for _, w := range []string{"", "ld", "ldaaa", "loop", "x", "byte"} {
		if IsMnemonicFold([]byte(w)) {
			t.Errorf("%s is a mnemonic", w)
		}
	}
	if !IsLegal("lda") || IsLegal("lax") {
		t.Error("IsLegal")
	}
}

func TestIsMnemonicFoldDoesNotAllocate(t *testing.T) {
	w := []byte("LDA")
	if n := testing.AllocsPerRun(100, func() { IsMnemonicFold(w) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
