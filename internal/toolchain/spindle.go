package toolchain

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Spindle (lft, MIT) links the parts of a trackmo into a .d64 with an IRQ
// loader. This file writes the load script of its "spin" tool, builds the
// command line and reads what the tool printed. The formats are those of
// Spindle 3.1 (spin.c and the Operator's Handbook, section 1.2): one chunk
// per line, "file [load [offset [length]]]", numbers in hex, a blank line
// between loader calls. The program always comes from the user's settings.

// Limits of a Spindle script and of what is read back.
const (
	// SpindleOutputMax caps the output kept from spin.
	SpindleOutputMax = 64 << 10
	// MaxSpindleParts bounds the chunks of one script.
	MaxSpindleParts = 256
	// spin reads script lines into a 256 byte buffer.
	maxSpindleLine = 250
	maxSpindleDiag = 20
	maxSpindleText = 300
)

// SpindlePart is one chunk of the script.
type SpindlePart struct {
	// Path is the project-relative slash path of the file (spin runs in the
	// project folder).
	Path string
	// Load is the load address; 0 takes the first two bytes of the file.
	Load int
	// Offset and Length select a piece of the file; Length 0 reads to the end.
	Offset, Length int
	// WithPrevious puts the chunk in the loader call of the previous one.
	WithPrevious bool
}

// SpindleScript writes the load script for the parts.
func SpindleScript(parts []SpindlePart) (string, error) {
	if len(parts) == 0 {
		return "", fmt.Errorf("spindle: no parts")
	}
	if len(parts) > MaxSpindleParts {
		return "", fmt.Errorf("spindle: too many parts (limit %d)", MaxSpindleParts)
	}
	var b strings.Builder
	b.WriteString("# Written by PageZero for Spindle (spin). Edit pagezero.toml, not this file.\n")
	for i, p := range parts {
		if strings.ContainsAny(p.Path, "\"\r\n\x00") || p.Path == "" {
			return "", fmt.Errorf("spindle: part %d: the file name cannot be used in a script", i+1)
		}
		if p.Load < 0 || p.Load > 0xffff || p.Offset < 0 || p.Length < 0 || p.Length > 0xffff {
			return "", fmt.Errorf("spindle: part %d: load, offset or length out of range", i+1)
		}
		if i > 0 && !p.WithPrevious {
			b.WriteByte('\n')
		}
		line := `"` + p.Path + `"`
		if p.Load != 0 || p.Offset != 0 || p.Length != 0 {
			line += " " + strconv.FormatInt(int64(p.Load), 16)
		}
		if p.Offset != 0 || p.Length != 0 {
			line += " " + strconv.FormatInt(int64(p.Offset), 16)
		}
		if p.Length != 0 {
			line += " " + strconv.FormatInt(int64(p.Length), 16)
		}
		if len(line) > maxSpindleLine {
			return "", fmt.Errorf("spindle: part %d: the path is too long for a Spindle script line", i+1)
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// SpindleOptions are what the command line carries.
type SpindleOptions struct {
	Script, Output string
	Title, DiskID  string
	Tracks40       bool
	Squeeze        bool
	// Entry, Resident, Buffer and ZeroPage are 0 for spin's defaults.
	Entry, Resident, Buffer, ZeroPage int
}

// SpindleArgs builds the argument list of spin (without the program). The
// script comes last; every value is one argument, never a shell string.
func SpindleArgs(o SpindleOptions) []string {
	a := []string{"-v", "-o", o.Output}
	if o.Tracks40 {
		a = append(a, "-F")
	}
	if o.Squeeze {
		a = append(a, "-q")
	}
	hex := func(flag string, v int) {
		if v != 0 {
			a = append(a, flag, strconv.FormatInt(int64(v), 16))
		}
	}
	hex("-e", o.Entry)
	hex("-r", o.Resident)
	hex("-b", o.Buffer)
	hex("-z", o.ZeroPage)
	if o.Title != "" {
		a = append(a, "-t", o.Title)
	}
	if o.DiskID != "" {
		a = append(a, "-i", o.DiskID)
	}
	return append(a, o.Script)
}

// SpindleDiagnostics reads spin's output: every "spin: message" line is an
// error (spin exits with status 1 after one). A message "fopen: name: reason"
// whose name is in known gets File set, so a click opens the file. At most
// 20 problems of 300 characters are kept.
func SpindleDiagnostics(output string, known map[string]bool) []Diagnostic {
	if len(output) > SpindleOutputMax {
		output = output[:SpindleOutputMax]
	}
	var out []Diagnostic
	for len(output) > 0 && len(out) < maxSpindleDiag {
		line := output
		if i := strings.IndexByte(output, '\n'); i >= 0 {
			line, output = output[:i], output[i+1:]
		} else {
			output = ""
		}
		line = strings.TrimSpace(strings.ReplaceAll(line, "\r", ""))
		i := strings.Index(line, ": ")
		if i < 0 || i > 64 {
			continue
		}
		prog := strings.TrimSuffix(strings.ToLower(filepath.Base(strings.ReplaceAll(line[:i], `\`, "/"))), ".exe")
		if prog != "spin" {
			continue
		}
		msg := strings.TrimSpace(line[i+2:])
		if len(msg) > maxSpindleText {
			msg = msg[:maxSpindleText]
		}
		d := Diagnostic{Severity: Error, Message: sanitize(msg), Tool: "spindle"}
		if rest, ok := strings.CutPrefix(msg, "fopen: "); ok {
			for name := range known {
				if strings.HasPrefix(rest, name+": ") || rest == name {
					d.File = name
				}
			}
		}
		out = append(out, d)
	}
	return out
}
