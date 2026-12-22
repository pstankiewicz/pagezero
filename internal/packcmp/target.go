package packcmp

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/fsutil"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

// Errors of BuildTarget.
var (
	ErrNoTarget    = errors.New("packcmp: no such target")
	ErrNotProgram  = errors.New("packcmp: the target does not write a machine-code program file")
	ErrBuildFailed = errors.New("packcmp: the build failed")
	ErrNoEntry     = errors.New("packcmp: the program has no SYS line and the target has no pack_start")
)

// Builder builds one target of a project (the IDE's own build, with its
// compilers and trust).
type Builder func(ctx context.Context, p *project.Project, target string) (*build.Result, error)

// Built is the unpacked program of a target, ready to compare.
type Built struct {
	// Program is the program file and Entry the address it starts at; Start
	// and HasStart are pack_start of the target.
	Program  string
	Entry    int
	Start    int
	HasStart bool
	// Options are the pack_options of the target for its own packer.
	Options map[string][]string
	// Cleanup removes the files of the build.
	Cleanup func()
}

// ComparableTarget reports whether the target writes a machine-code program
// file that can be packed and run: not a disk, cartridge or tape target, not
// BASIC (it has no entry point) and not a guest language that runs inside
// the emulator.
func ComparableTarget(t *project.Target) bool {
	switch t.Language {
	case project.LangDisk, project.LangCart, project.LangBASIC, project.LangSBASIC,
		project.LangForth, project.LangLogo, project.LangComal, project.LangPascal:
		return false
	}
	return strings.EqualFold(path.Ext(t.Output), ".prg") || t.Output == ""
}

// BuildTarget builds the target without its packer, into a folder of its own
// under the project's build folder (the packed program the user has stays as
// it is), and finds the entry point.
func BuildTarget(ctx context.Context, p *project.Project, name string, b Builder) (*Built, error) {
	t, ok := p.Target(name)
	if !ok {
		return nil, ErrNoTarget
	}
	if !ComparableTarget(t) {
		return nil, ErrNotProgram
	}
	const dir = "build/.pagezero-compare"
	cp := *p
	cp.Targets = append([]project.Target(nil), p.Targets...)
	for i := range cp.Targets {
		if cp.Targets[i].Name == t.Name {
			cp.Targets[i].Pack, cp.Targets[i].PackStart, cp.Targets[i].PackOptions = "", 0, nil
			cp.Targets[i].Output = dir + "/" + "compare.prg"
		}
	}
	abs := filepath.Join(p.Root, filepath.FromSlash(dir))
	cleanup := func() { _ = os.RemoveAll(abs) }
	res, err := b(ctx, &cp, t.Name)
	if err != nil {
		cleanup()
		return nil, err
	}
	if res == nil || !res.OK || res.Output == "" || !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		cleanup()
		return nil, ErrBuildFailed
	}
	out := &Built{Program: res.Output, Start: t.PackStart, HasStart: t.PackStart != 0, Cleanup: cleanup}
	if t.Pack != "" {
		out.Options = map[string][]string{t.Pack: t.PackOptions}
	}
	if out.HasStart {
		out.Entry = t.PackStart
		return out, nil
	}
	head, err := readHead(res.Output, 64)
	if err != nil {
		cleanup()
		return nil, err
	}
	addr, ok := toolchain.SysAddress(head)
	if !ok {
		cleanup()
		return nil, ErrNoEntry
	}
	out.Entry = addr
	return out, nil
}

func readHead(name string, n int) ([]byte, error) {
	f, err := fsutil.OpenRegular(name)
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
