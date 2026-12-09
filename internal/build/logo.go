package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
	"pagezero/internal/lang/logo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// buildLogo builds a Logo target: no compiler runs. The sources are
// checked (findings are warnings, they never block a build). The build
// writes a .d64 with the sources as SEQ text files (unit 9 of the run) and
// the Run that makes the IDE start the Language Disk and type the sources
// as command lines (see package guest and logo.Script).
func buildLogo(ctx context.Context, p *project.Project, t *project.Target, sources []string, output string, res *Result) error {
	res.Tool = "logo"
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
		for _, f := range logo.Check(data) {
			res.Diagnostics = append(res.Diagnostics, toolchain.Diagnostic{
				File: rel, Line: f.Line + 1, Col: f.Col + 1, Severity: toolchain.Warning, Message: f.Message,
				Tool: "logo", Key: f.Key, Arg: toolchain.PackArgs(f.Args),
			})
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	label := t.DiskName
	if label == "" {
		label = t.Name
	}
	img, run, probs := guest.BuildDisk(logo.Guest, label, srcs, t.Start)
	for _, pr := range probs {
		d := toolchain.Diagnostic{File: pr.Path, Severity: toolchain.Error, Message: pr.Msg, Tool: "logo", Key: pr.Key, Arg: pr.Arg}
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
