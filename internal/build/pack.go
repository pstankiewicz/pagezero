package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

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

// knownPackerProgram is the Tools setting and the plain program name of a
// packer PageZero knows by ID; ok is false for any other ID.
func knownPackerProgram(s settings.Settings, id string) (setting, name string, ok bool) {
	switch id {
	case settings.ExomizerID:
		return s.Tools.Exomizer, "exomizer", true
	case settings.TSCrunchID:
		return s.Tools.TSCrunch, "tscrunch", true
	case settings.DaliID:
		return s.Tools.Dali, "dali", true
	case settings.ZX0ID:
		return s.Tools.ZX0, "zx0", true
	}
	return "", "", false
}

// ResolvePacker finds the program of a packer from the user's settings: the
// program of tools.<id> (or the plain name in PATH) for exomizer, tscrunch,
// dali and zx0, and the program of [packers.<id>] for another ID. The
// arguments of such a packer are returned too. It returns the problem to show
// when the packer is not set up.
func ResolvePacker(s settings.Settings, id string) (program string, args []string, problem *toolchain.Diagnostic) {
	if setting, name, ok := knownPackerProgram(s, id); ok {
		p, err := settings.Resolve(setting, name)
		if err != nil {
			var d toolchain.Diagnostic
			if id == settings.ExomizerID {
				d = packProblem(id, "bld_pack_no_exomizer",
					"exomizer was not found: locate it in the Tools window (Tools > Tools and Emulators) or put exomizer in PATH", "")
			} else {
				d = packProblem(id, "bld_pack_no_tool",
					fmt.Sprintf("%s was not found: locate it in the Tools window (Tools > Tools and Emulators) or put %s in PATH", id, id), id)
			}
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
	fillStart(&req, output)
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

// fillStart gives a packer that needs the start address (tscrunch, dali) the
// one of the SYS line of the program when the target gives none. A BASIC
// program has no machine-code start, so it needs pack_start (or exomizer).
func fillStart(req *toolchain.PackRequest, prg string) {
	if req.HasStart || req.Basic || !toolchain.NeedsStart(req.ID) {
		return
	}
	head, err := readHead(prg, 64)
	if err != nil {
		return
	}
	if addr, ok := toolchain.SysAddress(head); ok {
		req.Start, req.HasStart = addr, true
	}
}

// readHead reads at most n bytes from the start of a file.
func readHead(path string, n int) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	m, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:m], nil
}

// PackFileRequest asks PackFile to pack one program file.
type PackFileRequest struct {
	// ID is a packer of KnownPackers or "zx0" (data only) or a packer of the
	// settings.
	ID string
	// In is the PRG to pack and Out the file to write (absolute, different).
	In, Out string
	// Start and HasStart are pack_start; without it tscrunch and dali take
	// the SYS line of In and exomizer follows it itself.
	Start    int
	HasStart bool
	Options  []string
	Timeout  time.Duration
}

// PackFile packs the program file In into Out with the packer ID, for the
// comparison of packers: no project, no target. For "zx0" the result is raw
// data of the program without its load address (the reference compressor
// has no C64 decruncher). The problem, when not nil, says why the packer did
// not make a file (not installed, no start address, the tool failed, no
// output); raw tool output is in output. err is for what is not the
// packer's fault (a file that cannot be written, cancelling).
func PackFile(ctx context.Context, s settings.Settings, r PackFileRequest) (output string, problem *toolchain.Diagnostic, err error) {
	prog, args, problem := ResolvePacker(s, r.ID)
	if problem != nil {
		return "", problem, nil
	}
	in := r.In
	var zxData []byte
	if r.ID == toolchain.PackZX0 {
		data, err := fsutil.ReadRegular(r.In)
		if err != nil {
			return "", nil, err
		}
		if len(data) < 3 {
			d := packProblem(r.ID, "bld_pack_no_output", fmt.Sprintf("packer %q did not write a program", r.ID), r.ID)
			return "", &d, nil
		}
		zxData = data[2:]
	}
	// The packer works in a private folder next to Out (created with a
	// random name, mode 0700): its input copy and its output have names no
	// one else can plant, so no link can redirect a write. The output is
	// renamed over Out only when the packer succeeded, so a failure keeps
	// the old output.
	work, terr := os.MkdirTemp(filepath.Dir(r.Out), ".pagezero-pack-*")
	if terr != nil {
		return "", nil, terr
	}
	defer os.RemoveAll(work)
	if zxData != nil {
		in = filepath.Join(work, "in.bin")
		if err := os.WriteFile(in, zxData, 0o600); err != nil {
			return "", nil, err
		}
	}
	tmpOut := filepath.Join(work, "out"+filepath.Ext(r.Out))
	req := toolchain.PackRequest{ID: r.ID, In: in, Out: tmpOut, Start: r.Start, HasStart: r.HasStart,
		Options: r.Options, Program: prog, Args: args}
	fillStart(&req, r.In)
	plan, perr := toolchain.PlanPack(req, prog)
	if perr != nil {
		d := packProblem(r.ID, "bld_pack_no_start", perr.Error(), r.ID)
		return "", &d, nil
	}
	run, runErr := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: r.Timeout, MaxOutput: toolchain.PackOutputMax})
	output = run.Output()
	if runErr != nil {
		return output, nil, runErr
	}
	if !run.OK {
		msg := failureText(run)
		if ds := toolchain.PackDiagnostics(r.ID, output); len(ds) > 0 {
			msg = ds[0].Message
		}
		d := packProblem(r.ID, "", msg, r.ID)
		return output, &d, nil
	}
	st, serr := os.Stat(tmpOut)
	if serr != nil || !st.Mode().IsRegular() || st.Size() < 2 {
		d := packProblem(r.ID, "bld_pack_no_output", fmt.Sprintf("packer %q did not write a program", r.ID), r.ID)
		return output, &d, nil
	}
	if err := os.Rename(tmpOut, r.Out); err != nil {
		return output, nil, err
	}
	return output, nil, nil
}
