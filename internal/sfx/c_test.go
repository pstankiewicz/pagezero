package sfx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The C export is compiled with the host C compiler, with SFX_POKE replaced
// by a function that prints the write, and run: the writes of each tick must
// be those of Render. With cc65 installed it is also compiled for the C64.
func TestCPlayerHost(t *testing.T) {
	realTools(t)
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no host C compiler")
	}
	b := bank()
	src, err := Export(b, Options{Target: TargetCC65})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for idx, e := range b.Effects {
		main := fmt.Sprintf(`#include <stdio.h>
static int frame;
#define SFX_POKE(reg, val) printf("%%d %%d %%d\n", frame, (int)(reg), (int)(val))
#include "sfx.c"
int main(void)
{
    sfx_init();
    sfx_play(SFX_ID_%s);
    for (frame = 0; frame < %d; ++frame) {
        sfx_tick();
    }
    return 0;
}
`, strings.ToUpper(e.Name), e.Length+5)
		if err := os.WriteFile(filepath.Join(dir, "sfx.c"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(main), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = idx
		runCmd(t, dir, cc, "-std=c89", "-Wall", "-Werror", "-o", "run", "main.c")
		out, err := exec.Command(filepath.Join(dir, "run")).Output()
		if err != nil {
			t.Fatal(err)
		}
		got := make([][]reg, e.Length+5)
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			var f, r, v int
			if _, err := fmt.Sscanf(l, "%d %d %d", &f, &r, &v); err != nil {
				t.Fatalf("%q: %v", l, err)
			}
			got[f] = append(got[f], reg{byte(r), byte(v)})
		}
		checkRun(t, "C "+e.Name, got, expectFrames(e, ClockPAL))
	}
	if cl, err := exec.LookPath("cl65"); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "sfx.c"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		runCmd(t, dir, cl, "-t", "c64", "-c", "-o", "sfx.o", "sfx.c")
	}
}
