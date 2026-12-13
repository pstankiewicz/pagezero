package gfxfile

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/source"
)

// AsmOptions are the options of WriteTextScreenAsm.
type AsmOptions struct {
	// Name is the label prefix (screen by default): Name_screen, Name_colour
	// and the constants Name_mode, Name_border, Name_background0-3.
	Name string
	// Dialect is the assembler the include is written for; an empty or
	// unknown one is written as ACME.
	Dialect source.Dialect
	// CRLF ends the lines with CR LF.
	CRLF bool
}

// WriteTextScreenAsm writes a text screen as an assembly include: the mode and
// the colours as constants, then the 1000 screen codes and the 1000 colour RAM
// values (0-15) as rows of 16 bytes under the labels Name_screen and
// Name_colour. The mode is 0 for standard text, 1 for multicolour text and 2
// for ECM.
func WriteTextScreenAsm(s *gfx.TextScreen, opt AsmOptions) ([]byte, error) {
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
	d := opt.Dialect
	if d == "" || !d.IsAsm() {
		d = source.ACME
	}
	nl := "\n"
	if opt.CRLF {
		nl = "\r\n"
	}
	var b bytes.Buffer
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+nl, a...) }
	cm := source.CommentMark(d)
	konst := ""
	if d == source.KickAss {
		konst = ".const "
	}
	line("%s Text screen exported by PageZero: %s.", cm, s.Mode())
	line("%s%s_mode = %d %s 0 standard text, 1 multicolour text, 2 ECM text", konst, name, int(s.Mode()), cm)
	line("%s%s_border = %d", konst, name, s.Border())
	for i := 0; i < 4; i++ {
		line("%s%s_background%d = %d", konst, name, i, s.Background(i))
	}
	line("")
	asmRows(&b, nl, d, name+"_screen", s.Bytes(gfx.PartScreen), false)
	asmRows(&b, nl, d, name+"_colour", s.Bytes(gfx.PartColour), true)
	return b.Bytes(), nil
}

// asmRows writes one label and its data, 16 bytes a row; nibble clears the
// upper four bits (colour RAM).
func asmRows(b *bytes.Buffer, nl string, d source.Dialect, label string, data []byte, nibble bool) {
	b.WriteString(label)
	if d == source.KickAss || d == source.CA65 {
		b.WriteByte(':')
	}
	b.WriteString(nl)
	dir := source.Directive(d)
	for i := 0; i < len(data); i += 16 {
		b.WriteString("        " + dir + " ")
		end := min(i+16, len(data))
		parts := make([]string, 0, 16)
		for _, v := range data[i:end] {
			if nibble {
				v &= 15
			}
			parts = append(parts, fmt.Sprintf("$%02x", v))
		}
		b.WriteString(strings.Join(parts, ","))
		b.WriteString(nl)
	}
	b.WriteString(nl)
}
