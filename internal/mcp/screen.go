package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/animcap"
	"pagezero/internal/c64/screen"
	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// The text screen tools: screen reads the text screen of the running
// program, wait_for_screen waits for a text on it.

// textScreen is where a machine's text screen is and how it looks now.
type textScreen struct {
	cols, rows int
	addr       uint16 // screen RAM as the VIC sees it
	colour     uint16 // colour RAM (I/O)
	lower      bool   // the lower/upper case character set of the ROM
	charset    string // "rom upper", "rom lower" or "ram $xxxx"
}

// errNoScreenMachine is the refusal for a machine whose screen the tools do
// not read.
var errNoScreenMachine = errors.New("the screen tools read the text screen of the C64 and the VIC-20 only")

// screenLayout reads the video chip's registers (halted) and says where the
// text screen is.
func screenLayout(machineID string, h debugger.Halted) (textScreen, error) {
	switch machineID {
	case "c64":
		cia, err := h.Read(debugger.BankIO, 0xDD00, 1)
		if err != nil {
			return textScreen{}, err
		}
		vic, err := h.Read(debugger.BankIO, 0xD018, 1)
		if err != nil {
			return textScreen{}, err
		}
		return c64Layout(cia[0], vic[0]), nil
	case "vic20":
		r, err := h.Read(debugger.BankIO, 0x9002, 4) // $9002 to $9005
		if err != nil {
			return textScreen{}, err
		}
		return vic20Layout(r[0], r[1], r[3]), nil
	}
	return textScreen{}, errNoScreenMachine
}

// c64Layout is the C64's text screen for the values of $DD00 (VIC bank,
// inverted) and $D018 (screen and character base).
func c64Layout(dd00, d018 byte) textScreen {
	bank := uint32(3-dd00&3) * 0x4000
	ts := textScreen{cols: 40, rows: 25, colour: 0xD800}
	ts.addr = uint16(bank + uint32(d018>>4)*0x400)
	chars := uint32(d018>>1&7) * 0x800
	if (bank == 0 || bank == 0x8000) && (chars == 0x1000 || chars == 0x1800) {
		ts.lower = chars == 0x1800
		ts.charset = "rom upper"
		if ts.lower {
			ts.charset = "rom lower"
		}
	} else {
		ts.charset = fmt.Sprintf("ram $%04X", bank+chars)
	}
	return ts
}

// vic20Layout is the VIC-20's text screen for $9002 (columns, screen bit 9),
// $9003 (rows) and $9005 (screen and character base).
func vic20Layout(r9002, r9003, r9005 byte) textScreen {
	ts := textScreen{cols: int(r9002 & 0x7F), rows: int(r9003 & 0x7E >> 1)}
	ts.cols, ts.rows = min(max(ts.cols, 1), 32), min(max(ts.rows, 1), 32)
	// VIC address bit 13 is the inverse of the CPU's A15
	a := uint32(r9005&0x70)<<6 | uint32(r9002&0x80)<<2
	if r9005&0x80 == 0 {
		a |= 0x8000
	}
	ts.addr = uint16(a)
	ts.colour = 0x9400
	if r9002&0x80 != 0 {
		ts.colour = 0x9600
	}
	switch r9005 & 0x0F {
	case 0:
		ts.charset = "rom upper"
	case 1: // the ROM's reversed sets
		ts.charset = "rom upper (reversed)"
	case 3:
		ts.charset, ts.lower = "rom lower (reversed)", true
	case 2:
		ts.charset, ts.lower = "rom lower", true
	default:
		c := uint32(r9005&0x07) << 10
		if r9005&0x08 == 0 {
			c |= 0x8000
		}
		ts.charset = fmt.Sprintf("ram $%04X", c)
	}
	return ts
}

// screenGlyph is the text of one screen code (without the reverse bit) in
// the upper case or the lower case character set. A graphics character is
// "▒".
func screenGlyph(c byte, lower bool) rune {
	c &= 0x7F
	switch {
	case c == 0:
		return '@'
	case c >= 1 && c <= 26:
		if lower {
			return rune('a' + c - 1)
		}
		return rune('A' + c - 1)
	case c == 27:
		return '['
	case c == 28:
		return '£'
	case c == 29:
		return ']'
	case c == 30:
		return '↑'
	case c == 31:
		return '←'
	case c >= 32 && c < 64:
		return rune(c)
	case lower && c >= 65 && c <= 90:
		return rune('A' + c - 65)
	case c == 96:
		return ' ' // shifted space
	}
	return '▒'
}

// shot is a decoded text screen.
type shot struct {
	layout  textScreen
	codes   []byte
	colours []byte // nil unless asked for
}

// lines is the screen as text, one string a row, trailing blanks kept.
func (sh shot) lines() []string {
	out := make([]string, 0, sh.layout.rows)
	var sb strings.Builder
	for r := 0; r < sh.layout.rows; r++ {
		sb.Reset()
		for _, c := range sh.codes[r*sh.layout.cols : (r+1)*sh.layout.cols] {
			sb.WriteRune(screenGlyph(c, sh.layout.lower))
		}
		out = append(out, sb.String())
	}
	return out
}

