package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/debuginfo"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// KeyTrseNoProgram is the key of the problem "trse was not found"; the UI
// translates it (see Diagnostic.Key).
const KeyTrseNoProgram = "trse_no_program"

// ErrNeedsTrustTRSE is ErrNeedsTrust for TRSE: its @execute directive runs
// programs a source names, so it builds only in a folder the user trusts.
var ErrNeedsTrustTRSE error = needsTrustTRSE{}

type needsTrustTRSE struct{}

func (needsTrustTRSE) Error() string {
	return "TRSE can run programs a source names and this folder is not trusted"
}

func (needsTrustTRSE) Is(t error) bool { return t == ErrNeedsTrust }

// trseSystems maps a project machine to the "system" TRSE builds for.
var trseSystems = map[string]string{"": "C64", "c64": "C64", "vic20": "VIC20", "plus4": "PLUS4", "c128": "C128"}

// ResolveTrse finds the trse program: tools.trse of the settings, then PATH.
func ResolveTrse(s settings.Settings) (toolchain.TrseTools, *toolchain.Diagnostic) {
	p, err := settings.Resolve(s.Tools.Trse, "trse")
	if err != nil {
		return toolchain.TrseTools{}, &toolchain.Diagnostic{Severity: toolchain.Error, Tool: "trse", Key: KeyTrseNoProgram,
			Message: "trse (Turbo Rascal SE) was not found: locate it in the Tools window (Tools > Tools and Emulators) or put trse in PATH"}
	}
	return toolchain.TrseTools{Trse: p}, nil
}

// trseProjectFile picks the .trse project file: the first one in the project
// folder, or one written into the output folder from the machine's defaults.
func trseProjectFile(p *project.Project, output string) (path string, written bool, err error) {
	if ents, err := os.ReadDir(p.Root); err == nil {
		var names []string
		for _, e := range ents {
			if e.Type().IsRegular() && strings.EqualFold(filepath.Ext(e.Name()), ".trse") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		if len(names) > 0 {
			return filepath.Join(p.Root, names[0]), false, nil
		}
	}
	sys, ok := trseSystems[p.Machine]
	if !ok {
		return "", false, toolchain.NewKeyed("bld_c64_only", "trse", "build: TRSE builds are for the C64, VIC-20, Plus/4 and C128 here, not for %q", p.Machine)
	}
	text := strings.Replace(toolchain.TrseProjectText(), "system = C64", "system = "+sys, 1)
	path = strings.TrimSuffix(output, filepath.Ext(output)) + ".trse"
	if err := confine(p, path); err != nil {
		return "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", false, fmt.Errorf("build: %w", err)
	}
	if err := fsutil.WriteAtomic(path, 0o644, func(w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	}); err != nil {
		return "", false, fmt.Errorf("build: %w", err)
	}
	return path, true, nil
}

// buildTrse compiles a .ras target with TRSE.
func buildTrse(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string,
	opts Options, res *Result) error {

	res.Tool = "trse"
	if len(sources) != 1 {
		return oneSourceErr("TRSE", t.Name, len(sources))
	}
	if !opts.Trusted {
		return ErrNeedsTrustTRSE
	}
	tools := opts.TrseTools
	if tools == nil {
		tl, problem := ResolveTrse(opts.Settings)
		if problem != nil {
			res.Diagnostics = []toolchain.Diagnostic{*problem}
			return nil
		}
		tools = &tl
	}
	prj, _, err := trseProjectFile(p, output)
	if err != nil {
		return err
	}
	ini := filepath.Join(filepath.Dir(output), "trse.ini")
	if err := confine(p, ini); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(ini), 0o755); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if err := fsutil.WriteAtomic(ini, 0o644, func(w io.Writer) error {
		_, err := io.WriteString(w, toolchain.TrseSettingsText())
		return err
	}); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	plan, files, err := toolchain.PlanTrse(toolchain.TrseRequest{
		Root: p.Root, Source: sources[0], Output: output, ProjectFile: prj, Settings: ini,
	}, *tools)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %v", ErrToolMissing, err)
		}
		res.addError(err.Error())
		return nil
	}
	for _, f := range append(artifactPaths(plan.Artifacts), append(plan.Dirs, files.Prg, files.Asm, files.Sym)...) {
		if err := confine(p, f); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	res.Artifacts = plan.Artifacts
	// A stale file must not pass for this build's output.
	for _, f := range []string{files.Prg, files.Asm, files.Sym} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return replaceErr(filepath.Base(f), err)
		}
	}
	run, runErr := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout})
	res.ToolOutput = run.Output()
	m := toolchain.NewMapper(p.Root, p.Root, project.FoldCase())
	mainRel, _ := p.Rel(sources[0])
	for _, st := range run.Steps {
		if !st.Skipped {
			res.Diagnostics = append(res.Diagnostics, toolchain.TrseParse(st.Output, m, mainRel)...)
		}
	}
	if runErr != nil {
		return fmt.Errorf("build: %w", runErr)
	}
	if !run.OK && !res.HasErrors() {
		res.addError(failureText(run))
	}
	if run.OK && !res.HasErrors() {
		if err := toolchain.FinishTrse(files, output); err != nil {
			res.addError(err.Error())
		}
	}
	return nil
}

// trseDebugInfo reads the label file TRSE wrote (output_debug_symbols): it
// maps names to addresses; TRSE gives no source lines, so a build has
// labels but no line breakpoints.
func trseDebugInfo(p *project.Project, a toolchain.Artifacts, dir string) *debuginfo.Info {
	b := debuginfo.NewBuilder(DebugResolver(p, dir))
	if err := confine(p, a.Labels); err != nil {
		b.Warn(filepath.Base(a.Labels) + ": " + err.Error())
		return b.Info()
	}
	if _, err := os.Stat(a.Labels); err == nil {
		b.LoadFile(debuginfo.VICELabels, a.Labels)
	}
	return b.Info()
}
