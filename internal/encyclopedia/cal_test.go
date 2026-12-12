//go:build enccal

package encyclopedia_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/encyclopedia"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// Calibration of cycle-exact steps (not part of the tests):
//
//	ENC_ENTRY=stable-raster ENC_STEP=02 ENC_LABEL=stable ENC_WAITS=14-30 go test -tags enccal -run Cal -v ./internal/encyclopedia
//
// With ENC_SIDE=1 it prints the colours of the side borders on a few lines
// instead (left/right; 14 is the border, 6 the background).
func TestCal(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("data", os.Getenv("ENC_ENTRY")+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	lo, hi, _ := strings.Cut(os.Getenv("ENC_WAITS"), "-")
	a, _ := strconv.Atoi(lo)
	z, _ := strconv.Atoi(hi)
	exe, _ := exec.LookPath("x64sc")
	for w := a; w <= z; w++ {
		e, err := encyclopedia.Parse(string(b))
		if err != nil {
			t.Fatal(err)
		}
		st := e.Step(os.Getenv("ENC_STEP"))
		for i := range st.Files {
			if st.Files[i].Path == encyclopedia.MainFile {
				st.Files[i].Data = []byte(subWait(string(st.Files[i].Data), w))
			}
		}
		dir := filepath.Join(t.TempDir(), "s")
		if err := e.Extract(st.ID, dir); err != nil {
			t.Fatal(err)
		}
		p, _ := project.Load(dir)
		res, err := build.Build(context.Background(), p, "main", build.Options{Settings: settings.Default(), Compilers: builtin.Compilers()})
		if err != nil || !res.OK {
			t.Fatalf("build %v %+v", err, res.Diagnostics)
		}
		l, _ := res.Debug.Lookup(os.Getenv("ENC_LABEL"))
		if os.Getenv("ENC_SIDE") == "1" { // the colours of the side borders
			fmt.Printf("wait %d: %v\n", w, sideBorders(t, exe, res.Output, []int{240, 255, 270, 285, 300}))
			continue
		}
		cycles := sample(t, exe, res.Output, uint16(l.Addr), 20)
		fmt.Printf("wait %d: %v\n", w, cycles)
	}
}

func subWait(src string, w int) string {
	i := strings.Index(src, "; [wait]\n")
	j := strings.Index(src, "; [/wait]")
	var b strings.Builder
	if w%2 == 1 {
		b.WriteString("        bit $ea\n")
		w -= 3
	}
	for ; w > 0; w -= 2 {
		b.WriteString("        nop\n")
	}
	return src[:i+len("; [wait]\n")] + b.String() + src[j:]
}
