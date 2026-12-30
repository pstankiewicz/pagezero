package mcp

import (
	"bytes"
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
	"strconv"
	"strings"
	"time"

	"pagezero/internal/animcap"
	"pagezero/internal/build"
	"pagezero/internal/c64/screen"
	"pagezero/internal/cli"
	"pagezero/internal/debugger"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/vice/binmon"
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

// graphicsUpper is the Unicode look-alike of each graphics screen code
// ($40-$7F, bit 7 clear) in the upper case/graphics character set, chosen by
// comparing the glyphs of the C64 character ROM with the Unicode box drawing,
// block element and shape characters (the lines that sit off the centre, the
// shifted lines of $44-$46 and so on, map to the centred line; the 3/8 blocks
// to the nearest block). $5C, $66 and $68 (dither patterns) have no look-alike
// and stay "▒" ("▒" is also the shade mode of the graphics option).
var graphicsUpper = [64]rune{
	'─', '♠', '│', '─', '─', '─', '─', '│', '│', '╮', '╰', '╯', '┗', '╲', '╱', '┏', // $40
	'┓', '●', '─', '♥', '│', '╭', '╳', '○', '♣', '│', '♦', '┼', '▒', '│', 'π', '◥', // $50
	' ', '▌', '▄', '▔', '▁', '▎', '▒', '▕', '▒', '◤', '▕', '├', '▗', '└', '┐', '▂', // $60
	'┌', '┴', '┬', '┤', '▎', '▍', '▐', '▔', '▀', '▃', '┛', '▖', '▝', '┘', '▘', '▚', // $70
}

// graphicsLower holds the codes whose glyph differs in the lower case
// character set (the others are the same as in the upper case set): $5E, $5F
// and $69 are dither patterns there, $7A is a check mark.
var graphicsLower = map[byte]rune{0x5E: '▒', 0x5F: '▒', 0x69: '▒', 0x7A: '✓'}

// Values of the graphics argument of the screen tools.
const (
	graphicsUnicode = "unicode"
	graphicsShade   = "shade"
)

// parseGraphics checks the graphics argument; empty is "unicode". msg is the
// refusal.
func parseGraphics(v string) (unicode bool, msg string) {
	switch v {
	case "", graphicsUnicode:
		return true, ""
	case graphicsShade:
		return false, ""
	}
	return false, `graphics is "unicode" or "shade".`
}

// screenGlyph is the text of one screen code (without the reverse bit) in
// the upper case or the lower case character set. A graphics character is
// its Unicode look-alike when unicode is set (see graphicsUpper), else "▒".
func screenGlyph(c byte, lower, unicode bool) rune {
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
	case c >= 64 && unicode:
		if lower {
			if r, ok := graphicsLower[c]; ok {
				return r
			}
		}
		return graphicsUpper[c-64]
	}
	return '▒'
}

// BASIC zero page addresses of the C64 the start gate looks at.
const (
	zpVarTab  = 0x2D // start of the variables: after the program text
	zpCurLin  = 0x39 // current BASIC line; the high byte is $FF in direct mode
	zpKeyLen  = 0xC6 // keys waiting in the keyboard buffer
	emptyProg = 0x0803
)

// setStartGate says, for the run that just started, whether wait_for_screen
// has to wait for the program to start. VICE's autostart boots the machine
// (the screen holds uninitialised RAM, then the BASIC banner), loads the
// program and types RUN; the gate holds matching back until that is done.
// It applies to C64 programs that load at $0801 (a BASIC program or a
// SYS stub); another program has no such start to wait for.
func (s *Server) setStartGate(ws *cli.Workspace, res *build.Result) {
	gate := false
	var head []byte
	end := 0
	if m, ok := ws.Project().MachineProfile(); ok && m.ID == "c64" && res != nil && res.OK {
		if f, err := os.Open(res.Output); err == nil {
			var b [2]byte
			if _, err := io.ReadFull(f, b[:]); err == nil && b[0] == 0x01 && b[1] == 0x08 {
				gate = true
				buf := make([]byte, 8)
				n, _ := io.ReadFull(f, buf)
				head = buf[:n]
				if fi, err := f.Stat(); err == nil && fi.Size() > 2 {
					end = 0x0801 + int(fi.Size()) - 2
				}
			}
			f.Close()
		}
	}
	s.cmu.Lock()
	s.gate, s.gateOpen, s.gateHead, s.gateEnd = gate, false, head, end
	s.gateLoaded, s.gateVar, s.gateKey = false, 0, 0
	s.cmu.Unlock()
}

