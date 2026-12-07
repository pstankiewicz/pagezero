package debugger

// Breaking on a BASIC line of a program in a BASIC dialect, with the user's
// own extension image (never part of the repository):
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_SIMONS_IMAGE=/path/simons.crt \
//	PAGEZERO_TSB_IMAGE=/path/tsb.crt go test ./internal/debugger -run RealDialect -v
//
// Each is skipped when its variable is not set.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/lang/basic"
	"pagezero/internal/vice"
)

func TestRealDialectBasicLine(t *testing.T) {
	cfg := realConfig(t)
	for _, c := range []struct {
		env     string
		dialect *basic.Dialect
		raw     bool
	}{
		{"PAGEZERO_SIMONS_IMAGE", basic.Simons, true},
		{"PAGEZERO_TSB_IMAGE", basic.TSB, false},
	} {
		img := os.Getenv(c.env)
		if img == "" {
			t.Logf("%s is not set: skipping %s", c.env, c.dialect.Name)
			continue
		}
		t.Run(c.dialect.ID, func(t *testing.T) {
			cfg := cfg
			cfg.Cartridge = vice.Cartridge{Path: img}
			if c.raw {
				cfg.Cartridge.RawOption, cfg.Cartridge.RawSize = "-cartsimon", 16384
			}
			prg, _, diags := basic.Tokenize([]byte("10 hires 0,1\n20 colour 1,2\n30 goto 30\n"), basic.Options{Dialect: c.dialect})
			if prg == nil || basic.HasErrors(diags) {
				t.Fatal(diags)
			}
			path := filepath.Join(t.TempDir(), "p.prg")
			if err := os.WriteFile(path, prg, 0o600); err != nil {
				t.Fatal(err)
			}
			vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
			if err != nil {
				t.Fatal(err)
			}
			actx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			dbg, err := Attach(actx, vs.Client(), Options{BasicByCurLin: true})
			if err != nil {
				vs.Stop()
				t.Fatal(err)
			}
			e := &realEnv{t: t, vice: vs, dbg: dbg}
			t.Cleanup(func() { dbg.Close(); vs.Stop() })
			ctx := e.ctx()
			if _, err := dbg.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20}); err != nil {
				t.Fatal(err)
			}
			e.must(dbg.Autostart(ctx, path, AutostartOptions{}))
			st, err := dbg.WaitStopped(ctx)
			e.must(err)
			if st.Reason != ReasonBreakpoint || st.BasicLine != 20 {
				t.Fatalf("%+v", st)
			}
			e.must(dbg.BasicStep(ctx))
			st, err = dbg.WaitStopped(ctx)
			e.must(err)
			if st.Reason != ReasonBasicLine || st.BasicLine != 30 {
				t.Fatalf("%+v", st)
			}
		})
	}
}
