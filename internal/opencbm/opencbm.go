// Package opencbm writes a .d64 disk image to a real 1541 through the user's
// installed OpenCBM tools (ZoomFloppy, XUM1541): d64copy does the copy and
// cbmctrl detects the drive. The command lines and the output formats are
// those of the OpenCBM sources and man pages, see docs/hardware.md. The
// programs come from the user's settings or PATH, never from a project, and
// are started without a shell with fixed arguments.
package opencbm

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Drive numbers d64copy accepts (main.c is_cbm).
const (
	MinDrive = 8
	MaxDrive = 11
)

// Sizes of a standard .d64: 35 or 40 tracks, with or without error bytes.
var d64Sizes = map[int64]bool{174848: true, 175531: true, 196608: true, 197376: true}

// Limits of what is read from the tools.
const (
	maxLine  = 512
	maxLines = 60
)

// Errors.
var (
	ErrDrive   = errors.New("opencbm: the drive number must be 8, 9, 10 or 11")
	ErrImage   = errors.New("opencbm: the image must be an absolute path of a standard .d64 file")
	ErrNoTool  = errors.New("opencbm: the OpenCBM tool is not set")
	ErrNoDrive = errors.New("opencbm: no drive answered")
	ErrFailed  = errors.New("opencbm: the copy did not finish")
)

// ToolError is a failure with the tool's own words (cleaned, capped).
type ToolError struct {
	Err  error
	Text string
}

func (e *ToolError) Error() string { return e.Err.Error() + ": " + e.Text }
func (e *ToolError) Unwrap() error { return e.Err }

// ValidDrive reports whether n is a drive number of d64copy.
func ValidDrive(n int) bool { return n >= MinDrive && n <= MaxDrive }

// CheckImage checks that path is an absolute path of a regular .d64 file of
// a standard size.
func CheckImage(path string) error {
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".d64") || strings.HasPrefix(filepath.Base(path), "-") {
		return ErrImage
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || !d64Sizes[fi.Size()] {
		return ErrImage
	}
	return nil
}

// WriteArgs is the command line of d64copy that writes image to drive:
// "d64copy <image> <drive>".
func WriteArgs(image string, drive int) ([]string, error) {
	if !ValidDrive(drive) {
		return nil, ErrDrive
	}
	if !filepath.IsAbs(image) {
		return nil, ErrImage
	}
	return []string{image, strconv.Itoa(drive)}, nil
}

// DetectArgs is the command line of cbmctrl that looks for one drive:
// "cbmctrl detect <drive> <drive>".
func DetectArgs(drive int) ([]string, error) {
	if !ValidDrive(drive) {
		return nil, ErrDrive
	}
	n := strconv.Itoa(drive)
	return []string{"detect", n, n}, nil
}

// Drive is one line of "cbmctrl detect".
type Drive struct {
	Number int
	Type   string // "1541", "1571"... as cbmctrl names it
}

// ParseDetect reads the lines of "cbmctrl detect": " 8: 1541 (XP1541)".
func ParseDetect(out string) []Drive {
	var ds []Drive
	for _, line := range splitLines(out, maxLines) {
		i := strings.IndexByte(line, ':')
		if i <= 0 || i > 4 {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(line[:i]))
		if err != nil || n < 4 || n > 30 {
			continue
		}
		typ := strings.TrimSpace(line[i+1:])
		if typ == "" {
			continue
		}
		ds = append(ds, Drive{Number: n, Type: clean(typ, 60)})
	}
	return ds
}

// Progress is what the progress line of d64copy says.
type Progress struct {
	Track, Percent, Done, Total int
}

// ParseProgress reads "\r 5: ....**..   14%    52/683" (d64copy's status
// line). It scans by hand and never backtracks.
func ParseProgress(line string) (Progress, bool) {
	var p Progress
	pct := strings.IndexByte(line, '%')
	if pct < 1 || len(line) > maxLine {
		return p, false
	}
	// Digits right before the percent sign.
	j := pct
	for j > 0 && line[j-1] >= '0' && line[j-1] <= '9' {
		j--
	}
	if j == pct {
		return p, false
	}
	p.Percent, _ = strconv.Atoi(line[j:pct])
	// The track number is before the first colon.
	if c := strings.IndexByte(line, ':'); c > 0 && c < j {
		p.Track, _ = strconv.Atoi(strings.TrimSpace(line[:c]))
	}
	rest := strings.TrimSpace(line[pct+1:])
	a, b, ok := strings.Cut(rest, "/")
	if !ok {
		return p, false
	}
	var err1, err2 error
	p.Done, err1 = strconv.Atoi(strings.TrimSpace(a))
	p.Total, err2 = strconv.Atoi(strings.TrimSpace(b))
	if err1 != nil || err2 != nil || p.Total <= 0 || p.Done < 0 || p.Done > p.Total || p.Percent > 100 {
		return p, false
	}
	return p, true
}

// Outcome is what the text of a d64copy run says.
type Outcome struct {
	Blocks   int      // N of "N blocks copied."; 0 when the line is missing
	Fatal    []string // "[Fatal] ..." messages
	Warnings []string // "[Warning] ..." messages
	Other    []string // anything else on stderr (also errors of the system)
}

