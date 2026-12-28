package project

import (
	"errors"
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
	if got := p.Targets[0].Preload; len(got) != 1 || got[0].Target != "b" {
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

func TestPreloadDataKey(t *testing.T) {
	root := t.TempDir()
	head := "name = \"p\"\n[[targets]]\nname = \"a\"\nsources = [\"a.asm\"]\n"
	tail := "[[targets]]\nname = \"b\"\nsources = [\"b.asm\"]\n"
	p, err := Parse([]byte(head+"preload = [\"b\", {address = 0xCF2D, bytes = \"46 32\"}]\n"+tail), root)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Targets[0].Preload
	if len(got) != 2 || got[0].Target != "b" || !got[1].Data || got[1].Address != 0xCF2D || got[1].Bytes != "46 32" {
		t.Fatalf("preload %+v", got)
	}
	for want, line := range map[string]string{
		"prj_preload_item":     `preload = [{address = 1}]`,
		"prj_preload_item ":    `preload = [{address = 1, bytes = "01", target = "b"}]`,
		"prj_preload_item  ":   `preload = [3]`,
		"prj_preload_address":  `preload = [{address = 65536, bytes = "01"}]`,
		"prj_preload_bytes":    `preload = [{address = 1, bytes = "1 2"}]`,
		"prj_preload_bytes ":   `preload = [{address = 1, bytes = ""}]`,
		"prj_preload_range":    `preload = [{address = 65535, bytes = "01 02"}]`,
		"prj_preload_range ":   `preload = [{address = 0xD800, bytes = "01"}]`,
		"prj_preload_reserved": `preload = [{address = 0xC6, bytes = "00"}]`,
		"prj_preload_address ": `preload = [{address = 99999999999, bytes = "01"}]`,
	} {
		_, err := Parse([]byte(head+line+"\n"+tail), root)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: %v", line, err)
			continue
		}
		if k := ve.Issues[0].Key; k != strings.TrimSpace(want) {
			t.Errorf("%s: key %s, want %s", line, k, want)
		}
	}
}
