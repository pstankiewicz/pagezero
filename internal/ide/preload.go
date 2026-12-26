package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/vice/binmon"
)

// PreloadSpec names one thing a run puts into RAM before the program starts:
// the PRG a target builds, or a PRG file of the project (a project-relative
// path). Exactly one of the two is set.
type PreloadSpec struct {
	Target string
	File   string
}

// maxPreloadFile caps one preload file (a PRG covers 64 KiB at most).
const maxPreloadFile = 0x10000 + 2

// PreloadSpecs is what a run of target preloads: the targets named in its
// `preload` key, then extra, without repeats.
func PreloadSpecs(p *project.Project, target string, extra []PreloadSpec) []PreloadSpec {
	var out []PreloadSpec
	seen := map[PreloadSpec]bool{}
	add := func(s PreloadSpec) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if t, ok := p.Target(target); ok {
		for _, n := range t.Preload {
			add(PreloadSpec{Target: n})
		}
	}
	for _, s := range extra {
		add(s)
	}
	return out
}

// ResolvePreload turns specs into memory blocks. build builds a target and
// returns the path of its output (absolute, or relative to the project).
// self is the target that is run: it cannot preload itself. Every error
// names the item that caused it.
func ResolvePreload(ctx context.Context, p *project.Project, self string, specs []PreloadSpec, build func(target string) (string, error)) ([]preload.Block, error) {
	var blocks []preload.Block
	for _, s := range specs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var path, name string
		switch {
		case s.Target != "" && s.File != "":
			return nil, errors.New("a preload item names a target or a file, not both")
		case s.Target != "":
			t, ok := p.Target(s.Target)
			if !ok {
				names := make([]string, 0, len(p.Targets))
				for _, x := range p.Targets {
					names = append(names, x.Name)
				}
				return nil, fmt.Errorf("preload target %q does not exist (targets: %s)", clip(s.Target), strings.Join(names, ", "))
			}
			if strings.EqualFold(t.Name, self) {
				return nil, fmt.Errorf("preload target %q is the target that runs; a program cannot preload itself", clip(s.Target))
			}
			name = t.Name
			out, err := build(t.Name)
			if err != nil {
				return nil, fmt.Errorf("preload target %q: %s", t.Name, clip(err.Error()))
			}
			path = out
			if !filepath.IsAbs(path) {
				abs, err := p.Resolve(filepath.ToSlash(path))
				if err != nil {
					return nil, fmt.Errorf("preload target %q: its output is not inside the project", t.Name)
				}
				path = abs
			}
		case s.File != "":
			rel := strings.ReplaceAll(s.File, `\`, "/")
			abs, err := p.Resolve(rel)
			if err != nil {
				return nil, fmt.Errorf("preload file %q is not a path inside the project", clip(s.File))
			}
			name, path = rel, abs
		default:
			return nil, errors.New("a preload item needs a target or a file")
		}
		if !strings.EqualFold(filepath.Ext(path), ".prg") {
			return nil, fmt.Errorf("preload %s: only .prg files can be preloaded, not %s", name, clip(filepath.Ext(path)))
		}
		prg, err := fsutil.ReadCapped(path, maxPreloadFile)
		if err != nil {
			return nil, fmt.Errorf("preload %s: %s", name, clip(err.Error()))
		}
		b, err := preload.FromPRG(name, prg)
		if err != nil {
			return nil, fmt.Errorf("preload %w", err)
		}
		blocks = append(blocks, b)
	}
	return blocks, nil
}

// CheckPreload checks blocks against the program that runs (a PRG file; any
// other output has no known range and is not compared).
func CheckPreload(blocks []preload.Block, output, name string) error {
	start, end := 0, 0
	if strings.EqualFold(filepath.Ext(output), ".prg") {
		if f, err := fsutil.ReadCapped(output, maxPreloadFile); err == nil {
			if s, e, ok := preload.PRGRange(f); ok {
				start, end = s, e
			}
		}
	}
	return preload.Check(blocks, start, end, name)
}

// writePreload puts blocks into RAM through the monitor of a launched VICE.
func writePreload(ctx context.Context, s Session, blocks []preload.Block) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	for _, b := range blocks {
		cctx, cancel := context.WithTimeout(ctx, callTimeout)
		err := c.MemorySet(cctx, binmon.MemMain, 0, b.Addr, b.Data, false)
		cancel()
		if err != nil {
			return fmt.Errorf("preload %s: %w", b.Name, err)
		}
	}
	_ = c.Resume(ctx) // a monitor command stops the CPU until then
	return nil
}
