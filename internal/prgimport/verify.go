package prgimport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"pagezero/internal/build"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// Verdict is the outcome of building an imported project and comparing the
// result with the original program.
type Verdict struct {
	// Same is set when the build gave the original bytes.
	Same bool
	// Skipped is set when the build could not run because the assembler is
	// not installed.
	Skipped bool
	// Diff is the offset of the first byte that differs (in the file with
	// its load address), when the build ran and the files differ.
	Diff int
	// Err is why the build failed, or the first error the tool reported.
	Err error
}

// Verify builds the target of the project written to dir and compares the
// PRG with the original. The build writes under dir/build only.
func Verify(ctx context.Context, dir string, p *Project, opts build.Options) Verdict {
	prj, err := project.Load(dir)
	if err != nil {
		return Verdict{Err: err}
	}
	res, err := build.Build(ctx, prj, "main", opts)
	if err != nil {
		var cp *toolchain.CompilerProblem
		if errors.As(err, &cp) {
			return Verdict{Skipped: true, Err: err}
		}
		return Verdict{Err: err}
	}
	if !res.OK {
		for _, d := range res.Diagnostics {
			if d.Severity == toolchain.Error {
				return Verdict{Err: fmt.Errorf("%s:%d: %s", d.File, d.Line, d.Message)}
			}
		}
		return Verdict{Err: errors.New("the build failed")}
	}
	got, err := fsutil.ReadRegular(res.Output)
	if err != nil {
		return Verdict{Err: err}
	}
	if string(got) == string(p.Original) {
		return Verdict{Same: true}
	}
	return Verdict{Diff: firstDiff(got, p.Original)}
}

// firstDiff is the offset of the first difference between two byte slices
// (the length of the shorter one when one is a prefix of the other).
func firstDiff(a, b []byte) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

// Report is what an import did.
type Report struct {
	Dir     string // the project folder
	Main    string // absolute path of the file to open
	Project *Project
	Verdict Verdict
}

// Import converts a program, writes the project to dir (a folder that does
// not exist or is empty) and checks it by building it. A failed check is not
// an error: it becomes a warning in the project and its README. Convert and
// Write errors are returned and leave nothing behind.
func Import(ctx context.Context, prg []byte, dir string, o Options, opts build.Options) (*Report, error) {
	p, err := Convert(prg, o)
	if err != nil {
		return nil, err
	}
	if err := Write(p, dir); err != nil {
		return nil, err
	}
	abs, _ := filepath.Abs(dir)
	v := Verify(ctx, abs, p, opts)
	switch {
	case v.Same:
	case v.Skipped:
		p.Warnings = append(p.Warnings, Warning{ID: "rebuild_skipped", N: 1})
	case v.Err != nil:
		p.Warnings = append(p.Warnings, Warning{ID: "rebuild_failed", N: 1})
	default:
		p.Warnings = append(p.Warnings, Warning{ID: "rebuild_differs", N: v.Diff})
	}
	if !v.Same {
		// The README is ours: write it again with the note.
		_ = os.WriteFile(filepath.Join(abs, ReadmeFile), []byte(readme(p, o)), 0o644)
	}
	return &Report{Dir: abs, Main: filepath.Join(abs, filepath.FromSlash(p.Main)), Project: p, Verdict: v}, nil
}
