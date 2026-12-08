package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The project is a folder inside the repository: a submodule path (relative
// to the repository top) must stay inside the project folder too.
func TestSubmodulePathsStayInProjectFolder(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	lib := newRepo(t, prog)
	top := newRepo(t, prog)
	write(t, top.Root, "proj/keep.asm", "nop\n")
	write(t, top.Root, "other/keep.asm", "nop\n")
	must(t, top.StageAll(ctx))
	must(t, top.Commit(ctx, "folders", false))

	c, err := Open(ctx, prog, filepath.Join(top.Root, "proj"))
	must(t, err)
	if c.Root != top.Root {
		t.Fatalf("root %q", c.Root)
	}
	url := "file://" + filepath.ToSlash(lib.Root)
	if filepath.Separator == '\\' {
		url = "file:///" + filepath.ToSlash(lib.Root)
	}

	for _, p := range []string{"other/sub", "outside", "proj"} {
		if err := c.SubmoduleAdd(ctx, url, p); !IsKind(err, KindUsage) {
			t.Errorf("add %q: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(top.Root, "other", "sub")); err == nil {
		t.Fatal("a submodule was made outside the project folder")
	}
	must(t, c.SubmoduleAdd(ctx, url, "proj/lib"))
	must(t, c.Commit(ctx, "lib", false))
	if err := c.SubmoduleRemove(ctx, "other/keep.asm"); !IsKind(err, KindUsage) {
		t.Errorf("remove outside: %v", err)
	}
	must(t, c.SubmoduleRemove(ctx, "proj/lib"))
}
