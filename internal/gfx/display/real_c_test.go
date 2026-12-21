package display

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

// A C program that shows the arrays of a .c text screen export: it moves
// them to a VIC bank without character ROM (screen $4000, characters
// $4800) and colour RAM. It is the same code for cc65 and oscar64.
const cShowMain = `#include "scr.c"
#define P(a) (*(volatile unsigned char *)(a))
int main(void)
{
    unsigned i;
    P(0xdc0d) = 0x7f;
    P(0xd020) = SCR_BORDER;
    P(0xd021) = SCR_BACKGROUND0;
    P(0xd022) = SCR_BACKGROUND1;
    P(0xd023) = SCR_BACKGROUND2;
    P(0xd024) = SCR_BACKGROUND3;
    for (i = 0; i < 1000; ++i) {
        P(0x4000u + i) = scr_screen[i];
        P(0xd800u + i) = scr_colour[i];
    }
    for (i = 0; i < 2048; ++i)
        P(0x4800u + i) = scr_charset[i];
    P(0xdd00) = (P(0xdd00) & 0xfc) | 2;
    P(0xd018) = 0x02;
    P(0xd016) = SCR_MODE == 1 ? 0x18 : 0x08;
    P(0xd011) = SCR_MODE == 2 ? 0x5b : 0x1b;
    for (;;) {
    }
    return 0;
}
`

// cCompiler is a C compiler to try: the command and its arguments for the
// files main.c (includes scr.c) to out.prg.
type cCompiler struct {
	name string
	exe  string
	args []string
}

func cCompilers(t *testing.T) []cCompiler {
	var out []cCompiler
	if exe := os.Getenv("PAGEZERO_OSCAR64"); exe != "" {
		out = append(out, cCompiler{"oscar64", exe, []string{"-n", "-o=out.prg", "main.c"}})
	} else if exe, err := exec.LookPath("oscar64"); err == nil {
		out = append(out, cCompiler{"oscar64", exe, []string{"-n", "-o=out.prg", "main.c"}})
	}
	if exe, err := exec.LookPath("cl65"); err == nil {
		out = append(out, cCompiler{"cc65", exe, []string{"-t", "c64", "-O", "-o", "out.prg", "main.c"}})
	}
	if len(out) == 0 {
		t.Skip("neither oscar64 (PAGEZERO_OSCAR64 or PATH) nor cl65 is available")
	}
	return out
}

// compileC builds main.c with scr.c in a fresh directory.
func compileC(t *testing.T, c cCompiler, scr []byte) []byte {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "scr.c"), scr, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(cShowMain), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.exe, c.args...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s failed: %v\n%s", c.name, err, out)
	}
	prg, err := os.ReadFile(filepath.Join(dir, "out.prg"))
	if err != nil {
		t.Fatal(err)
	}
	if end := int(prg[0]) | int(prg[1])<<8 + len(prg) - 2; end > staticBank {
		t.Fatalf("%s: the program ends at $%04X, over the VIC bank at $4000", c.name, end)
	}
	return prg
}

// TestCCompilesToExpectedScreen compiles the .c export of a text screen in
// every mode with the C compilers that are installed and checks the program
// in VICE against the reference render, pixel for pixel.
func TestCCompilesToExpectedScreen(t *testing.T) {
	cfg := realConfig(t)
	for _, c := range cCompilers(t) {
		for _, mode := range []gfx.TextMode{gfx.TextStandard, gfx.TextMulticolour, gfx.TextECM} {
			t.Run(c.name+"/"+mode.String(), func(t *testing.T) {
				s, cs := synthText(t, mode), synthCharset(t, 9)
				src, err := gfxfile.WriteTextScreenC(s, gfxfile.COptions{Name: "scr", Charset: cs})
				if err != nil {
					t.Fatal(err)
				}
				prg := compileC(t, c, src)
				want := gfx.RenderText(s, cs)
				r := startPRG(t, cfg, prg)
				if err := r.s.Client().Resume(r.ctx()); err != nil {
					t.Fatal(err)
				}
				// The program needs a moment to start and copy; look until
				// the screen is right.
				var n int
				var rows string
				for try := 0; try < 4; try++ {
					time.Sleep(2 * time.Second)
					if n, rows = r.grab().diff(want); n == 0 {
						return
					}
					// A monitor command stops the CPU: let the program go on.
					if err := r.s.Client().Resume(r.ctx()); err != nil {
						t.Fatal(err)
					}
				}
				t.Fatalf("%d pixels differ:%s", n, rows)
			})
		}
	}
}