// ParseOutput reads the lines d64copy wrote (stdout and stderr together,
// split at line ends and carriage returns).
func ParseOutput(lines []string) Outcome {
	var o Outcome
	for _, l := range lines {
		o.add(l)
	}
	return o
}

// add reads one line; the lists it keeps are capped, the block count never
// is, so a flood of warnings cannot hide the end of the copy.
func (o *Outcome) add(l string) {
	l = strings.TrimSpace(l)
	capped := func(list *[]string, s string) {
		if len(*list) < 10 {
			*list = append(*list, s)
		}
	}
	switch {
	case l == "":
	case strings.HasPrefix(l, "[Fatal]"):
		capped(&o.Fatal, clean(strings.TrimSpace(l[7:]), 200))
	case strings.HasPrefix(l, "[Warning]"):
		capped(&o.Warnings, clean(strings.TrimSpace(l[9:]), 200))
	case strings.HasSuffix(l, " blocks copied."):
		if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(l, " blocks copied."))); err == nil && n > 0 {
			o.Blocks = n
		}
	default:
		if _, ok := ParseProgress(l); !ok {
			capped(&o.Other, clean(l, 200))
		}
	}
}

// Err is nil when the outcome says the copy finished, else the reason. The
// exit status is not trusted: d64copy exits 0 after a failed copy.
func (o Outcome) Err() error {
	switch {
	case len(o.Fatal) > 0:
		return &ToolError{Err: ErrFailed, Text: strings.Join(o.Fatal, "; ")}
	case o.Blocks == 0:
		t := strings.Join(o.Other, "; ")
		if len(o.Warnings) > 0 {
			t = strings.Join(o.Warnings, "; ")
		}
		return &ToolError{Err: ErrFailed, Text: t}
	}
	return nil
}

// Tools holds the programs; empty means "not set".
type Tools struct{ D64Copy, CbmCtrl string }

// Result of a write.
type Result struct {
	Blocks   int
	Warnings []string
}

// Detect asks the drive to identify itself with cbmctrl.
func Detect(ctx context.Context, t Tools, drive int) (Drive, error) {
	if t.CbmCtrl == "" {
		return Drive{}, ErrNoTool
	}
	args, err := DetectArgs(drive)
	if err != nil {
		return Drive{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, t.CbmCtrl, args...)
	var out bytes.Buffer
	cmd.Stdout = &limitWriter{w: &out, n: 8 << 10}
	cmd.Stderr = cmd.Stdout
	cmd.WaitDelay = 3 * time.Second
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return Drive{}, ctx.Err()
	}
	for _, d := range ParseDetect(out.String()) {
		if d.Number == drive {
			return d, nil
		}
	}
	if runErr != nil {
		var ee *exec.ExitError
		if !errors.As(runErr, &ee) {
			return Drive{}, runErr
		}
	}
	return Drive{}, &ToolError{Err: ErrNoDrive, Text: clean(out.String(), 200)}
}

// Write copies the image to the drive with d64copy; onProgress (may be nil)
// is called for every progress line. Cancelling ctx interrupts the copy (d64copy
// resets the bus on SIGINT; where that is not possible the program is killed).
func Write(ctx context.Context, t Tools, image string, drive int, onProgress func(Progress)) (Result, error) {
	var res Result
	if t.D64Copy == "" {
		return res, ErrNoTool
	}
	args, err := WriteArgs(image, drive)
	if err != nil {
		return res, err
	}
	if err := CheckImage(image); err != nil {
		return res, err
	}
	cmd := exec.CommandContext(ctx, t.D64Copy, args...)
	interruptOnCancel(cmd)
	cmd.WaitDelay = 5 * time.Second
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var o Outcome
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 0, 4096), maxLine*2)
		sc.Split(splitCRLF)
		for sc.Scan() {
			l := sc.Text()
			if p, ok := ParseProgress(l); ok {
				if onProgress != nil {
					onProgress(p)
				}
				continue
			}
			o.add(l)
		}
		_, _ = io.Copy(io.Discard, pr) // never block the tool on a long line
	}()
	runErr := cmd.Run()
	_ = pw.Close()
	<-done
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if runErr != nil {
		var ee *exec.ExitError
		if !errors.As(runErr, &ee) {
			return res, fmt.Errorf("opencbm: %w", runErr)
		}
		txt := strings.Join(append(append([]string{}, o.Fatal...), o.Other...), "; ")
		return res, &ToolError{Err: ErrFailed, Text: txt}
	}
	if err := o.Err(); err != nil {
		return res, err
	}
	return Result{Blocks: o.Blocks, Warnings: o.Warnings}, nil
}

// splitCRLF splits at \n or \r (d64copy redraws its progress with \r).
func splitCRLF(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	if len(data) >= maxLine*2-1 {
		return len(data), data[:maxLine], nil // an over-long line: keep its start
	}
	return 0, nil, nil
}

func splitLines(s string, max int) []string {
	var out []string
	for len(s) > 0 && len(out) < max {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:i])
		s = s[i+1:]
	}
	return out
}

// clean keeps printable text, at most n runes.
func clean(s string, n int) string {
	s = strings.ToValidUTF8(s, "?")
	var b strings.Builder
	c := 0
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if c++; c > n {
			b.WriteString("…")
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

type limitWriter struct {
	w io.Writer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		l.n -= k
		_, _ = l.w.Write(p[:k])
	}
	return len(p), nil
}
