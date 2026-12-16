package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Keys of the problems of a loader disk the UI translates.
const (
	KeySpindleNoTool = "bld_spindle_no_tool"
	KeySpindleNoDisk = "bld_spindle_no_disk"
	KeySpindleInput  = "bld_spindle_input"
	KeySpindleScript = "bld_spindle_script"
)

func spindleProblem(key, msg, arg string) toolchain.Diagnostic {
	return toolchain.Diagnostic{Severity: toolchain.Error, Tool: "spindle", Message: msg, Key: key, Arg: arg}
}

// ResolveSpindle finds spin from the user's settings (tools.spindle, or spin
// in PATH).
func ResolveSpindle(s settings.Settings) (string, *toolchain.Diagnostic) {
	p, err := settings.Resolve(s.Tools.Spindle, "spin")
	if err != nil {
		d := spindleProblem(KeySpindleNoTool, "Spindle (spin) was not found: locate it in the Tools window (Tools > Tools and Emulators) or put spin in PATH", "spindle")
		return "", &d
	}
	return p, nil
}

// buildTrackmo builds the targets the parts name, writes the load script of
// the loader into the output folder (never into the sources), runs the
// loader tool from the user's settings in the project folder and replaces the
// output with the disk it wrote. spin writes to a temporary file next to the
// output, so a failing or cancelled run leaves no half-written disk. The
// project names the loader, never the program.
func buildTrackmo(ctx context.Context, p *project.Project, t *project.Target, output string, opts Options, res *Result) error {
	res.Tool = "spindle"
	res.Loader = t.Loader
	prog, problem := ResolveSpindle(opts.Settings)
	if problem != nil {
		res.Diagnostics = append(res.Diagnostics, *problem)
		return nil
	}
	if err := confine(p, output); err != nil {
		return fmt.Errorf("build: %w", err)
	}

	var parts []toolchain.SpindlePart
	known := map[string]bool{}
	failed := false
	for _, pt := range t.Parts {
		sp := toolchain.SpindlePart{WithPrevious: pt.WithPrevious, Load: pt.Load, Offset: pt.Offset, Length: pt.Length}
		if pt.Target != "" {
			sub, err := Build(ctx, p, pt.Target, opts)
			if err != nil {
				return fmt.Errorf("build: part %q: %w", pt.Target, err)
			}
			res.Diagnostics = append(res.Diagnostics, sub.Diagnostics...)
			res.ToolOutput += sub.ToolOutput
			if !sub.OK {
				failed = true
				continue
			}
			if res.Debug == nil {
				res.Debug = sub.Debug
			}
			rel, ok := p.Rel(sub.Output)
			if !ok {
				return fmt.Errorf("build: part %q: %w", pt.Target, toolchain.NewKeyed("bld_outside", sub.Output, "%q is outside the project folder", sub.Output))
			}
			sp.Path = rel
		} else {
			abs, err := p.Resolve(pt.File)
			if err != nil {
				return fmt.Errorf("build: part %q: %w", pt.File, err)
			}
			if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() {
				res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
					Severity: toolchain.Error, Tool: "spindle", File: pt.File, Key: KeySpindleInput, Arg: pt.File,
					Message: fmt.Sprintf("%s is not a file", pt.File)})
				failed = true
				continue
			}
			sp.Path = pt.File
		}
		known[sp.Path] = true
		parts = append(parts, sp)
	}
	if failed {
		res.Debug = nil
		return nil
	}

	script, err := toolchain.SpindleScript(parts)
	if err != nil {
		res.Diagnostics = append(res.Diagnostics, spindleProblem(KeySpindleScript, err.Error(), err.Error()))
		return nil
	}
	dir := filepath.Dir(output)
	scriptPath := filepath.Join(dir, strings.TrimSuffix(filepath.Base(output), filepath.Ext(output))+".spin")
	if err := confine(p, scriptPath); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	rel, _ := p.Rel(scriptPath)
	if err := refuseLink(scriptPath, rel); err != nil {
		return err
	}
	if err := writeAtomic(scriptPath, []byte(script)); err != nil {
		return fmt.Errorf("build: %s: %w", rel, err)
	}
	tmp, err := fsutil.CreateTemp(dir, ".pagezero-spindle-*.d64", output)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	args := toolchain.SpindleArgs(toolchain.SpindleOptions{
		Script: scriptPath, Output: tmpName, Title: t.DiskName, DiskID: t.DiskID,
		Tracks40: t.Tracks == 40, Squeeze: t.Squeeze,
		Entry: t.Entry, Resident: t.ResidentPage, Buffer: t.BufferPage, ZeroPage: t.ZeroPage,
	})
	plan := toolchain.Plan{Steps: []toolchain.Command{{Path: prog, Args: args, Dir: p.Root, Tool: "spindle"}}}
	run, runErr := toolchain.Run(ctx, plan, toolchain.RunOptions{Timeout: opts.Timeout, MaxOutput: toolchain.SpindleOutputMax})
	res.ToolOutput += run.Output()
	res.Diagnostics = append(res.Diagnostics, toolchain.SpindleDiagnostics(run.Output(), known)...)
	if runErr != nil {
		return fmt.Errorf("build: %w", runErr)
	}
	if !run.OK {
		if !res.HasErrors() {
			res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{Severity: toolchain.Error, Tool: "spindle", Message: failureText(run)})
		}
		return nil
	}
	st, err := os.Stat(tmpName)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		res.Diagnostics = append(res.Diagnostics, spindleProblem(KeySpindleNoDisk, "Spindle did not write a disk", "spindle"))
		return nil
	}
	if st.Size() > maxDiskInput {
		return toolchain.NewKeyed("bld_input_big", "", "file is too big for a disk")
	}
	img, err := readLimited(tmpName)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	// What is reported is read back from the image; Spindle's own track
	// layout may not read as a plain disk, which is no error.
	if d, err := disk.Read(img); err == nil {
		res.Files, res.BlocksFree = len(d.Entries), d.FreeBlocks
	}
	if err := os.Rename(tmpName, output); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return replaceErr(t.Output, err)
		}
		return fmt.Errorf("build: %w", err)
	}
	res.OK = true
	res.Output = output
	res.Size = len(img)
	return nil
}
