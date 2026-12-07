package build

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pagezero/internal/toolchain"
)

// Build errors that are the user's to fix carry a message ID, so the UI can
// word them in its language; the English text stays in Error().
func TestBuildErrorsAreKeyed(t *testing.T) {
	p := newProject(t, "[[targets]]\nname = \"m\"\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": "        rts\n"})
	keyOf := func(err error) string {
		var k *toolchain.Keyed
		if !errors.As(err, &k) {
			t.Fatalf("not keyed: %v", err)
		}
		return k.Key
	}
	_, err := Build(context.Background(), p, "nope", cartOpts())
	if keyOf(err) != "bld_no_target" || !strings.Contains(err.Error(), `no target "nope"`) {
		t.Fatalf("%v", err)
	}
	_, err = Build(context.Background(), p, "m", Options{Profile: "beta", Programs: &toolchain.Programs{}})
	if keyOf(err) != "bld_profile" {
		t.Fatalf("%v", err)
	}
	// A disk problem is a keyed diagnostic.
	d := newProject(t, "[[targets]]\nname = \"d\"\nlanguage = \"disk\"\nfiles = [{ path = \"a.bin\", name = \"x\" }, { path = \"a.bin\", name = \"y\" }]\n",
		map[string]string{"a.bin": strings.Repeat("x", 700*254)})
	res, err := Build(context.Background(), d, "d", cartOpts())
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[0].Key != "disk_full" {
		t.Fatalf("%+v", res.Diagnostics)
	}
}
