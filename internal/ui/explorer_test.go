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
