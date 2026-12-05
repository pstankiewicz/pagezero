package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// ErrCheckSkipped means a file is not checked on save: the compiler that would
// build it is not cc65 (clangd's live diagnostics cover the others).
var ErrCheckSkipped = errors.New("build: no check on save for this compiler")

// CheckTimeout bounds one check on save.
const CheckTimeout = 20 * time.Second

// CheckOptions says how a C file is checked.
type CheckOptions struct {
	// Project and Target say how the file is built; both may be nil for a file
	// outside any project, which is checked with the user's defaults.
	Project  *project.Project
	Target   *project.Target
	Settings settings.Settings
	// Programs overrides the programs resolved from Settings (for tests).
	Programs *toolchain.Programs
	// Timeout bounds the compiler (CheckTimeout when zero).
	Timeout time.Duration
}

// CheckC compiles one saved C file with cc65 into a temporary folder and
// returns the messages that name that file (the messages of other files, such
// as the headers, are left out). Nothing is written next to the file. It is
// the check on save: it does not assemble or link.
//
// It returns ErrCheckSkipped when the file's compiler is not cc65, and an
// error wrapping ErrCompilerMissing, with the reason, when cc65 or its library
// folder is not found. The program comes from the user's settings only.
func CheckC(ctx context.Context, file string, o CheckOptions) ([]toolchain.Diagnostic, error) {
	if !filepath.IsAbs(file) {
		return nil, fmt.Errorf("build: check: %q is not an absolute path", file)
	}
	programs := o.Programs
	if programs == nil {
		pr := ResolvePrograms(o.Settings)
		programs = &pr
	}
	t := o.Target
	if t == nil {
		t = &project.Target{}
	}
	kind, err := chooseCompiler(t, o.Settings, *programs)
	if err != nil {
		return nil, err
	}
	if kind != toolchain.CC65 {
		return nil, ErrCheckSkipped
	}
	if err := toolchain.CheckCompiler(kind, *programs); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCompilerMissing, err)
	}
	opt, ok := toolchain.ParseOptimize(t.Optimize)
	if !ok {
		return nil, toolchain.NewKeyed("bld_optimize", fmt.Sprintf("%q", t.Optimize), "build: unknown optimization %q", t.Optimize)
	}
	var incs []string
	var defines map[string]int64
	root := filepath.Dir(file)
	if p := o.Project; p != nil {
		if _, inside := p.Rel(file); inside {
			root = p.Root
			for _, d := range t.IncludeDirs {
				abs, err := p.Resolve(d)
				if err != nil {
					continue // a bad folder does not stop the check
				}
				if st, err := os.Stat(abs); err == nil && st.IsDir() {
					incs = append(incs, abs)
				}
			}
			defines = p.Profiles[p.DefaultProfile].Defines
		}
	}
	tmp, err := os.MkdirTemp("", "pagezero-check-")
	if err != nil {
		return nil, fmt.Errorf("build: check: %w", err)
	}
	defer os.RemoveAll(tmp)
	adapter, _ := toolchain.CompilerByKind(kind)
	plan, err := adapter.Plan(toolchain.Request{
		Root: root, Sources: []string{file}, Output: filepath.Join(tmp, "check.prg"),
		Defines: defines, FoldCase: project.FoldCase(), Machine: "c64", Optimize: opt, IncludeDirs: incs,
	}, *programs)
	if err != nil {
		return nil, fmt.Errorf("build: check: %w", err)
	}
	if len(plan.Steps) == 0 {
		return nil, nil
	}
	plan.Steps = plan.Steps[:1] // the compile step of the first source
	plan.Dirs = []string{filepath.Dir(plan.Steps[0].Args[len(plan.Steps[0].Args)-2])}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = CheckTimeout
	}
	run, err := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: timeout})
	m := toolchain.NewMapper(root, filepath.Dir(file), project.FoldCase())
	diags := toolchain.Diagnostics(adapter, run, m)
	if err != nil {
		return nil, fmt.Errorf("build: check: %w", err)
	}
	want := m.Map(file)
	var out []toolchain.Diagnostic
	for _, d := range diags {
		if want != "" && d.File == want {
			out = append(out, d)
		}
	}
	return out, nil
}
