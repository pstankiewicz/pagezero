package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// buildPascal builds a Pascal target. No compiler runs. The sources are
// checked (findings are warnings, they never block a build). Dialect
// "oxford" (the default) writes a .d64 with the source as a SEQ text file
// (unit 9 of the run) and the Run that makes the IDE start the Oxford Pascal
// disk and type the program into its editor (see package guest and
// pascal.Guest). Dialect "pascal64" is editor only: the build reports that
// there is nothing to run, after the checks, and writes no image (the
// compiler of Pascal 64 reads a BASIC program from a disk it asks for by
// name, which PageZero cannot drive).
func buildPascal(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string, res *Result) error {
	res.Tool = "pascal"
	dialect := t.Dialect
	if dialect == "" {
		dialect = pascal.Oxford
	}
	if err := refuseLink(output, t.Output); err != nil {
		return err
	}
	if err := os.Remove(output); err != nil && !errors.Is(err, os.ErrNotExist) {
		return replaceErr(t.Output, err)
	}
	var srcs []guest.Source
	for i, abs := range sources {
		data, err := readLimited(abs)
		if err != nil {
			return fmt.Errorf("build: source %q: %w", t.Sources[i], err)
		}
		rel := filepath.ToSlash(t.Sources[i])
		srcs = append(srcs, guest.Source{Path: rel, Data: data})
		for _, f := range pascal.CheckDialect(data, dialect) {
			res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
				File: rel, Line: f.Line + 1, Col: f.Col + 1, Severity: toolchain.Warning, Message: f.Message,
				Tool: "pascal", Key: f.Key, Arg: toolchain.PackArgs(f.Args),
			})
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if dialect == pascal.Pascal64 {
		res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
			File: project.FileName, Severity: toolchain.Error, Tool: "pascal", Key: "bld_pas_no_run",
			Message: "Pascal 64 has no run support in PageZero: the editor checks the source, but the compiler runs only on a real C64 or in VICE by hand",
		})
		return nil
	}
	label := t.DiskName
	if label == "" {
		label = t.Name
	}
	img, run, probs := guest.BuildDisk(pascal.Guest, label, srcs, "")
	for _, pr := range probs {
		d := toolchain.Diagnostic{File: pr.Path, Severity: toolchain.Error, Message: pr.Msg, Tool: "pascal", Key: pr.Key, Arg: pr.Arg}
		if d.File == "" {
			d.File = project.FileName
		}
		res.Diagnostics = append(res.Diagnostics, d)
	}
	if len(probs) > 0 {
		return nil
	}
	d, err := disk.Read(img)
	if err != nil {
		return fmt.Errorf("build: internal error, the image does not read back: %w", err)
	}
	if err := writeAtomic(output, img); err != nil {
		return fmt.Errorf("build: %s: %w", t.Output, err)
	}
	res.OK = true
	res.Output = output
	res.Size = len(img)
	res.Files = len(d.Entries)
	res.BlocksFree = d.FreeBlocks
	res.Guest = &run
	return nil
}
