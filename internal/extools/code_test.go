package extools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/settings"
)

// Every Broken state carries a code the window turns into a sentence
// (audit 49, C49-P1).
func TestBrokenStatesHaveCodes(t *testing.T) {
	ctx := context.Background()
	s := settings.Default()
	comal, _ := ByID("comal80")
	hvsc, _ := ByID("hvsc")
	vice, _ := ByID("vice_c64")
	dir := t.TempDir()

	s.Images["comal80"] = "relative.crt"
	if st := Check(ctx, comal, Env{Settings: s}); st.Code != ProblemNotAbsolute {
		t.Errorf("relative: %+v", st)
	}
	s.Images["comal80"] = filepath.Join(dir, "none.crt")
	if st := Check(ctx, comal, Env{Settings: s}); st.Code != ProblemUnreadable {
		t.Errorf("missing: %+v", st)
	}
	s.Images["comal80"] = dir
	if st := Check(ctx, comal, Env{Settings: s}); st.Code != ProblemNotFile {
		t.Errorf("folder: %+v", st)
	}
	empty := filepath.Join(dir, "empty.crt")
	os.WriteFile(empty, nil, 0o644)
	s.Images["comal80"] = empty
	if st := Check(ctx, comal, Env{Settings: s}); st.Code != ProblemEmpty {
		t.Errorf("empty: %+v", st)
	}
	s.SID.HVSCPath = dir
	if st := Check(ctx, hvsc, Env{Settings: s}); st.Code != ProblemNoMarker {
		t.Errorf("no marker: %+v", st)
	}
	s.SID.HVSCPath = empty
	if st := Check(ctx, hvsc, Env{Settings: s}); st.Code != ProblemNotFolder {
		t.Errorf("not folder: %+v", st)
	}
	s.Vice["c64"] = filepath.Join(dir, "no-such-x64sc")
	if st := Check(ctx, vice, Env{Settings: s}); st.Code != ProblemNotRunnable || st.Detail == "" {
		t.Errorf("not runnable: %+v", st)
	}
	if runtime.GOOS == "windows" {
		return
	}
	java, _ := ByID("java")
	vice = java
	s.Tools.Java = helperExe(t, "java", "", 0)
	long := strings.Repeat("é", 400)
	env := Env{Settings: s, Run: func(context.Context, string, []string) (string, error) { return long, nil }}
	st := Check(ctx, vice, env)
	if st.Code != ProblemOutput || len(st.Detail) > MaxDetail {
		t.Errorf("output: code %q len %d", st.Code, len(st.Detail))
	}
	env.Run = func(context.Context, string, []string) (string, error) {
		return "", errors.New("fork/exec: permission denied")
	}
	if st := Check(ctx, vice, env); st.Code != ProblemExec || st.Detail == "" {
		t.Errorf("exec: %+v", st)
	}
}