// startedNow reports whether the program of a gated run has started: it is
// loaded (the end of the program is beyond an empty one) and RUN has left the
// keyboard buffer, or BASIC is running a line (garbage RAM before the boot has no program end). A machine code program that uses $2D/$2E itself is
// recognised by its bytes at $0801 instead. Once true it stays true for
// the run.
func (s *Server) startedNow(h debugger.Halted) bool {
	s.cmu.Lock()
	gate, open, head, progEnd := s.gate, s.gateOpen, s.gateHead, s.gateEnd
	loaded, loadedVar := s.gateLoaded, s.gateVar
	s.cmu.Unlock()
	if !gate || open {
		return true
	}
	zp, err := h.Read(debugger.BankRAM, zpVarTab, zpCurLin+2-zpVarTab)
	if err != nil {
		return false
	}
	key, err := h.Read(debugger.BankRAM, zpKeyLen, 1)
	if err != nil {
		return false
	}
	end := int(zp[0]) | int(zp[1])<<8
	running := zp[zpCurLin-zpVarTab+1] != 0xFF
	ok := end > emptyProg && (running || key[0] == 0)
	s.cmu.Lock()
	s.gateKey = key[0]
	s.cmu.Unlock()
	if !ok && len(head) > 0 {
		// A machine code program may use $2D/$2E as its own zero page, so
		// VARTAB says nothing. The program is in RAM (its first bytes are at
		// $0801) and RUN has been taken: BASIC runs a line, or the CPU is
		// in the program's own range. Uninitialised RAM before the boot
		// matches neither.
		//
		// The moment right after RUN is short, so the program is also
		// latched once seen in RAM: when RUN has left the buffer and its
		// first bytes or VARTAB are not what they were (the program cleared
		// the zero page or overwrote its own stub), it has started.
		mem, err := h.Read(debugger.BankRAM, emptyProg-2, len(head))
		if err == nil && bytes.Equal(mem, head) {
			if !loaded {
				s.cmu.Lock()
				s.gateLoaded, s.gateVar = true, end
				s.cmu.Unlock()
			}
			if key[0] == 0 {
				pc, perr := h.PC()
				ok = running || perr == nil && int(pc) >= emptyProg-2 && int(pc) < progEnd
				if !ok && loaded && end != loadedVar {
					ok = true
				}
			}
		} else if err == nil && loaded && key[0] == 0 {
			ok = true // the stub is gone: the program is running over it
		}
	}
	if ok {
		s.cmu.Lock()
		s.gateOpen = true
		s.cmu.Unlock()
	}
	return ok
}

// shot is a decoded text screen.
type shot struct {
	layout  textScreen
	codes   []byte
	colours []byte // nil unless asked for
	shade   bool   // graphics characters are "▒" (graphics: "shade")
	started bool   // the program of the run has started (see startedNow)
	cursor  int    // index of the cursor cell in codes, -1 when unknown
}

// steady is the screen codes without the blinking cursor: the KERNAL flips
// the reverse bit of the cursor cell about three times a second, so that
// bit does not count as a change. Other reverse cells do.
func (sh shot) steady() []byte {
	out := append([]byte(nil), sh.codes...)
	if sh.cursor >= 0 && sh.cursor < len(out) {
		out[sh.cursor] &^= 0x80
	}
	return out
}

