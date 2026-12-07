package gfxfile

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/gfx"
)

// MaxCName is the longest name WriteTextScreenC accepts.
const MaxCName = 48

// COptions are the options of WriteTextScreenC.
type COptions struct {
	// Name is the C name the arrays and macros are built from (screen by
	// default): Name_screen, Name_colour, Name_charset and NAME_MODE,
	// NAME_BORDER, NAME_BACKGROUND0-3.
	Name string
	// Charset adds the characters as Name_charset[2048] when set.
	Charset *gfx.Charset
	// CRLF ends the lines with CR LF.
	CRLF bool
}

// WriteTextScreenC writes a text screen as C source for cc65, oscar64 or
// any other C compiler: the 1000 screen codes, the 1000 colour RAM values
// (0-15) and optionally the 2048 bytes of the character set, as arrays of
// const unsigned char, with the mode and the colours as macros. The mode is
// 0 for standard text, 1 for multicolour text and 2 for ECM.
func WriteTextScreenC(s *gfx.TextScreen, opt COptions) ([]byte, error) {
	if s == nil {
		return nil, errors.New("gfxfile: no text screen")
	}
	name := opt.Name
	if name == "" {
		name = "screen"
	}
	if err := checkCName(name); err != nil {
		return nil, err
	}
	nl := "\n"
	if opt.CRLF {
		nl = "\r\n"
	}
	up := strings.ToUpper(name)
	var b bytes.Buffer
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+nl, a...) }
	line("/* Text screen exported by PageZero: %s. */", s.Mode())
	line("#define %s_MODE %d /* 0 standard text, 1 multicolour text, 2 ECM text */", up, int(s.Mode()))
	line("#define %s_BORDER %d", up, s.Border())
	for i := 0; i < 4; i++ {
		line("#define %s_BACKGROUND%d %d", up, i, s.Background(i))
	}
	line("")
	cArray(&b, nl, name+"_screen", s.Bytes(gfx.PartScreen), false)
	cArray(&b, nl, name+"_colour", s.Bytes(gfx.PartColour), true)
	if opt.Charset != nil {
		cArray(&b, nl, name+"_charset", opt.Charset.Bytes(gfx.PartData), false)
	}
	return b.Bytes(), nil
}

// cArray writes one array, 16 bytes a line; nibble clears the upper four
// bits (colour RAM).
func cArray(b *bytes.Buffer, nl, name string, data []byte, nibble bool) {
	fmt.Fprintf(b, "const unsigned char %s[%d] = {%s", name, len(data), nl)
	for i, v := range data {
		if nibble {
			v &= 15
		}
		if i%16 == 0 {
			b.WriteString("    ")
		}
		fmt.Fprintf(b, "0x%02x", v)
		switch {
		case i == len(data)-1:
			b.WriteString(nl)
		case i%16 == 15:
			b.WriteString("," + nl)
		default:
			b.WriteString(", ")
		}
	}
	b.WriteString("};" + nl + nl)
}

// checkCName accepts a plain C identifier that is not too long.
func checkCName(n string) error {
	if len(n) > MaxCName {
		return fmt.Errorf("gfxfile: the C name is longer than %d characters", MaxCName)
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		ok := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9'
		if !ok {
			return fmt.Errorf("gfxfile: %q is not a C name", n)
		}
	}
	return nil
}
