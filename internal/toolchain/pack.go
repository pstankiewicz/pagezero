package toolchain

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Packing a PRG after the build: exomizer (sfx with a start address) and the
// packers the user sets up. This file only plans the command and reads what
// the tool printed; the build runs it. The program always comes from the
// user's settings, never from a project.

// PackExomizer is the ID of the built-in exomizer support.
const PackExomizer = "exomizer"

// Limits of what is read and made for a packing step.
const (
	MaxPackOptions  = 16
	maxPackDiags    = 20
	maxPackDiagText = 300
	// PackOutputMax caps the output kept from a packer.
	PackOutputMax = 64 << 10
)

// ExomizerOption reports whether a project may pass opt to exomizer sfx. Only
// a few options that change how much the tool says or how hard it works are
// allowed; nothing that names a file, reads a file list or changes the output
// format:
//
//	-q, -B      quiet, brief
//	-n          no decrunch effect (exomizer: "no effect", not with -x)
//	-x1 .. -x3  decrunch effect while the program unpacks
//	-p1 .. -p32 optimization passes
//
// Any other exomizer switch can be used by setting exomizer up as a packer in
// the user's settings ([packers.<id>]), where the user owns the command line.
func ExomizerOption(opt string) bool {
	switch opt {
	case "-q", "-B", "-n", "-x1", "-x2", "-x3":
		return true
	}
	if n, ok := strings.CutPrefix(opt, "-p"); ok {
		v, good := atoi(n)
		return good && len(n) <= 2 && v >= 1 && v <= 32
	}
	return false
}

// PackRequest describes one packing step.
type PackRequest struct {
	// ID is "exomizer" or the ID of a packer of the settings.
	ID string
	// In is the PRG to pack and Out the file to write (absolute, different).
	In, Out string
	// Start is the address the packed program starts at; HasStart says it was
	// given (pack_start). Without it exomizer uses the SYS line of the
	// program (or the BASIC start when Basic is set).
	Start    int
	HasStart bool
	Basic    bool // the program is BASIC: exomizer sfx basic
	// Options are the exomizer options of the project (ExomizerOption).
	Options []string
	// Program and Args are the user's packer (not for exomizer): Args hold
	// {in}, {out} and {start}.
	Program string
	Args    []string
}

// StartArg formats a start address the way exomizer and the packer
// placeholders take it.
func StartArg(addr int) string { return fmt.Sprintf("0x%04X", addr&0xFFFF) }

// PlanPack makes the command of a packing step. program is the absolute path
// of exomizer for the "exomizer" ID; for another ID the request carries its
// program. It never starts anything.
func PlanPack(req PackRequest, exomizer string) (Plan, error) {
	if !filepath.IsAbs(req.In) || !filepath.IsAbs(req.Out) || req.In == req.Out {
		return Plan{}, fmt.Errorf("toolchain: pack: input and output must be different absolute paths")
	}
	dir := filepath.Dir(req.Out)
	if req.ID == PackExomizer {
		if !filepath.IsAbs(exomizer) {
			return Plan{}, fmt.Errorf("toolchain: exomizer path %q is not absolute", exomizer)
		}
		start := "sys"
		switch {
		case req.HasStart:
			start = StartArg(req.Start)
		case req.Basic:
			start = "basic"
		}
		args := []string{"sfx", start}
		for _, o := range req.Options {
			if !ExomizerOption(o) {
				return Plan{}, fmt.Errorf("toolchain: exomizer option %q is not allowed", o)
			}
			args = append(args, o)
		}
		args = append(args, "-o", req.Out, req.In)
		return Plan{
			Kind:  Kind(PackExomizer),
			Steps: []Command{{Path: exomizer, Args: args, Dir: dir, Tool: PackExomizer}},
		}, nil
	}
	if !filepath.IsAbs(req.Program) {
		return Plan{}, fmt.Errorf("toolchain: packer %q: program path %q is not absolute", req.ID, req.Program)
	}
	args := make([]string, 0, len(req.Args))
	for _, a := range req.Args {
		if strings.Contains(a, "{start}") {
			if !req.HasStart {
				return Plan{}, fmt.Errorf("toolchain: packer %q needs a start address: set pack_start in the target", req.ID)
			}
			a = strings.ReplaceAll(a, "{start}", StartArg(req.Start))
		}
		a = strings.ReplaceAll(a, "{in}", req.In)
		a = strings.ReplaceAll(a, "{out}", req.Out)
		args = append(args, a)
	}
	return Plan{
		Kind:  Kind(req.ID),
		Steps: []Command{{Path: req.Program, Args: args, Dir: dir, Tool: req.ID}},
	}, nil
}

// PackDiagnostics reads what a packer printed. It looks only at lines that
// start with "error" or "warning" (any case, a colon after the word), keeps
// at most 20 of them of at most 300 characters each, and never reads more
// than PackOutputMax bytes. Everything else (statistics, banners) is left
// out.
func PackDiagnostics(tool, output string) []Diagnostic {
	if len(output) > PackOutputMax {
		output = output[:PackOutputMax]
	}
	var out []Diagnostic
	for len(output) > 0 && len(out) < maxPackDiags {
		line := output
		if i := strings.IndexByte(output, '\n'); i >= 0 {
			line, output = output[:i], output[i+1:]
		} else {
			output = ""
		}
		line = strings.TrimSpace(strings.ReplaceAll(line, "\r", ""))
		sev, rest, ok := packSeverity(line)
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if len(rest) > maxPackDiagText {
			rest = rest[:maxPackDiagText]
		}
		out = append(out, Diagnostic{Severity: sev, Message: sanitize(rest), Tool: tool})
	}
	return out
}

func packSeverity(line string) (Severity, string, bool) {
	for _, w := range []struct {
		word string
		sev  Severity
	}{{"error", Error}, {"warning", Warning}} {
		if len(line) > len(w.word) && strings.EqualFold(line[:len(w.word)], w.word) && line[len(w.word)] == ':' {
			return w.sev, line[len(w.word)+1:], true
		}
	}
	return 0, "", false
}

// sanitize drops control characters from text a tool printed.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, s)
}
