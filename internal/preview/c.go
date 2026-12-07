package preview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// C previews a C file with cc65, llvm-mos or oscar64: the compiler builds
// the file in a private temporary folder with debug information, and the
// rows are the machine code of the file's functions, each instruction with
// the C line it came from (see fillListing).
//
// What each compiler contributes (see docs/c-compilers.md):
//
//   - cc65: `cc65` writes the assembly (with `-g`), `ca65` assembles it and
//     `ld65 --dbgfile` writes the file with the C lines, the functions and the
//     Lxxxx labels;
//   - llvm-mos: `mos-c64-clang -g` links the ELF file whose DWARF has the
//     lines and functions (and `-S` writes the assembly next to it);
//   - oscar64: `-g` writes the JSON debug file (.dbj) with lines, functions
//     and labels.
//
// The request names the compiler in Options["compiler"] ("cc65", "llvm-mos",
// "oscar64"; empty: the first one that is installed), the optimisation in
// Options["optimize"], the project folder in Options["root"] and its header
// folders in Options["include"]. The programs come from Tools only.
type C struct {
	Tools ToolSource
}

// ID implements Provider.
func (C) ID() string { return "c" }

// External implements Provider.
func (C) External() bool { return true }

// Handles implements Provider.
func (C) Handles(path string) bool { return strings.EqualFold(filepath.Ext(path), ".c") }

// Available lists the compilers that are set up.
func (c C) Available() []toolchain.Kind { return toolchain.AvailableCompilers(c.Tools.programs()) }

// Pick returns the compiler of a request.
func (c C) Pick(req Request) toolchain.Kind {
	if k, ok := toolchain.ParseCompiler(req.Options["compiler"]); ok {
		return k
	}
	if av := c.Available(); len(av) > 0 {
		return av[0]
	}
	return toolchain.CC65 // the error names the first one to set up
}

// Build implements Provider.
func (c C) Build(ctx context.Context, req Request) (*Listing, error) {
	return c.BuildWith(ctx, req, c.Pick(req))
}

// BuildWith previews the file with one named compiler.
func (c C) BuildWith(ctx context.Context, req Request, kind toolchain.Kind) (*Listing, error) {
	prog := c.Tools.programs()
	if err := toolchain.CheckCompiler(kind, prog); err != nil {
		mt := &MissingTool{Tool: string(kind), Hint: err.Error()}
		var cp *toolchain.CompilerProblem
		if errors.As(err, &cp) {
			mt.Part = cp.Part
		}
		return nil, mt
	}
	adapter, ok := toolchain.CompilerByKind(kind)
	if !ok {
		return nil, &MissingTool{Tool: string(kind), Hint: "unknown compiler"}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, err := newWorkDir()
	if err != nil {
		return nil, err
	}
	defer w.close()
	name := safeName(req.Entry, ".c")
	src, err := writeEntry(req, w.src, name)
	if err != nil {
		return nil, err
	}
	opt, _ := toolchain.ParseOptimize(req.Options["optimize"])
	out := filepath.Join(w.out, "prev.prg")
	plan, err := adapter.Plan(toolchain.Request{
		Root: w.root, Sources: []string{src}, Output: out, DebugInfo: true,
		FoldCase: project.FoldCase(), Machine: "c64", Optimize: opt, IncludeDirs: includeDirs(req),
	}, prog)
	if err != nil {
		return nil, err
	}
	run, runErr := toolchain.Run(ctx, plan, c.Tools.runOptions())

	l := &Listing{Tool: string(kind), Optimize: OptimizeName(req.Options["optimize"])}
	entryRel := "src/" + name
	m := toolchain.NewMapper(w.root, w.src, project.FoldCase())
	addDiags(l, toolchain.Diagnostics(adapter, run, m), entryRel, req.Entry)
	if runErr != nil {
		return nil, runErr
	}
	if !run.OK {
		if l.Errors == 0 {
			l.AddDiag(string(kind)+": "+firstLine(run.Output()), true)
		}
		return l, nil
	}

	a := plan.Artifacts
	b := newBuilder(w, w.src, []string{"out/prev.gen"})
	switch kind {
	case toolchain.CC65:
		loadFile(b, debuginfo.Ld65DbgFile, a.DebugInfo)
		loadFile(b, debuginfo.VICELabels, a.Labels) // the names of the library routines
	case toolchain.Oscar64:
		loadFile(b, debuginfo.Oscar64Debug, a.DebugInfo)
	case toolchain.LLVMMOS:
		loadFile(b, debuginfo.ELFDwarf, findELF(a.ELF, a.PRG))
	}
	load, mem, err := readPRG(a.PRG)
	if err != nil {
		return nil, err
	}
	if err := fillListing(ctx, l, b.Info(), load, mem, entryRel, req.Entry); err != nil {
		return nil, err
	}
	return l, nil
}

// findELF returns the ELF file llvm-mos left: the planned name, else the
// output name with ".elf".
func findELF(planned, prg string) string {
	for _, c := range []string{planned, strings.TrimSuffix(prg, filepath.Ext(prg)) + ".elf"} {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.Mode().IsRegular() {
			return c
		}
	}
	return planned
}

// OptimizeName is the name of an optimisation level of a request: "default",
// "none", "size" or "speed". The empty text means default; anything else is
// dropped to default, as the build does.
func OptimizeName(s string) string {
	if _, ok := toolchain.ParseOptimize(s); !ok || s == "" {
		return "default"
	}
	return s
}

// firstLine is the first line of a tool's output, cut to a sane length.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	if s == "" {
		return "failed"
	}
	return s
}
