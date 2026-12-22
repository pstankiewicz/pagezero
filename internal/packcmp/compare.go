package packcmp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/fsutil"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Status is how one packer did.
type Status uint8

// The outcomes of a packer in the comparison.
const (
	// OK: the packer made a program that was run until its entry point.
	OK Status = iota
	// DataOnly: the packer makes raw data (zx0); its size is shown, there
	// is nothing to run.
	DataOnly
	// Missing: the packer is not installed (Detail names it).
	Missing
	// Failed: the packer or the run failed (Detail has the reason).
	Failed
	// Timeout: the packed program did not reach its entry point in time.
	Timeout
)

// IDs lists the packers of the comparison in the order the result shows
// them: those that make self-extracting programs, then the data-only ones.
func IDs() []string {
	return append(append([]string(nil), toolchain.KnownPackers...), toolchain.PackZX0)
}

// SFX reports whether the packer of the ID makes a program that runs.
func SFX(id string) bool { return id != toolchain.PackZX0 }

// Row is the result for one packer.
type Row struct {
	ID     string
	Status Status
	// Size is the size of the packed file and Percent the part of the
	// original program file it is (100 = no gain).
	Size    int
	Percent float64
	// Cycles and Frames (PAL) are the unpacking time (OK only).
	Cycles uint64
	Frames float64
	// Differs: the memory after unpacking differs from the original.
	Differs bool
	// Detail is the key of a missing tool or the text a tool printed
	// (capped, without control characters), for Failed.
	Detail string
	// Key is the i18n key of the problem, when PageZero found it itself.
	Key string
}

// Input is what to compare.
type Input struct {
	Settings settings.Settings
	// Program is the unpacked program file (absolute path).
	Program string
	// Entry is the address the program starts at; Start and HasStart are
	// pack_start of the target.
	Entry    int
	Start    int
	HasStart bool
	// Options are the options of the target for the packer of its pack key.
	Options map[string][]string
	// Dir is an empty folder for the packed files ("" makes a temporary one
	// that is removed afterwards).
	Dir string
	// MaxCycles bounds the unpacking (0: DefaultMaxCycles); Timeout the
	// packer (0: the toolchain default).
	MaxCycles uint64
	Timeout   time.Duration
}

const maxDetail = 200

// Compare packs the program with every packer of IDs in turn and measures
// the unpacking. progress, when not nil, is called before each packer with
// the number done, the total and the ID. A cancelled ctx ends it early with
// ctx's error and the rows made so far.
func Compare(ctx context.Context, in Input, progress func(done, total int, id string)) ([]Row, error) {
	orig, err := fsutil.ReadRegular(in.Program)
	if err != nil {
		return nil, err
	}
	if len(orig) < 3 {
		return nil, ErrBadProgram
	}
	dir := in.Dir
	if dir == "" {
		dir, err = os.MkdirTemp("", "pagezero-packers-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
	}
	ids := IDs()
	var rows []Row
	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			return rows, err
		}
		if progress != nil {
			progress(i, len(ids), id)
		}
		row, err := one(ctx, in, dir, id, orig)
		if err != nil {
			return rows, err
		}
		rows = append(rows, row)
	}
	if progress != nil {
		progress(len(ids), len(ids), "")
	}
	return rows, nil
}

func one(ctx context.Context, in Input, dir, id string, orig []byte) (Row, error) {
	row := Row{ID: id}
	if _, _, problem := build.ResolvePacker(in.Settings, id); problem != nil {
		row.Status = Missing
		return row, nil
	}
	out := filepath.Join(dir, id+".prg")
	req := build.PackFileRequest{ID: id, In: in.Program, Out: out, Start: in.Start, HasStart: in.HasStart,
		Options: in.Options[id], Timeout: in.Timeout}
	_, problem, err := build.PackFile(ctx, in.Settings, req)
	if ctx.Err() != nil {
		return row, ctx.Err()
	}
	if err != nil {
		row.Status, row.Detail = Failed, clip(err.Error())
		return row, nil
	}
	if problem != nil {
		row.Status, row.Key, row.Detail = Failed, problem.Key, clip(problem.Message)
		if problem.Key == "bld_pack_no_tool" || problem.Key == "bld_pack_no_exomizer" {
			row.Status, row.Detail = Missing, ""
		}
		return row, nil
	}
	packed, err := fsutil.ReadRegular(out)
	if err != nil {
		row.Status, row.Detail = Failed, clip(err.Error())
		return row, nil
	}
	row.Size = len(packed)
	row.Percent = float64(len(packed)) * 100 / float64(len(orig))
	if !SFX(id) {
		row.Status = DataOnly
		return row, nil
	}
	m, err := Measure(ctx, packed, orig, in.Entry, in.MaxCycles)
	switch {
	case err == nil:
		row.Cycles, row.Frames, row.Differs = m.Cycles, float64(m.Cycles)/CyclesPerFramePAL, m.Differs
	case errors.Is(err, ErrTimeout):
		row.Status = Timeout
	case ctx.Err() != nil:
		return row, ctx.Err()
	default:
		row.Status, row.Detail = Failed, clip(err.Error())
		switch {
		case errors.Is(err, ErrNoSys):
			row.Key = "pc_err_nosys"
		case errors.Is(err, ErrJammed):
			row.Key = "pc_err_jam"
		}
	}
	return row, nil
}

func clip(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	if len(s) > maxDetail {
		s = s[:maxDetail]
	}
	return strings.TrimSpace(s)
}
