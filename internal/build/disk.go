package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// maxDiskInput bounds one data file read for a disk: more than any disk holds.
const maxDiskInput = 40 * 768 * 256

// buildDisk builds the programs of a disk target, then writes the .d64, .d71 or .d81 image
// with the built-in writer. A program that fails to build leaves its
// diagnostics in res and the previous image, if any, untouched. The image is written to a temporary
// file next to the output and renamed over it; an output that is a symbolic
// link is refused, never written through.
func buildDisk(ctx context.Context, p *project.Project, t *project.Target, output string, opts Options, res *Result) error {
	res.Tool = "disk"
	if err := refuseLink(output, t.Output); err != nil {
		return err
	}
	// The old image stays until a new one is renamed over it: a failed build
	// must not delete the last good disk. Success is proved by res.Output.

	if t.Loader != "" {
		return buildTrackmo(ctx, p, t, output, opts, res)
	}
	if t.TapeFormat() != "" {
		return buildTape(ctx, p, t, output, opts, res)
	}

	w, err := disk.New(disk.Options{Name: t.DiskName, ID: t.DiskID, Tracks: t.Tracks, Format: t.DiskFormat(), ErrorInfo: t.ErrorInfo, Interleave: t.Interleave})
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	failed := false
	for _, pr := range t.Programs {
		sub, err := Build(ctx, p, pr.Target, opts)
		if err != nil {
			return fmt.Errorf("build: program %q: %w", pr.Target, err)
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
		data, err := readLimited(sub.Output)
		if err != nil {
			return fmt.Errorf("build: program %q: %w", pr.Target, err)
		}
		if err := w.AddInterleave(pr.Name, disk.PRG, data, pr.Interleave); err != nil {
			res.addDiskError(pr.Target, err)
			failed = true
		}
	}
	if failed {
		res.Debug = nil
		return nil
	}
	for _, f := range t.Files {
		abs, err := p.Resolve(f.Path)
		if err != nil {
			return fmt.Errorf("build: file %q: %w", f.Path, err)
		}
		data, err := readLimited(abs)
		if err != nil {
			return fmt.Errorf("build: file %q: %w", f.Path, err)
		}
		typ, _ := disk.ParseType(f.Type)
		if err := w.AddInterleave(f.Name, typ, data, f.Interleave); err != nil {
			res.addDiskError(f.Path, err)
			return nil
		}
	}
	img, err := w.Image()
	if err != nil {
		res.addDiskError(t.Output, err)
		return nil
	}
	// Read the image back: what we report is what is on the disk.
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
	return nil
}

// refuseLink fails when the path is a symbolic link.
func refuseLink(abs, rel string) error {
	st, err := os.Lstat(abs)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("build: %w", err)
	case st.Mode()&os.ModeSymlink != 0:
		return toolchain.NewKeyed("bld_symlink", rel, "build: %s is a symbolic link: not written through (delete it)", rel)
	case !st.Mode().IsRegular():
		return toolchain.NewKeyed("bld_not_regular", rel, "build: %s is not a regular file", rel)
	}
	return nil
}

// readLimited reads a regular file of a bounded size.
func readLimited(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if errors.Is(err, fsutil.ErrNotRegular) {
		return nil, toolchain.NewKeyed("bld_input_regular", "", "not a regular file")
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, toolchain.NewKeyed("bld_input_regular", "", "not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDiskInput+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDiskInput {
		return nil, toolchain.NewKeyed("bld_input_big", "", "file is too big for a disk")
	}
	return data, nil
}

// writeAtomic writes data to a temporary file in the same folder and renames
// it over path, so a reader never sees a half-written image.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".pagezero-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}
