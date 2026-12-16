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

// The IDs of the packers PageZero knows. exomizer, tscrunch and dali make a
// self-extracting C64 program (an SFX) and can be named by pack = in a target.
// zx0 makes raw data only (the reference compressor has no C64 decruncher):
// it appears in the comparison of packers, never in pack =.
const (
	PackExomizer = "exomizer"
	PackTSCrunch = "tscrunch"
	PackDali     = "dali"
	PackZX0      = "zx0"
)

// KnownPackers lists the IDs of the packers a target may name besides the
// packers of the user's settings, in the order the comparison shows them.
var KnownPackers = []string{PackExomizer, PackTSCrunch, PackDali}

// IsSFXPacker reports whether id is a packer that PageZero knows and that
// makes a self-extracting program.
func IsSFXPacker(id string) bool {
	for _, k := range KnownPackers {
		if k == id {
			return true
		}
	}
	return false
}

// NeedsStart reports whether the packer's command line must carry the
// address the unpacked program starts at (tscrunch and dali). Without
// pack_start the build reads the SYS line of the program (SysAddress).
func NeedsStart(id string) bool { return id == PackTSCrunch || id == PackDali }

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

// TSCrunchOption reports whether a project may pass opt to tscrunch. Only
// switches that do not name a file or an address are allowed:
//
//	-q   quiet
//	-b   blank the screen while the program unpacks
//	-x2  the decruncher runs from the stack instead of the zero page (it
//	     takes the place of -x, which PageZero always gives)
func TSCrunchOption(opt string) bool {
	switch opt {
	case "-q", "-b", "-x2":
		return true
	}
	return false
}

// DaliOption reports whether a project may pass opt to dali: --small (a
// decruncher in the zero page), --effect (a simple decrunch effect) and
// --cli (a CLI after the decrunch instead of the SEI). Switches that name a
// file, an address or another machine are not allowed.
func DaliOption(opt string) bool {
	switch opt {
	case "--small", "--effect", "--cli":
		return true
	}
	return false
}

// PackerOption reports whether a project may pass opt to the packer id (the
// IDs of KnownPackers; any other ID has no options).
func PackerOption(id, opt string) bool {
	switch id {
	case PackExomizer:
		return ExomizerOption(opt)
	case PackTSCrunch:
		return TSCrunchOption(opt)
	case PackDali:
		return DaliOption(opt)
	}
	return false
}

// SysAddress reads the address of the first SYS statement of the first BASIC
// line of a program file (the two load address bytes, then the line: link,
// number, tokens). It is how the stub of a machine-code program, or of an
// SFX, says where the program starts. ok is false when the line has no SYS
// with a number.
func SysAddress(prg []byte) (addr int, ok bool) {
	if len(prg) < 2+4+2 {
		return 0, false
	}
	line := prg[2+4:]
	if len(line) > 40 {
		line = line[:40]
	}
	for i := 0; i < len(line) && line[i] != 0; i++ {
		if line[i] != 0x9E { // the SYS token
			continue
		}
		j := i + 1
		for j < len(line) && line[j] == ' ' {
			j++
		}
		n, digits := 0, 0
		for j < len(line) && line[j] >= '0' && line[j] <= '9' && digits < 6 {
			n, digits, j = n*10+int(line[j]-'0'), digits+1, j+1
		}
		if digits == 0 || n > 0xFFFF {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

// PackRequest describes one packing step.
type PackRequest struct {
	// ID is one of KnownPackers, "zx0" (comparison only) or the ID of a
	// packer of the settings.
	ID string
	// In is the PRG to pack and Out the file to write (absolute, different).
	In, Out string
	// Start is the address the packed program starts at; HasStart says it was
	// given (pack_start). Without it exomizer uses the SYS line of the
	// program (or the BASIC start when Basic is set).
	Start    int
	HasStart bool
	Basic    bool // the program is BASIC: exomizer sfx basic
	// Options are the options of the project for the packer (PackerOption).
	Options []string
	// Program and Args are the user's packer (not for exomizer): Args hold
	// {in}, {out} and {start}.
	Program string
	Args    []string
}

// StartArg formats a start address the way exomizer and the packer
// placeholders take it.
func StartArg(addr int) string { return fmt.Sprintf("0x%04X", addr&0xFFFF) }

// PlanPack makes the command of a packing step. exomizer is the absolute path
// of exomizer for the "exomizer" ID; for another ID the request carries its
// program (the programs of tscrunch, dali and zx0 come from the settings
// like exomizer's). It never starts anything.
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
	switch req.ID {
	case PackTSCrunch, PackDali, PackZX0:
		return planKnown(req, dir)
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

// planKnown makes the command of tscrunch, dali or zx0. The command lines are
// the ones of the tools' own usage texts (tscrunch 1.3.2 "tscrunch [-p] [-i]
// [-q] [-x[2] $addr] infile outfile", dali 0.3.5 "dali [options] input" with
// "--sfx addr" and "-o file", ZX0 2.2 "zx0 [-f] input [output.zx0]").
//
//	tscrunch [-q] [-b] -x|-x2 0xADDR in out   self-extracting PRG
//	dali [--small] [--effect] [--cli] --sfx 0xADDR -o out in
//	zx0 -f in out                              raw data (the caller strips the load address)
func planKnown(req PackRequest, dir string) (Plan, error) {
	if !filepath.IsAbs(req.Program) {
		return Plan{}, fmt.Errorf("toolchain: packer %q: program path %q is not absolute", req.ID, req.Program)
	}
	for _, o := range req.Options {
		if !PackerOption(req.ID, o) {
			return Plan{}, fmt.Errorf("toolchain: %s option %q is not allowed", req.ID, o)
		}
	}
	if NeedsStart(req.ID) && !req.HasStart {
		return Plan{}, fmt.Errorf("toolchain: packer %q needs a start address: set pack_start in the target", req.ID)
	}
	var args []string
	switch req.ID {
	case PackTSCrunch:
		sfx := "-x"
		for _, o := range req.Options {
			if o == "-x2" {
				sfx = "-x2"
			} else {
				args = append(args, o)
			}
		}
		args = append(args, sfx, StartArg(req.Start), req.In, req.Out)
	case PackDali:
		args = append(args, req.Options...)
		args = append(args, "--sfx", StartArg(req.Start), "-o", req.Out, req.In)
	case PackZX0:
		args = []string{"-f", req.In, req.Out}
	}
	return Plan{
		Kind:  Kind(req.ID),
		Steps: []Command{{Path: req.Program, Args: args, Dir: dir, Tool: req.ID}},
	}, nil
}
