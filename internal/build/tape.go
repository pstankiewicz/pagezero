package build

import (
	"context"
	"fmt"

	"pagezero/internal/disk"
	"pagezero/internal/project"
)

// tapeSink is what buildTape writes into: a .t64 or a .tap.
type tapeSink interface {
	add(name, prg []byte) error
	bytes() ([]byte, error)
}

type t64Sink struct{ t *disk.Tape }

func (s t64Sink) add(name, prg []byte) error { _, err := s.t.AddFile(name, prg); return err }
func (s t64Sink) bytes() ([]byte, error)     { return s.t.Bytes(), nil }

type tapSink struct{ w *disk.TapWriter }

func (s tapSink) add(name, prg []byte) error { return s.w.AddFile(name, prg) }
func (s tapSink) bytes() ([]byte, error)     { return s.w.Bytes() }

// buildTape builds the programs of a tape target, then writes the .t64 or
// .tap with the built-in writers. Like buildDisk it leaves no output behind
// when a program fails, and the output is written through a temporary file.
// Only PRG files go on a tape. The caller has refused a link at the output
// and removed a stale one.
func buildTape(ctx context.Context, p *project.Project, t *project.Target, output string, opts Options, res *Result) error {
	res.Tool = "tape"
	var sink tapeSink
	switch t.TapeFormat() {
	case "t64":
		name, err := disk.TapeName(t.DiskName)
		if err != nil {
			return fmt.Errorf("build: %w", err)
		}
		tp, err := disk.NewT64(name)
		if err != nil {
			return fmt.Errorf("build: %w", err)
		}
		sink = t64Sink{tp}
	default:
		sink = tapSink{disk.NewTapWriter(disk.TapOptions{NTSC: t.TapeNTSC})}
	}
	failed := false
	put := func(what, name string, data []byte) bool {
		pn, err := disk.FileName(name)
		if err == nil {
			err = sink.add(pn, data)
		}
		if err != nil {
			res.addDiskError(what, err)
			return false
		}
		return true
	}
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
		if !put(pr.Target, pr.Name, data) {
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
		if !put(f.Path, f.Name, data) {
			return nil
		}
	}
	img, err := sink.bytes()
	if err != nil {
		res.addDiskError(t.Output, err)
		return nil
	}
	// Read the file back: what we report is what is on the tape.
	v, err := disk.Load(t.Output, img)
	if err != nil {
		return fmt.Errorf("build: internal error, the tape does not read back: %w", err)
	}
	ents, _ := v.Entries()
	if err := writeAtomic(output, img); err != nil {
		return fmt.Errorf("build: %s: %w", t.Output, err)
	}
	res.OK = true
	res.Output = output
	res.Size = len(img)
	res.Files = len(ents)
	return nil
}