// reverse marks the reverse cells: "#" reverse, "." not; nil when there are
// none.
func (sh shot) reverse() []string {
	any := false
	for _, c := range sh.codes {
		if c&0x80 != 0 {
			any = true
			break
		}
	}
	if !any {
		return nil
	}
	out := make([]string, 0, sh.layout.rows)
	for r := 0; r < sh.layout.rows; r++ {
		b := make([]byte, sh.layout.cols)
		for i, c := range sh.codes[r*sh.layout.cols : (r+1)*sh.layout.cols] {
			b[i] = '.'
			if c&0x80 != 0 {
				b[i] = '#'
			}
		}
		out = append(out, string(b))
	}
	return out
}

// readScreen reads the text screen of the running emulator (one halt).
func (s *Server) readScreen(machineID string, colours bool) (shot, error) {
	var sh shot
	err := s.controller().WithHalted(func(h debugger.Halted) error {
		ts, err := screenLayout(machineID, h)
		if err != nil {
			return err
		}
		n := ts.cols * ts.rows
		if int(ts.addr)+n > 0x10000 {
			return errors.New("the screen does not fit in memory")
		}
		codes, err := h.Read(debugger.BankRAM, ts.addr, n)
		if err != nil {
			return err
		}
		sh = shot{layout: ts, codes: codes}
		if colours {
			col, err := h.Read(debugger.BankIO, ts.colour, n)
			if err != nil {
				return err
			}
			for i := range col {
				col[i] &= 15
			}
			sh.colours = col
		}
		return nil
	})
	return sh, err
}

// liveMachine checks that a program runs and returns the machine of the
// project.
func (s *Server) liveMachine() (string, *cli.Workspace, *toolResult) {
	ws, r := s.open("")
	if r != nil {
		return "", nil, r
	}
	if !s.controller().Status().Running {
		return "", nil, errResult("No program is running. Call run first.")
	}
	m, ok := ws.Project().MachineProfile()
	if !ok {
		return "", nil, errResult("The project names no machine PageZero knows.")
	}
	return m.ID, ws, nil
}

func screenError(err error) *toolResult {
	switch {
	case errors.Is(err, errNoScreenMachine):
		return errResult("This project's machine has no screen the tool reads: " + err.Error() + ".")
	case errors.Is(err, ide.ErrNoSession):
		return errResult("No program is running. Call run first.")
	}
	return errResult("Cannot read the screen: " + cli.OneLine(err.Error(), 200))
}

