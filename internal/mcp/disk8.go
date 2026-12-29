package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// maxDiskImage bounds a disk image a game test copies (a .d81 is 819200
// bytes, with error info 822400).
const maxDiskImage = 2 << 20

// targetDrive8 resolves the drive 8 a run of target gets: what the call asks
// (ask) or else the target's disk8 and drive8 keys. A disk target it names
// is built. output is the program that runs (its own disk, when it is one,
// cannot be mixed with another).
func (s *Server) targetDrive8(ctx context.Context, p *project.Project, target string, ask ide.DriveSpec, output string) (ide.Drive8, *toolResult) {
	spec := ide.EffectiveDrive(p, target, ask)
	if !spec.Any() {
		return ide.Drive8{}, nil
	}
	d, err := ide.ResolveDrive8(ctx, p, target, spec, func(name string) (string, error) {
		w, r := s.openWith(ctx, name)
		if r != nil {
			return "", errors.New(r.text)
		}
		doc := w.Build(false)
		if !doc.OK {
			return "", fmt.Errorf("it does not build (%d problems)", len(doc.Problems))
		}
		return doc.Output, nil
	})
	if err == nil && project.IsDiskImageExt(filepath.Ext(output)) {
		if _, abs, perr := projectPath(p.Root, output); perr == nil {
			err = d.CheckOwnDrive(abs)
		}
	}
	if err != nil {
		return ide.Drive8{}, errResult(cli.OneLine(err.Error(), 400))
	}
	return d, nil
}

// copyDisk copies the disk image at src into a new temporary folder, so a
// game test that writes to its disk leaves the project's image alone and
// every replay starts from the same disk. cleanup removes the copy.
func copyDisk(src string) (dst string, cleanup func(), err error) {
	data, err := fsutil.ReadCapped(src, maxDiskImage)
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp("", "pagezero-disk8-")
	if err != nil {
		return "", nil, err
	}
	dst = filepath.Join(dir, "disk8"+filepath.Ext(src))
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	return dst, func() { _ = os.RemoveAll(dir) }, nil
}
