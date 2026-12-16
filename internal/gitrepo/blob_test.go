package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestBlob(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	bin := []byte{0, 1, 2, 0xff, '\r', '\n', 0}
	write(t, c.Root, "gfx/a.spd", string(bin))
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "second", false))
	st, err := c.Status(ctx)
	must(t, err)
	head := st.OID

	// Binary bytes come back unchanged, from HEAD, from the commit and from
	// the index.
	for _, rev := range []string{RevHEAD, head, RevIndex} {
		got, ok, err := c.Blob(ctx, rev, "gfx/a.spd", 0)
		if err != nil || !ok || !bytes.Equal(got, bin) {
			t.Fatalf("rev %q: %v %v %v", rev, got, ok, err)
		}
	}
	// The first parent has no such file; the root commit has no parent.
	if _, ok, err := c.Blob(ctx, head+"^", "gfx/a.spd", 0); err != nil || ok {
		t.Fatalf("parent: ok=%v err=%v", ok, err)
	}
	if got, ok, err := c.Blob(ctx, head+"^", "main.asm", 0); err != nil || !ok || string(got) != "lda #0\n" {
		t.Fatalf("parent main: %q %v %v", got, ok, err)
	}
	if _, ok, err := c.Blob(ctx, RevHEAD, "nope.spd", 0); err != nil || ok {
		t.Fatalf("missing: ok=%v err=%v", ok, err)
	}
	// A staged change shows in the index and not in HEAD.
	write(t, c.Root, "gfx/a.spd", "new")
	must(t, c.Stage(ctx, []string{"gfx/a.spd"}))
	if got, _, _ := c.Blob(ctx, RevIndex, "gfx/a.spd", 0); string(got) != "new" {
		t.Fatalf("index: %q", got)
	}
	if got, _, _ := c.Blob(ctx, RevHEAD, "gfx/a.spd", 0); !bytes.Equal(got, bin) {
		t.Fatalf("head: %q", got)
	}
	// The size limit.
	if _, ok, err := c.Blob(ctx, RevHEAD, "gfx/a.spd", 3); !errors.Is(err, ErrBlobTooBig) || !ok {
		t.Fatalf("limit: ok=%v err=%v", ok, err)
	}
	// Bad input is refused before git runs.
	for _, tc := range [][2]string{{"--help", "a"}, {"HEAD", "../x"}, {"zz", "a"}, {"HEAD", ""}} {
		if _, _, err := c.Blob(ctx, tc[0], tc[1], 0); err == nil {
			t.Fatalf("accepted %q %q", tc[0], tc[1])
		}
	}
}

func TestBlobBeforeFirstCommit(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	dir := realDir(t)
	must(t, Init(ctx, prog, dir))
	c, err := Open(ctx, prog, dir)
	must(t, err)
	if _, ok, err := c.Blob(ctx, RevHEAD, "a.spd", 0); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}
