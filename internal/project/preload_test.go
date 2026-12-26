package project

import (
	"strings"
	"testing"
)

func TestPreloadKey(t *testing.T) {
	root := t.TempDir()
	ok := "name = \"p\"\n[[targets]]\nname = \"a\"\nsources = [\"a.asm\"]\npreload = [\"b\"]\n[[targets]]\nname = \"b\"\nsources = [\"b.asm\"]\n"
	p, err := Parse([]byte(ok), root)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Targets[0].Preload; len(got) != 1 || got[0] != "b" {
		t.Errorf("preload %v", got)
	}
	bad := strings.Replace(ok, `preload = ["b"]`, `preload = ["zz"]`, 1)
	if _, err := Parse([]byte(bad), root); err == nil || !strings.Contains(err.Error(), "preload[0]") {
		t.Errorf("unknown target: %v", err)
	}
	disk := ok + "[[targets]]\nname = \"d\"\nlanguage = \"disk\"\n"
	disk = strings.Replace(disk, `preload = ["b"]`, `preload = ["d"]`, 1)
	if _, err := Parse([]byte(disk), root); err == nil || !strings.Contains(err.Error(), "preload[0]") {
		t.Errorf("disk target: %v", err)
	}
}
