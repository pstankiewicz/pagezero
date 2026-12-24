package music

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/fsutil"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// ErrNoSidreloc is returned when the sidreloc program is not set up: not in
// the user's settings (tools.sidreloc) and not in PATH.
var ErrNoSidreloc = errors.New("music: sidreloc is not set up")

// RelocTimeout bounds one run of sidreloc.
const RelocTimeout = 60 * time.Second

// RelocResult is what a relocation made.
type RelocResult struct {
	// Out is the absolute path of the new file; Info describes it.
	Out  string
	Info *Info
	// Output is what sidreloc printed (bounded).
	Output string
}

// RelocFailed is the error of a run that did not give a usable file. Output
// is what the program printed.
type RelocFailed struct {
	Reason string // English, for logs; the UI words Kind itself
	Output string
	Kind   RelocKind
	Code   int    // the exit status (RelocExit)
	Page   byte   // the page asked for (RelocBadPage, RelocWrongPage)
	Load   uint32 // the load address of the result (RelocWrongPage)
	File   string // the file name (RelocExists)
	Err    error  // the cause (RelocRun), for the UI to word
}

func (e *RelocFailed) Error() string { return "music: sidreloc: " + e.Reason }

// Unwrap gives the cause of a run that could not be done, so that a timeout
// or a cancel can be told from the rest.
func (e *RelocFailed) Unwrap() error { return e.Err }

// RelocKind says why a relocation failed.
type RelocKind int

const (
	RelocBadPage   RelocKind = iota // the page is not a usable address
	RelocExists                     // the target file exists
	RelocRun                        // the program could not run or was stopped (Err)
	RelocExit                       // the program failed with exit status Code
	RelocBadResult                  // the result is not a usable tune
	RelocWrongPage                  // the result loads at another page
)

// Sidreloc finds the program of the user's settings.
func Sidreloc(s settings.Settings) (string, error) {
	exe, err := settings.Resolve(s.Tools.Sidreloc, "sidreloc")
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNoSidreloc, err)
	}
	return exe, nil
}

// Relocate runs sidreloc on the tune in, to the page (the high byte of the
// new load address), and writes the result to out. The program is exe, an
// absolute path from the user's settings; it is started only when the user
// asked for it. The result is checked (it must be a tune that loads at the
// page) and moved to out only then; an existing out is never overwritten.
func Relocate(ctx context.Context, exe, in, out string, page byte) (*RelocResult, error) {
	if !filepath.IsAbs(exe) || !filepath.IsAbs(in) || !filepath.IsAbs(out) {
		return nil, errors.New("music: relocation needs absolute paths")
	}
	if page < 0x04 {
		return nil, &RelocFailed{Kind: RelocBadPage, Page: page, Reason: fmt.Sprintf("page $%02X is not a usable address", page)}
	}
	if _, err := os.Lstat(out); err == nil {
		return nil, &RelocFailed{Kind: RelocExists, File: filepath.Base(out), Reason: "the file " + filepath.Base(out) + " exists"}
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), ".reloc-*.sid")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpName)

	cmd := toolchain.Command{
		Path: exe, Tool: "sidreloc", Dir: filepath.Dir(in),
		Args: []string{"-p", fmt.Sprintf("%02x", page), in, tmpName},
	}
	res, err := toolchain.Run(ctx, toolchain.Plan{Steps: []toolchain.Command{cmd}},
		toolchain.RunOptions{Timeout: RelocTimeout, MaxOutput: 16 << 10})
	text := strings.TrimSpace(res.Output())
	if err != nil {
		return nil, &RelocFailed{Kind: RelocRun, Err: err, Reason: err.Error(), Output: text}
	}
	if !res.OK {
		code := -1
		if n := len(res.Steps); n > 0 {
			code = res.Steps[n-1].ExitCode
		}
		if !relocSucceeded(code) {
			return nil, &RelocFailed{Kind: RelocExit, Code: code, Reason: relocReason(code), Output: text}
		}
	}
	info, err := Read(tmpName)
	if err != nil {
		return nil, &RelocFailed{Kind: RelocBadResult, Reason: "the result is not a usable tune: " + err.Error(), Output: text}
	}
	if byte(info.Load>>8) != page {
		return nil, &RelocFailed{Kind: RelocWrongPage, Page: page, Load: info.Load, Reason: fmt.Sprintf("the result loads at $%04X, not at page $%02X", info.Load, page), Output: text}
	}
	if err := os.Link(tmpName, out); err != nil {
		// No hard links here (some file systems): copy is not atomic, but the
		// target did not exist a moment ago and O_EXCL keeps it that way.
		b, rerr := fsutil.ReadRegular(tmpName)
		if rerr != nil {
			return nil, rerr
		}
		f, oerr := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if oerr != nil {
			return nil, oerr
		}
		_, werr := f.Write(b)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			_ = os.Remove(out)
			return nil, werr
		}
	}
	info.Name = filepath.Base(out)
	return &RelocResult{Out: out, Info: info, Output: text}, nil
}

// sidreloc 1.0 (its manual, "EXIT STATUS") exits with 0 on success, and adds
// 32 when the tune writes outside its loading range and 64 when some pitches
// or pulse widths differ, so 32, 64 and 96 are successes with warnings; the
// warnings are in its output. 1 to 13 are failures.
const (
	relocWarnWrites  = 32
	relocWarnPitches = 64
)

func relocSucceeded(code int) bool {
	return code >= 0 && code&^(relocWarnWrites|relocWarnPitches) == 0
}

// relocReason is the failure of an exit status, in the words of the manual.
func relocReason(code int) string {
	reasons := map[int]string{
		1: "not a valid SID file header", 2: "bad SID file: RSID requirements not fulfilled",
		3: "MUS files are not supported", 4: "BASIC tunes are not supported",
		5: "PSID extensions are not supported", 6: "bad command line parameters",
		7: "input or output error", 8: "no solution found", 9: "the zero page is full",
		10: "verification failed", 11: "could not determine the play routine address",
		12: "invalid relocation range", 13: "a routine used too many clock cycles",
	}
	if r, ok := reasons[code&^(relocWarnWrites|relocWarnPitches)]; ok && code >= 0 {
		return r
	}
	return fmt.Sprintf("the program failed (exit status %d)", code)
}

// RelocName returns the name of the relocated file for a tune file name and
// a page: "a.sid" and page $20 give "a-2000.sid".
func RelocName(name string, page byte) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	return fmt.Sprintf("%s-%02X00.sid", base, page)
}
