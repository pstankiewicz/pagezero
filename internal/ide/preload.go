package ide

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/fsutil"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/vice/binmon"
)

// PreloadSpec names one thing a run puts into RAM before the program starts:
// the PRG a target builds, a PRG file of the project (a project-relative
// path), or bytes at an address (Data, with Address and Bytes: two hex digits
// per byte, separated by spaces). Exactly one of the three is set.
type PreloadSpec struct {
	Target  string
	File    string
	Data    bool
	Address int
	Bytes   string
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
		for _, it := range t.Preload {
			if it.Data {
				add(PreloadSpec{Data: true, Address: it.Address, Bytes: it.Bytes})
			} else {
				add(PreloadSpec{Target: it.Target})
			}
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
		case s.Data && (s.Target != "" || s.File != ""), s.Target != "" && s.File != "":
			return nil, preload.Err("preload_both", "a preload item is a target, a file or bytes, not more than one")
		case s.Data:
			b, err := preload.FromData(s.Address, s.Bytes)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, b)
			continue
		case s.Target != "":
			t, ok := p.Target(s.Target)
			if !ok {
				names := make([]string, 0, len(p.Targets))
				for _, x := range p.Targets {
					names = append(names, x.Name)
				}
				return nil, preload.Err("preload_no_target", "preload target %q does not exist (targets: %s)", clip(s.Target), strings.Join(names, ", "))
			}
			if strings.EqualFold(t.Name, self) {
				return nil, preload.Err("preload_self", "preload target %q is the target that runs; a program cannot preload itself", clip(s.Target))
			}
			name = t.Name
			out, err := build(t.Name)
			if err != nil {
				return nil, preload.Err("preload_target_failed", "preload target %q: %s", t.Name, clip(err.Error()))
			}
			path = out
			if !filepath.IsAbs(path) {
				abs, err := p.Resolve(filepath.ToSlash(path))
				if err != nil {
					return nil, preload.Err("preload_outside", "preload target %q: its output is not inside the project", t.Name)
				}
				path = abs
			}
		case s.File != "":
			rel := strings.ReplaceAll(s.File, `\`, "/")
			abs, err := p.Resolve(rel)
			if err != nil {
				return nil, preload.Err("preload_bad_file", "preload file %q is not a path inside the project", clip(s.File))
			}
			name, path = rel, abs
		default:
			return nil, preload.Err("preload_none", "a preload item needs a target, a file or bytes")
		}
		if !strings.EqualFold(filepath.Ext(path), ".prg") {
			return nil, preload.Err("preload_not_prg", "preload %s: only .prg files can be preloaded, not %s", name, clip(filepath.Ext(path)))
		}
		prg, err := fsutil.ReadCapped(path, maxPreloadFile)
		if err != nil {
			return nil, preload.Err("preload_read_failed", "preload %s: %s", name, clip(err.Error()))
		}
		b, err := preload.FromPRG(name, prg)
		if err != nil {
			return nil, err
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

// preloadStartWait bounds the wait for an autostart to load the program.
const preloadStartWait = 60 * time.Second

// startPreloaded starts the program through the monitor with blocks put into
// RAM after the autostart's reset (which sets RAM to VICE's start pattern):
// the autostart only loads the program, the blocks go in, and then RUN is
// typed. $2D/$2E (BASIC's end of program pointer) are zeroed first and the
// program is known to be loaded when they hold the end of the PRG, so a value
// left by an earlier run in a reused emulator, a soft reset or another RAM
// start pattern never passes for this load. A program of unknown range (a
// disk) is taken as loaded when the pointer is a sensible new value.
func startPreloaded(ctx context.Context, s Session, path string, blocks []preload.Block) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	_, end, known := outputRange(path)
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	// The check bytes go in while the CPU is held; Resume lets it go.
	if err := c.MemorySet(cctx, binmon.MemMain, 0, 0x2D, []byte{0, 0}, false); err != nil {
		return err
	}
	if err := c.Autostart(cctx, path, false); err != nil {
		return err
	}
	deadline := time.Now().Add(preloadStartWait)
	for {
		mctx, mcancel := context.WithTimeout(ctx, callTimeout)
		b, err := c.MemoryGet(mctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x2D, End: 0x2E})
		_ = c.Resume(mctx) // a monitor command stops the CPU until then
		mcancel()
		if err == nil && len(b) == 2 {
			v := int(b[0]) | int(b[1])<<8
			if known && v == end || !known && v > 0x0803 && b[1] >= 0x08 {
				break
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return preload.Err("preload_not_loaded", "the program was not loaded in time, so the preload was not written")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	wctx, wcancel := context.WithTimeout(ctx, callTimeout)
	defer wcancel()
	for _, b := range blocks {
		if err := c.MemorySet(wctx, binmon.MemMain, 0, b.Addr, b.Data, false); err != nil {
			return preload.Err("preload_write", "preload %s: %s", b.Name, clip(err.Error()))
		}
	}
	if err := c.KeyboardFeed(wctx, "RUN\r"); err != nil {
		return err
	}
	return c.Resume(wctx)
}

// outputRange is the load address and end of a PRG output; ok is false for
// any other file (a disk has no single range).
func outputRange(output string) (start, end int, ok bool) {
	if !strings.EqualFold(filepath.Ext(output), ".prg") {
		return 0, 0, false
	}
	f, err := fsutil.ReadCapped(output, maxPreloadFile)
	if err != nil {
		return 0, 0, false
	}
	return preload.PRGRange(f)
}