var toolScreen = &tool{
	name: "screen", title: "Read the text screen", readOnly: false,
	description: "Read the text screen of the running program (C64: 40x25 from the screen the VIC shows now, after the VIC bank " +
		"in $DD00 and the screen base in $D018; VIC-20: its size and place from the VIC). Letters follow the character set " +
		"(upper case set: capitals; lower case set: both cases); a graphics character is ▒. reverse marks reverse cells with #. " +
		"Works while the program runs (it pauses for the read) or is stopped. colours adds the colour RAM (0-15 a cell); " +
		"png writes a picture of the whole display to a .png file in the project's build folder (C64 only).",
	schema: obj(map[string]any{
		"colours": boolProp("Also return the colour RAM, one row of hex digits a screen row."),
		"codes":   boolProp("Also return the screen codes, one row of hex bytes a screen row."),
		"png":     strProp("Write a screenshot to this file: a .png path inside the build folder (build/...).", maxPathArg),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Colours bool   `json:"colours"`
			Codes   bool   `json:"codes"`
			PNG     string `json:"png"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		mach, ws, r := s.liveMachine()
		if r != nil {
			return r
		}
		var pngRel, pngAbs string
		if a.PNG != "" {
			if msg := pngMachineRefusal(mach); msg != "" {
				return errResult(msg)
			}
			var msg string
			pngRel, pngAbs, msg = buildFilePath(ws.Project().Root, a.PNG, ".png")
			if msg != "" {
				return errResult(msg)
			}
		}
		sh, err := s.readScreen(mach, a.Colours)
		if err != nil {
			return screenError(err)
		}
		lines := sh.lines()
		out := map[string]any{
			"columns": sh.layout.cols, "rows": sh.layout.rows,
			"address": fmt.Sprintf("$%04X", sh.layout.addr), "charset": sh.layout.charset,
			"lines": lines,
		}
		text := strings.Join(lines, "\n")
		if rev := sh.reverse(); rev != nil {
			out["reverse"] = rev
		}
		if a.Colours {
			out["colours"] = hexRows(sh.colours, sh.layout.cols, "%x")
		}
		if a.Codes {
			out["codes"] = hexRows(sh.codes, sh.layout.cols, "%02x")
		}
		if a.PNG != "" {
			if err := s.writeScreenshot(pngAbs); err != nil {
				return errResult("The text was read, but the screenshot failed: " + cli.OneLine(err.Error(), 200))
			}
			out["png"] = pngRel
		}
		b, _ := marshal(out)
		return textResult(text+"\n\n"+string(b), out)
	},
}

func hexRows(b []byte, cols int, f string) []string {
	out := make([]string, 0, len(b)/cols)
	var sb strings.Builder
	for i := 0; i+cols <= len(b); i += cols {
		sb.Reset()
		for _, v := range b[i : i+cols] {
			fmt.Fprintf(&sb, f, v)
		}
		out = append(out, sb.String())
	}
	return out
}

// pngMachineRefusal is the refusal of a screenshot on a machine whose
// display colours the tool cannot draw. The grab gives VIC-I palette
// indices on the VIC-20, and PageZero has no table for them (the C64 table
// would show another picture).
func pngMachineRefusal(machineID string) string {
	if machineID == "vic20" {
		return "png is not available on the VIC-20: its display colours are not the C64's and PageZero has no table for them. Read the text with the screen tool (colours gives the colour RAM)."
	}
	return ""
}

// buildFilePath checks a path for a file the tools write: inside the
// project, in its build folder, with the extension ext, and writable by the
// write rules. msg is the refusal.
func buildFilePath(root, p, ext string) (rel, abs, msg string) {
	rel, abs, err := projectPath(root, p)
	if err != nil {
		return "", "", "png: " + err.Error()
	}
	if !hasBuildPrefix(rel) {
		return "", "", "png must be a path in the build folder, such as build/screen.png."
	}
	if !strings.EqualFold(filepath.Ext(rel), ext) {
		return "", "", "png must end in " + ext + "."
	}
	if m := checkWritableReal(root, abs); m != "" {
		return "", "", m
	}
	return rel, abs, ""
}

// writeScreenshot grabs the display and writes it as a PNG (the visible
// area, VIC colours).
func (s *Server) writeScreenshot(abs string) error {
	d, err := s.controller().ScreenPicture()
	if err != nil {
		return err
	}
	pix, w, h, err := animcap.Picture(d, true, nil)
	if err != nil {
		return err
	}
	pal := make(color.Palette, 16)
	for i := range pal {
		pal[i] = screen.Pepto[i]
	}
	img := &image.Paletted{Pix: pix, Stride: w, Rect: image.Rect(0, 0, w, h), Palette: pal}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return fsutil.WriteAtomic(abs, 0o644, func(wr io.Writer) error {
		return png.Encode(wr, img)
	})
}

// screenHas reports whether the screen shows text: in a row, or across the
// rows read as one line (text that wraps), in any letter case.
func screenHas(lines []string, text string) bool {
	want := strings.ToLower(text)
	for _, l := range lines {
		if strings.Contains(strings.ToLower(l), want) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(strings.Join(lines, "")), want)
}

var toolWaitForScreen = &tool{
	name: "wait_for_screen", title: "Wait for text on the screen", readOnly: true,
	description: "Wait until the text screen of the running program shows a text (any letter case; a text may wrap from one row " +
		"to the next), or the timeout passes (at most 60 s). Returns found, the seconds waited and the screen lines. The screen " +
		"is read about five times a second; each read pauses the program for a moment. A stop or pause call ends the wait early.",
	schema: obj(map[string]any{
		"text":            strProp("The text to wait for, 1 to 200 characters.", 200),
		"timeout_seconds": intProp("How long to wait, 1 to 60. Default 10.", 1, 60),
	}, "text"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Text    string `json:"text"`
			Timeout int    `json:"timeout_seconds"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Text == "" || len(a.Text) > 200 || strings.ContainsAny(a.Text, "\r\n") {
			return errResult("text is 1 to 200 characters on one line.")
		}
		if a.Timeout < 0 || a.Timeout > 60 {
			return errResult("timeout_seconds is 1 to 60.")
		}
		if a.Timeout == 0 {
			a.Timeout = 10
		}
		mach, _, r := s.liveMachine()
		if r != nil {
			return r
		}
		start := time.Now()
		seen := s.intr.Load()
		var lines []string
		var readErr error
		found := false
		next := time.Time{}
		s.wait(ctx, time.Duration(a.Timeout)*time.Second, func() bool {
			if s.intr.Load() != seen || !s.controller().Status().Running {
				return true
			}
			if time.Now().Before(next) {
				return false
			}
			next = time.Now().Add(200 * time.Millisecond)
			sh, err := s.readScreen(mach, false)
			if err != nil {
				readErr = err
				return true
			}
			lines = sh.lines()
			found = screenHas(lines, a.Text)
			return found
		})
		if readErr != nil {
			return screenError(readErr)
		}
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		out := map[string]any{"found": found, "seconds": time.Since(start).Round(10 * time.Millisecond).Seconds(), "lines": lines}
		if !found && s.intr.Load() != seen {
			out["interrupted"] = true
		}
		if !s.controller().Status().Running {
			out["running"] = false
		}
		return okResult(out)
	},
}

// hasBuildPrefix reports whether rel is a path below the build folder; the
// case counts where the file system tells the cases apart.
func hasBuildPrefix(rel string) bool {
	const b = "build/"
	if len(rel) <= len(b) {
		return false
	}
	if project.FoldCase() {
		return strings.EqualFold(rel[:len(b)], b)
	}
	return rel[:len(b)] == b
}
