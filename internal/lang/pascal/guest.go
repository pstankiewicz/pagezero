package pascal

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
)

// Guest is Oxford Pascal (Limbic Systems UK, 1984; the "64 Pascal" disk) in
// its resident mode, as a language that runs inside the emulator. The
// system is a disk (images.oxford_pascal), attached read only to unit 8. The
// IDE types LOAD"*",8 and RUN, waits for the sign-on of the system
// ("loading..." and then "ready.") and types the program into the system's
// line editor as the manual's first example does: the first line with its
// number, the following lines plain (the editor prompts with the numbers),
// a blank line to end the numbering, and r to compile and run. The built disk
// on unit 9 holds the source as a SEQ text file named NAME.PAS for
// reference; Oxford Pascal's own PUT and GET files are not documented, so it
// never reads them.
//
// Unverified against a real copy: the exact sign-on text, the case of the
// typed letters (see typedKeys) and the longest line the editor takes. The
// manual documents the commands, not the file format of PUT.
var Guest = guest.Spec{
	ID:        "pascal",
	Name:      "Oxford Pascal",
	Image:     "oxford_pascal",
	Exts:      []string{".pas"},
	Encode:    Encode,
	Type:      disk.SEQ,
	DiskExt:   ".pas",
	ImageDisk: true,
	Boot: []guest.Step{
		{Ready: "ready.", Keys: "LOAD\"*\",8\nRUN\n", Timeout: 15 * time.Second},
		// The Pascal system clears the screen and prints its sign-on and
		// "loading..."; its "ready." comes after that.
		{Ready: "loading...", Keys: "", Timeout: 2 * time.Minute},
	},
	Ready:     "ready.",
	Timeout:   2 * time.Minute,
	TypedKeys: typedKeys,
}

// Limits of what is typed.
const (
	// MaxEditorLine is the length of a logical line of the C64 screen editor
	// (two screen lines), the number and its blank included.
	MaxEditorLine = 80
	// MaxTypedLines is how many lines the numbering of step 10 allows.
	MaxTypedLines = MaxLineNumber / 10
	// MaxTypedBytes bounds what is typed into the keyboard buffer.
	MaxTypedBytes = 64 * 1024
)

// typedKeys makes the keys of a run: the lines of the single source (blank
// lines and the blanks around a line dropped; a blank line would end the
// editor's numbering), a blank line, and r. Letters are typed with their
// case swapped: the system starts in lower case mode, where an unshifted key
// shows a small letter, and the keyboard feed of VICE types ASCII upper case
// as the unshifted key (see guest.typed).
func typedKeys(srcs []guest.Source, _ string) (string, []string) {
	if len(srcs) != 1 {
		return "", []string{fmt.Sprintf("Oxford Pascal runs one source file (its resident compiler has no include): the target has %d", len(srcs))}
	}
	var probs []string
	var b strings.Builder
	n := 0
	for ln, raw := range strings.Split(strings.ReplaceAll(string(srcs[0].Data), "\r", ""), "\n") {
		line := strings.TrimSpace(strings.Map(func(r rune) rune {
			switch {
			case r == '\t':
				return ' '
			case r < 0x20 || r == 0x7F:
				return -1
			case r > 0x7F:
				return '?'
			}
			return r
		}, raw))
		if line == "" {
			continue
		}
		n++
		if n > MaxTypedLines {
			probs = append(probs, fmt.Sprintf("the source has more than %d lines: the editor's numbering ends at 63999", MaxTypedLines))
			break
		}
		// the number (typed on the first line, the editor's prompt on the
		// others) and a blank take room in the editor line too
		if room := MaxEditorLine - len(strconv.Itoa(n*10)) - 1; len(line) > room {
			probs = append(probs, fmt.Sprintf("line %d is longer than the %d characters of an editor line", ln+1, room))
		}
		for i := 0; i < len(line); i++ {
			if Untypable(line[i]) {
				probs = append(probs, fmt.Sprintf("line %d: the character %q is not on the C64 keyboard", ln+1, line[i]))
				break
			}
		}
		if n == 1 {
			b.WriteString("10 ")
		}
		b.WriteString(swapCase(line))
		b.WriteByte('\n')
		if b.Len() > MaxTypedBytes {
			probs = append(probs, fmt.Sprintf("the source is more than %d bytes: too long to type", MaxTypedBytes))
			break
		}
	}
	if n == 0 {
		return "", []string{"the source is empty"}
	}
	b.WriteString("\nr\n")
	return b.String(), probs
}

func swapCase(s string) string {
	out := []byte(s)
	for i, c := range out {
		switch {
		case c >= 'a' && c <= 'z':
			out[i] = c - 'a' + 'A'
		case c >= 'A' && c <= 'Z':
			out[i] = c - 'A' + 'a'
		}
	}
	return string(out)
}

// Encode converts a source text to PETSCII text for a disk file: lower case
// letters are the unshifted codes $41-$5A, upper case letters the shifted
// $C1-$DA (the system's lower case mode), LF, CRLF and CR become $0D, other
// characters outside ASCII become "?"; bad counts them.
func Encode(src []byte) (out []byte, bad int) {
	out = make([]byte, 0, len(src)+1)
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			out = append(out, 0x0D)
		case c == '\n':
			out = append(out, 0x0D)
		case c >= 'a' && c <= 'z':
			out = append(out, c-'a'+0x41)
		case c >= 'A' && c <= 'Z':
			out = append(out, c-'A'+0xC1)
		case c == '\t' || c < 0x20 || c == 0x7F:
			out = append(out, ' ')
		case c >= 0x80:
			for i+1 < len(src) && src[i+1]&0xC0 == 0x80 {
				i++
			}
			out = append(out, '?')
			bad++
		default:
			out = append(out, c)
		}
	}
	if n := len(out); n > 0 && out[n-1] != 0x0D {
		out = append(out, 0x0D)
	}
	return out, bad
}
