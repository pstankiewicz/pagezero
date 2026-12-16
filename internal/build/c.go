package build

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// buildC builds a C target: it picks the compiler, plans and runs it, and
// parses the messages. The sources may mix C and assembly files; what a
// compiler does with the assembly ones is the adapter's business (cc65
// assembles them with ca65, llvm-mos hands them to clang, oscar64 refuses
// them).
func buildC(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string,
	defines map[string]int64, debug bool, opts Options, res *Result) error {

	programs := opts.Programs
	if programs == nil {
		pr := ResolvePrograms(opts.Settings)
		programs = &pr
	}
	kind, err := chooseCompiler(t, opts.Settings, *programs)
	if err != nil {
		return err
	}
	if p.Machine == "x16" && (t.Compiler == "" || t.Compiler == "auto") {
		// cc65 is the one C compiler checked against the Commander X16.
		kind = toolchain.CC65
	}
	if kind == toolchain.CC65 && opts.vars != nil && opts.vars.CC65Asm != "" {
		// The generated file that defines the variables of vars.toml.
		if abs, err := p.Resolve(opts.vars.CC65Asm); err == nil && !slices.Contains(sources, abs) {
			sources = append(slices.Clone(sources), abs)
		}
	}
	adapter, _ := toolchain.CompilerByKind(kind)
	if err := toolchain.CheckCompiler(kind, *programs); err != nil {
		return fmt.Errorf("%w: %w", ErrCompilerMissing, err)
	}
	for _, s := range sources {
		if toolchain.ClassifySource(s) == toolchain.SrcOther {
			return toolchain.NewKeyed("bld_not_c_source", filepath.Base(s), "build: %q is not a C or assembly source (.c, .cc, .cpp, .cxx, .s, .asm, .a65); headers are found through #include, do not list them as sources", filepath.Base(s))
		}
	}
	opt, ok := toolchain.ParseOptimize(t.Optimize)
	if !ok {
		return toolchain.NewKeyed("bld_optimize", fmt.Sprintf("%q", t.Optimize), "build: unknown optimization %q", t.Optimize)
	}
	incs := make([]string, len(t.IncludeDirs))
	for i, d := range t.IncludeDirs {
		abs, err := p.Resolve(d)
		if err != nil {
			return fmt.Errorf("build: include folder %q: %w", d, err)
		}
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			return toolchain.NewKeyed("bld_include_dir", fmt.Sprintf("%q", d), "build: include folder %q is not a folder", d)
		}
		incs[i] = abs
	}

	req := toolchain.Request{
		Root: p.Root, Sources: sources, Output: output, Defines: defines,
		DebugInfo: debug, FoldCase: project.FoldCase(),
		Machine: p.Machine, Optimize: opt, IncludeDirs: incs,
	}
	plan, err := adapter.Plan(req, *programs)
	if err != nil {
		return fmt.Errorf("build: %s: %w", adapter.Name(), err)
	}
	for _, f := range append(artifactPaths(plan.Artifacts), plan.Dirs...) {
		if err := confine(p, f); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	res.Tool = string(kind)
	res.Artifacts = plan.Artifacts

	run, err := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout})
	res.ToolOutput = run.Output()
	m := toolchain.NewMapper(p.Root, filepath.Dir(sources[0]), project.FoldCase())
	res.Diagnostics = toolchain.Diagnostics(adapter, run, m)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if !run.OK && !res.HasErrors() {
		res.addError(failureText(run))
	}
	if run.OK && kind == toolchain.LLVMMOS {
		res.Artifacts.ELF = findELF(res.Artifacts.ELF, output)
	}
	return nil
}

// findELF returns the ELF file llvm-mos left: the planned name if it is
// there, else <output without extension>.elf, else "".
func findELF(planned, output string) string {
	for _, c := range []string{planned, strings.TrimSuffix(output, filepath.Ext(output)) + ".elf"} {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.Mode().IsRegular() {
			return c
		}
	}
	return ""
}

// chooseCompiler picks the C compiler: the target's, else the user's default
// from the settings, else the first one that is installed.
func chooseCompiler(t *project.Target, s settings.Settings, p toolchain.Programs) (toolchain.Kind, error) {
	if t.Compiler != "" && t.Compiler != "auto" {
		k, ok := toolchain.ParseCompiler(t.Compiler)
		if !ok {
			return "", toolchain.NewKeyed("bld_compiler", fmt.Sprintf("%q", t.Compiler), "build: unknown compiler %q", t.Compiler)
		}
		return k, nil
	}
	if d := s.Tools.DefaultCompiler; d != "" && d != "auto" {
		if k, ok := toolchain.ParseCompiler(d); ok {
			return k, nil
		}
	}
	if av := toolchain.AvailableCompilers(p); len(av) > 0 {
		return av[0], nil
	}
	return "", &toolchain.Keyed{Key: "bld_no_c_compiler", Msg: fmt.Sprintf("%v: no C compiler found (set tools.cc65, tools.llvm_mos or tools.oscar64 in the settings)", ErrNoCompiler), Cause: ErrNoCompiler}
}
