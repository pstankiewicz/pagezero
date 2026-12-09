package logo

import (
	"strings"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
)

// Guest is Commodore 64 Logo (Terrapin, 1983) as a language that runs inside
// the emulator. Its interpreter is the Language Disk (images.logo), attached
// read only to unit 8; the IDE types LOAD"LOGO",8 and RUN, waits for the
// banner "WELCOME TO LOGO!" (it takes a minute or two) and types the program
// as command lines (see Script): a TO ... END definition becomes a DEFINE.
// The built disk, on unit 9, holds the sources as SEQ text files named
// NAME.LOGO for reference (the format of Logo's own SAVE files is not
// documented, so Logo never reads them). Untested against a real Language
// Disk.
var Guest = guest.Spec{
	ID:        "logo",
	Name:      "C64 Logo",
	Image:     "logo",
	Exts:      []string{".lgo", ".logo"},
	Encode:    Encode,
	Type:      disk.SEQ,
	DiskExt:   ".logo",
	ImageDisk: true,
	Boot:      []guest.Step{{Ready: "ready.", Keys: "LOAD\"LOGO\",8\nRUN\n", Timeout: 15 * time.Second}},
	Ready:     "welcome to logo",
	Timeout:   4 * time.Minute,
	TypedKeys: typedKeys,
}

func typedKeys(srcs []guest.Source, start string) (string, []string) {
	var data [][]byte
	for _, s := range srcs {
		data = append(data, s.Data)
	}
	lines, probs := Script(data)
	if start != "" {
		lines = append(lines, strings.ToUpper(start))
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String(), probs
}

// Encode converts a source text to PETSCII text for a disk file: upper case
// letters ($C1-$DA when shifted is not wanted, so plain $41-$5A), LF, CRLF
// and CR become $0D, other characters outside ASCII become "?"; bad counts
// them.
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