// lines is the screen as text, one string a row, trailing blanks kept.
func (sh shot) lines() []string {
	out := make([]string, 0, sh.layout.rows)
	var sb strings.Builder
	for r := 0; r < sh.layout.rows; r++ {
		sb.Reset()
		for _, c := range sh.codes[r*sh.layout.cols : (r+1)*sh.layout.cols] {
			sb.WriteRune(screenGlyph(c, sh.layout.lower, !sh.shade))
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
func (s *Server) readScreen(machineID string, colours, unicode bool) (shot, error) {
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
		sh = shot{layout: ts, codes: codes, shade: !unicode, started: s.startedNow(h), cursor: -1}
		if machineID == "c64" || machineID == "vic20" {
			// the KERNAL's cursor column ($D3) and row ($D6)
			if cz, err := h.Read(debugger.BankRAM, 0xD3, 4); err == nil {
				if col, row := int(cz[0]), int(cz[3]); col < ts.cols && row < ts.rows {
					sh.cursor = row*ts.cols + col
				}
			}
		}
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
		return "", nil, errResult(s.withGone("No program is running. Call run first."))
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

var graphicsProp = map[string]any{
	"type": "string", "enum": []string{graphicsUnicode, graphicsShade},
	"description": "How PETSCII graphics characters appear in the text: \"unicode\" (default) gives look-alikes such as ─ │ ┼ ♠ ▌ █, " +
		"\"shade\" gives ▒ for every one.",
}

var toolScreen = &tool{
	name: "screen", title: "Read the text screen", readOnly: false,
	description: "Read the text screen of the running program (C64: 40x25 from the screen the VIC shows now, after the VIC bank " +
		"in $DD00 and the screen base in $D018; VIC-20: its size and place from the VIC). Letters follow the character set " +
		"(upper case set: capitals; lower case set: both cases); a PETSCII graphics character is its Unicode look-alike (box " +
		"drawing, suits, blocks, ╱╲╳ ● ○ π; the dither patterns stay ▒), or ▒ for every one with graphics \"shade\". reverse marks reverse cells with #. " +
		"Works while the program runs (it pauses for the read) or is stopped. colours adds the colour RAM (0-15 a cell); " +
		"png writes a picture of the visible display (320x200 without border, or with border true 384x272 on PAL and 384x247 on NTSC with the border VICE shows; " +
		"the last frame VICE drew, also when stopped) to a .png file in the project's build folder (C64 only).",
	schema: obj(map[string]any{
		"colours":  boolProp("Also return the colour RAM, one row of hex digits a screen row."),
		"codes":    boolProp("Also return the screen codes, one row of hex bytes a screen row."),
		"graphics": graphicsProp,
		"png":      strProp("Write a screenshot to this file: a .png path inside the build folder (build/...).", maxPathArg),
		"border": boolProp("With png: include the border around the display window, as VICE's own window shows it: 384x272 pixels on PAL " +
			"(35 lines above the 320x200 window, 37 below, 32 pixels at each side), 384x247 on NTSC (23 above, 24 below). Default false: " +
			"320x200 as before. Needs png. Finds what a raster interrupt writes to $D020 in the border (the grey dots of the VIC-II 8565)."),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Colours  bool   `json:"colours"`
			Codes    bool   `json:"codes"`
			PNG      string `json:"png"`
			Border   bool   `json:"border"`
			Graphics string `json:"graphics"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Border && a.PNG == "" {
			return errResult("border needs png: give the .png path in the build folder.")
		}
		unicode, msg := parseGraphics(a.Graphics)
		if msg != "" {
			return errResult(msg)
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
		sh, err := s.readScreen(mach, a.Colours, unicode)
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
			src, note, err := s.writeScreenshot(pngAbs, a.Border)
			if err != nil {
				return errResult("The text was read, but the screenshot failed: " + cli.OneLine(err.Error(), 200))
			}
			out["png"], out["source"] = pngRel, src
			if note != "" {
				out["note"] = note
			}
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
	return buildArgPath(root, p, ext, "png", "build/screen.png")
}

// buildArgPath is buildFilePath for the argument arg, with example as the
// sample path in the refusal.
func buildArgPath(root, p, ext, arg, example string) (rel, abs, msg string) {
	rel, abs, err := projectPath(root, p)
	if err != nil {
		return "", "", arg + ": " + err.Error()
	}
	if !hasBuildPrefix(rel) {
		return "", "", arg + " must be a path in the build folder, such as " + example + "."
	}
	if !strings.EqualFold(filepath.Ext(rel), ext) {
		return "", "", arg + " must end in " + ext + "."
	}
	if m := checkWritableReal(root, abs); m != "" {
		return "", "", m
	}
	return rel, abs, ""
}

// memoryPicture draws the display from the memory the VIC sees now (screen
// RAM, colour RAM, the character set from RAM or from the character ROM that
// the user's VICE reads out, the registers, the sprites), as the IDE's
// screen view does. It is the picture of a stopped program: the last frame
// VICE rendered can be older than the memory. Raster splits do not show.
func (s *Server) memoryPicture() (pix []byte, w, h int, err error) {
	var sn screen.Snapshot
	err = s.controller().WithHalted(func(hl debugger.Halted) error {
		vic, err := hl.Read(debugger.BankIO, 0xD000, 0x2F)
		if err != nil {
			return err
		}
		cia, err := hl.Read(debugger.BankIO, 0xDD00, 1)
		if err != nil {
			return err
		}
		col, err := hl.Read(debugger.BankIO, 0xD800, 1000)
		if err != nil {
			return err
		}
		// Only the 16 KiB the VIC sees are read, from RAM (never ROM or I/O).
		bank := 3 - int(cia[0]&3)
		mem, err := hl.Read(debugger.BankRAM, uint16(bank*0x4000), 0x4000)
		if err != nil {
			return err
		}
		ram := make([]byte, 0x10000)
		copy(ram[bank*0x4000:], mem)
		rom, err := hl.Read(debugger.BankROM, 0xD000, 0x1000)
		if err != nil || len(rom) != 0x1000 {
			rom = nil // the picture shows RAM character sets only
		}
		sn = screen.Snapshot{RAM: ram, VIC: vic, ColorRAM: col, CIA2PortA: cia[0], CharROM: rom}
		return nil
	})
	if err != nil {
		return nil, 0, 0, err
	}
	var r screen.Renderer
	idx, _ := r.Indexed(&sn)
	return append([]byte(nil), idx...), screen.Width, screen.Height, nil
}

// cropMemory cuts the visible display window out of the full-size picture
// that memoryPicture draws, so it has the size of VICE's visible area.
func cropMemory(pix []byte, w, h int) ([]byte, int, int, bool) {
	r := screen.DisplayRect
	if w != screen.Width || h != screen.Height || len(pix) < w*h {
		return nil, 0, 0, false
	}
	out := make([]byte, 0, r.Dx()*r.Dy())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		out = append(out, pix[y*w+r.Min.X:y*w+r.Max.X]...)
	}
	return out, r.Dx(), r.Dy(), true
}

// Notes of a screenshot taken while the program is stopped.
const (
	pausedViceNote = "The picture is VICE's own last drawn frame, which shows both sides of a raster split. The program stopped " +
		"in the middle of a frame, so the lines below the raster line of the stop (and the ones above it, if VICE had not drawn " +
		"them yet) can still be from the previous frame."
	memoryNote = "VICE's frame could not be read, so the picture is built from memory and the VIC registers of the moment of the stop; " +
		"it cannot show raster splits (register changes during the frame)."
)

// writeScreenshot writes the display as a PNG with the VIC colours: the
// visible area (320x200) of the last frame VICE drew, whether the program
// runs or is stopped.
//
// source says where the picture came from: "vice" (VICE's frame) or
// "memory" (drawn from the registers at the stop, only when VICE's frame
// cannot be read of a stopped program). note explains a stopped picture.
func (s *Server) writeScreenshot(abs string, border bool) (source, note string, err error) {
	stopped := false
	if d := s.controller().Debug(); d != nil && d.Status().Stopped() {
		stopped = true
	}
	source = "vice"
	var pix []byte
	var w, h int
	var d binmon.Display
	d, err = s.controller().ScreenPicture()
	if err == nil {
		if border {
			var full bool
			pix, w, h, full, err = animcap.BorderPicture(d, nil)
			if err == nil && full {
				note = "VICE's frame has an unexpected size, so the picture is the whole grab (" + strconv.Itoa(w) + "x" + strconv.Itoa(h) + ")."
			}
		} else {
			pix, w, h, err = animcap.Picture(d, true, nil)
		}
	}
	if err == nil && stopped {
		note = strings.TrimSpace(pausedViceNote + " " + note)
	}
	if err != nil && stopped {
		var mw, mh int
		var mp []byte
		mp, mw, mh, err = s.memoryPicture()
		if err == nil {
			if border {
				// the memory picture is drawn with the PAL border (384x272)
				if mw != screen.Width || mh != screen.Height || len(mp) < mw*mh {
					err = errors.New("bad memory picture")
				}
				pix, w, h = mp[:mw*mh], mw, mh
			} else {
				var ok bool
				if pix, w, h, ok = cropMemory(mp, mw, mh); !ok {
					err = errors.New("bad memory picture")
				}
			}
		}
		source, note = "memory", memoryNote
	}
	if err != nil {
		return source, "", err
	}
	pal := make(color.Palette, 16)
	for i := range pal {
		pal[i] = screen.Pepto[i]
	}
	img := &image.Paletted{Pix: pix, Stride: w, Rect: image.Rect(0, 0, w, h), Palette: pal}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return source, "", err
	}
	return source, note, fsutil.WriteAtomic(abs, 0o644, func(wr io.Writer) error {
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
		"to the next), or the timeout passes (at most 600 s). Returns found, the seconds waited and the screen lines. The screen " +
		"is read about five times a second; each read pauses the program for a moment. Right after run, matching begins only when " +
		"the program has started (BASIC loaded and RUN typed by the autostart; a C64 program that loads at $0801), so the boot " +
		"screen never matches; started false in the answer says it had not by the end. Graphics characters are as in screen. " +
		"A stop or pause call ends the wait early. With warp the emulator runs without its speed limit until the text shows (or the wait ends). With stable_ms the screen must also have stayed unchanged that long (text may then " +
		"be left out: wait for the screen to settle). The blinking cursor does not count as a change (its cell is compared without the reverse bit), " +
		"so stable_ms matches at INPUT and READY.",
	schema: obj(map[string]any{
		"text":            strProp("The text to wait for, 1 to 200 characters. Optional with stable_ms.", 200),
		"timeout_seconds": intProp("How long to wait, 1 to 600. Default 10.", 1, 600),
		"warp":            boolProp("Run without the speed limit while waiting (VICE warp), and put the speed back at the end unless run had warp on."),
		"stable_ms":       intProp("Also require the screen (its text codes, not the blinking cursor) to stay unchanged for this many milliseconds, 100 to 10000.", 100, 10000),
		"graphics":        graphicsProp,
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Text     string `json:"text"`
			Timeout  int    `json:"timeout_seconds"`
			Stable   int    `json:"stable_ms"`
			Warp     bool   `json:"warp"`
			Graphics string `json:"graphics"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		unicode, msg := parseGraphics(a.Graphics)
		if msg != "" {
			return errResult(msg)
		}
		if a.Stable < 0 || a.Stable > 10000 || a.Stable != 0 && a.Stable < 100 {
			return errResult("stable_ms is 100 to 10000.")
		}
		if a.Text == "" && a.Stable == 0 || len(a.Text) > 200 || strings.ContainsAny(a.Text, "\r\n") {
			return errResult("text is 1 to 200 characters on one line (or leave it out with stable_ms).")
		}
		if a.Timeout < 0 || a.Timeout > 600 {
			return errResult("timeout_seconds is 1 to 600.")
		}
		if a.Timeout == 0 {
			a.Timeout = 10
		}
		// A stopped emulator: the screen is read once, and found answers as
		// when it runs. Only a miss is refused (it would wait for nothing).
		stoppedRefusal := s.stoppedRefusal()
		mach, _, r := s.liveMachine()
		if r != nil {
			return r
		}
		start := time.Now()
		if a.Warp && stoppedRefusal == nil {
			s.cmu.Lock()
			already := s.warpOn
			s.cmu.Unlock()
			if !already {
				if err := s.controller().SetWarp(true); err != nil {
					return errResult("Cannot turn warp on: " + cli.OneLine(err.Error(), 200))
				}
				defer s.controller().SetWarp(false)
			}
		}
		seen := s.intr.Load()
		var lines []string
		var readErr error
		found, started := false, true
		next := time.Time{}
		var lastCodes []byte
		var changed time.Time
		stable := false
		s.wait(ctx, time.Duration(a.Timeout)*time.Second, func() bool {
			if s.intr.Load() != seen || !s.controller().Status().Running {
				return true
			}
			if stoppedRefusal == nil {
				// the emulator stopped during the wait: read once more and end
				if stoppedRefusal = s.stoppedRefusal(); stoppedRefusal != nil {
					next = time.Time{}
				}
			}
			if time.Now().Before(next) {
				return false
			}
			next = time.Now().Add(200 * time.Millisecond)
			sh, err := s.readScreen(mach, false, unicode)
			if err != nil {
				readErr = err
				return true
			}
			lines = sh.lines()
			started = sh.started
			if st := sh.steady(); !bytes.Equal(st, lastCodes) {
				lastCodes, changed = st, time.Now()
			}
			stable = a.Stable == 0 || stoppedRefusal != nil || time.Since(changed) >= time.Duration(a.Stable)*time.Millisecond
			found = started && (a.Text == "" || screenHas(lines, a.Text)) && stable
			return found || stoppedRefusal != nil
		})
		if readErr != nil {
			return screenError(readErr)
		}
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		if stoppedRefusal != nil && !found {
			return stoppedRefusal
		}
		out := map[string]any{"found": found, "seconds": time.Since(start).Round(10 * time.Millisecond).Seconds(), "lines": lines}
		if a.Stable > 0 {
			out["stable"] = found && stable
		}
		if !started {
			out["started"] = false
			out["message"] = "The program had not started when the wait ended (BASIC not loaded or RUN not yet run), so the screen was not matched."
		}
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

// autostartWait is how long run waits for the autostart to start the
// program of a gated run, counted from the moment the machine showed the
// BASIC banner or READY. (the KERNAL reached the prompt), so a slow boot is
// not taken for a failed start; bootWait bounds the whole wait, banner or not.
var (
	autostartWait = 20 * time.Second
	bootWait      = 120 * time.Second
)

// waitAutostart waits until the program of a gated run has started. It gives
// up autostartWait after the prompt first showed, or after bootWait when it
// never did. A debugger that is stopped (a breakpoint during the boot, an
// error) ends the wait at once: the run stands at the stop, and the time
// counts only while the CPU runs. It reports whether the program started (or
// the session stopped), and certain, when it did not, whether the failure is
// sure: the program never reached RAM or RUN still waits in the keyboard
// buffer. Otherwise the check may only have missed the start.
func (s *Server) waitAutostart(ctx context.Context, mach string) (started, certain bool, err error) {
	s.cmu.Lock()
	gated := s.gate
	s.cmu.Unlock()
	if !gated {
		return true, false, nil
	}
	ctl := s.controller()
	var prompt time.Time
	var rerr error
	var ran time.Duration // time the CPU ran
	last := time.Now()
	seen := s.intr.Load()
	s.wait(ctx, bootWait+time.Minute, func() bool {
		now := time.Now()
		if s.intr.Load() != seen || !ctl.Status().Running {
			return true
		}
		if d := ctl.Debug(); d != nil && d.Status().Stopped() {
			started = true
			return true
		}
		ran += now.Sub(last)
		last = now
		sh, err := s.readScreen(mach, false, true)
		if err != nil {
			rerr = err
			return true
		}
		if sh.started {
			started = true
			return true
		}
		if prompt.IsZero() && screenHasAny(sh.lines(), "basic v2", "ready.") {
			prompt = time.Now()
		}
		return !prompt.IsZero() && time.Since(prompt) > autostartWait || ran > bootWait
	})
	if !started && rerr == nil {
		s.cmu.Lock()
		certain = !s.gateLoaded || s.gateKey != 0
		s.cmu.Unlock()
	}
	return started, certain, rerr
}

// breakWait is how long run watches the screen of a start that has no gate
// (a disk image: the autostart loads it by itself) for a BREAK, counted from
// the start of the emulator. It is a variable for the tests.
var breakWait = 6 * time.Second

// screenBreak returns the first screen line that shows BASIC's BREAK: the
// "?BREAK  ERROR" of a load that was stopped, or "BREAK" / "BREAK IN n" of a
// program that was stopped (RUN/STOP). It returns "" when there is none.
// The scan is linear in the size of the screen.
func screenBreak(lines []string) string {
	for _, l := range lines {
		t := strings.ToUpper(strings.TrimSpace(l))
		if strings.HasPrefix(t, "?BREAK") || t == "BREAK" || strings.HasPrefix(t, "BREAK IN ") {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

// screenBooting reports whether the screen still shows the boot or the load
// of a start (nothing yet, the BASIC banner, READY., LOAD, SEARCHING,
// LOADING): the program has not taken the screen over.
func screenBooting(lines []string) bool {
	blank := true
	for _, l := range lines {
		t := strings.ToLower(l)
		if strings.TrimSpace(t) != "" {
			blank = false
		}
		if strings.Contains(t, "basic v2") || strings.Contains(t, "ready.") || strings.Contains(t, "load") ||
			strings.Contains(t, "searching") || strings.Contains(t, "break") {
			return true
		}
	}
	return blank
}

// waitBreak watches the text screen of a run whose program is started by the
// emulator's own autostart (a disk) for BASIC's BREAK, up to breakWait while
// the screen still shows the boot or the load. It returns the BREAK line, or
// "" when none showed (the program started, the time passed or the screen
// cannot be read). A BREAK during the load is a start that failed: keys that
// reached the C64 (RUN/STOP) stopped it.
func (s *Server) waitBreak(ctx context.Context, mach string) string {
	ctl := s.controller()
	seen := s.intr.Load()
	var found string
	next := time.Time{}
	deadline := time.Now().Add(breakWait)
	s.wait(ctx, breakWait+time.Second, func() bool {
		if s.intr.Load() != seen || !ctl.Status().Running {
			return true
		}
		now := time.Now()
		if now.Before(next) {
			return false
		}
		next = now.Add(250 * time.Millisecond)
		sh, err := s.readScreen(mach, false, true)
		if err != nil {
			return true
		}
		lines := sh.lines()
		if found = screenBreak(lines); found != "" {
			return true
		}
		return !screenBooting(lines) || !now.Before(deadline)
	})
	return found
}

// screenHasAny reports whether the screen shows any of the texts.
func screenHasAny(lines []string, texts ...string) bool {
	for _, t := range texts {
		if screenHas(lines, t) {
			return true
		}
	}
	return false
}

// waitStarted waits up to d until the program of the run has started (the
// start gate is open); a run without a gate has. It reports false when the
// time passed first, and an error when the memory cannot be read.
func (s *Server) waitStarted(ctx context.Context, d time.Duration) (bool, error) {
	s.cmu.Lock()
	gated := s.gate
	s.cmu.Unlock()
	if !gated {
		return true, nil
	}
	ctl := s.controller()
	started := false
	var rerr error
	seen := s.intr.Load()
	s.wait(ctx, d, func() bool {
		if s.intr.Load() != seen || !ctl.Status().Running {
			return true
		}
		rerr = ctl.WithHalted(func(h debugger.Halted) error {
			started = s.startedNow(h)
			return nil
		})
		return started || rerr != nil
	})
	return started, rerr
}
