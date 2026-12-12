package build

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// packerLabel is the label of the packer in diagnostics.
func packerLabel(id string) string { return id }

// packProblem is an error that PageZero reports itself about a packing step.
func packProblem(id, key, msg, arg string) toolchain.Diagnostic {
	return toolchain.Diagnostic{Severity: toolchain.Error, Tool: packerLabel(id), Message: msg, Key: key, Arg: arg}
}

// ResolvePacker finds the program of a packer from the user's settings: the
// program of tools.exomizer (or "exomizer" in PATH) for exomizer, and the
// program of [packers.<id>] for another ID. The arguments of such a packer are
// returned too. It returns the problem to show when the packer is not set up.
func ResolvePacker(s settings.Settings, id string) (program string, args []string, problem *toolchain.Diagnostic) {
	if id == settings.ExomizerID {
		p, err := settings.Resolve(s.Tools.Exomizer, "exomizer")
		if err != nil {
			d := packProblem(id, "bld_pack_no_exomizer",
				"exomizer was not found: set tools.exomizer in the settings or put exomizer in PATH", "")
			return "", nil, &d
		}
		return p, nil, nil
	}
	pk, ok := s.Packers[id]
	if !ok || pk.Program == "" {
		d := packProblem(id, "bld_pack_unknown",
			fmt.Sprintf("packer %q is not set up: add [packers.%s] with a program to the settings", id, id), id)
		return "", nil, &d
	}
	p, err := settings.Resolve(pk.Program, "")
	if err != nil {
		d := packProblem(id, "bld_pack_bad_program",
			fmt.Sprintf("the program of packer %q was not found: %v", id, err), id)
		return "", nil, &d
	}
	return p, pk.Args, nil
}

// packStep packs the PRG a build wrote. It runs after a successful build; a
// failure becomes a diagnostic and clears res.OK, and the unpacked PRG stays
// where it was. The packer writes a temporary file next to the output that
// replaces the output only when it is a sane PRG, so a failing packer cannot
// leave a half-written program. res.PackedFrom and res.PackedTo are the sizes
// before and after.
func packStep(ctx context.Context, p *project.Project, t *project.Target, lang project.Language, output string, opts Options, res *Result) error {
	prog, args, problem := ResolvePacker(opts.Settings, t.Pack)
	if problem != nil {
		res.Diagnostics = append(res.Diagnostics, *problem)
		res.OK = false
		return nil
	}
	if err := confine(p, output); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	dir := filepath.Dir(output)
	tmp, err := fsutil.CreateTemp(dir, ".pagezero-pack-*.prg", output)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	req := toolchain.PackRequest{
		ID: t.Pack, In: output, Out: tmpName,
		Start: t.PackStart, HasStart: t.PackStart != 0,
		Basic:   lang == project.LangBASIC || lang == project.LangSBASIC,
		Options: t.PackOptions, Program: prog, Args: args,
	}
	plan, err := toolchain.PlanPack(req, prog)
	if err != nil {
		d := packProblem(t.Pack, "bld_pack_no_start", err.Error(), t.Pack)
		res.Diagnostics = append(res.Diagnostics, d)
		res.OK = false
		return nil
	}
	before := res.Size
	run, runErr := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout, MaxOutput: toolchain.PackOutputMax})
	res.ToolOutput += run.Output()
	res.Diagnostics = append(res.Diagnostics, toolchain.PackDiagnostics(t.Pack, run.Output())...)
	if runErr != nil {
		return fmt.Errorf("build: %w", runErr)
	}
	if !run.OK {
		if !res.HasErrors() {
			res.addPackError(t.Pack, failureText(run))
		}
		res.OK = false
		return nil
	}
	st, err := os.Stat(tmpName)
	switch {
	case err != nil || !st.Mode().IsRegular() || st.Size() < 2:
		res.Diagnostics = append(res.Diagnostics, packProblem(t.Pack, "bld_pack_no_output",
			fmt.Sprintf("packer %q did not write a program", t.Pack), t.Pack))
		res.OK = false
		return nil
	case st.Size() > maxPRG:
		res.Diagnostics = append(res.Diagnostics, packProblem(t.Pack, "bld_pack_big",
			fmt.Sprintf("the packed program is %d bytes, more than a PRG file can be (%d)", st.Size(), maxPRG), fmt.Sprint(st.Size())))
		res.OK = false
		return nil
	}
	if err := os.Rename(tmpName, output); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	finishOutput(res, output)
	if !res.OK {
		return nil
	}
	res.PackTool = t.Pack
	res.PackedFrom, res.PackedTo = before, res.Size
	if res.PackedTo >= res.PackedFrom {
		res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
			Severity: toolchain.Warning, Tool: t.Pack, Key: "bld_pack_bigger",
			Arg:     toolchain.PackArgs([]string{fmt.Sprint(res.PackedFrom), fmt.Sprint(res.PackedTo)}),
			Message: fmt.Sprintf("packing made the program bigger (%d to %d bytes)", res.PackedFrom, res.PackedTo),
		})
	}
	return nil
}

func (r *Result) addPackError(id, msg string) {
	r.Diagnostics = append(r.Diagnostics, toolchain.Diagnostic{Severity: toolchain.Error, Message: msg, Tool: packerLabel(id)})
}
