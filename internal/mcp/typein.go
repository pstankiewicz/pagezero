package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/prginfo"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The type_in_check tool: types the listing of a BASIC program into a fresh
// C64 and compares what BASIC stored with the build's own PRG, line by line.

// Limits of the type_in_check tool.
const (
	typeInMaxLines    = 2000    // lines checked in one call
	typeInMaxKeys     = 200_000 // PETSCII keys typed in one call
	typeInMaxFile     = 1 << 20 // bytes of the listing file
	typeInLogicalLine = 80      // characters of a C64 logical screen line
	typeInMaxRows     = 100     // mismatch rows returned (the counts are exact)
	typeInHexBytes    = 96      // bytes of a line shown as hex
	typeInMemCap      = 0xA000  // BASIC RAM ends below this address
	typeInMarker      = 0x033C  // cassette buffer: the end marker of the typing
	typeInDefaultSecs = 120
)

// basicLine is one stored BASIC line: its number and the bytes after the line
// number up to, not including, the closing zero (tokens and text).
type basicLine struct {
	Num  int
	Body []byte
}

// parseBasicLines reads the stored BASIC lines in data, the bytes of memory
// from address base on (the start of the program, $0801 on the C64). Each line
// is a link to the next line, the line number, the body and a zero; a link of
// 0 ends the program. Everything is checked: a link must point forward, inside
// data and just after the zero that ends the body, line numbers must rise and
// there are at most max lines. On a fault it returns the lines read so far and
// the error.
func parseBasicLines(data []byte, base, max int) ([]basicLine, error) {
	var out []basicLine
	pos, last := 0, -1
	for {
		if pos+2 > len(data) {
			return out, fmt.Errorf("the program ends at $%04X without the closing 0 link", base+pos)
		}
		link := int(data[pos]) | int(data[pos+1])<<8
		if link == 0 {
			return out, nil
		}
		if len(out) >= max {
			return out, fmt.Errorf("more than %d lines", max)
		}
		if pos+4 >= len(data) {
			return out, fmt.Errorf("the line at $%04X is cut off", base+pos)
		}
		next := link - base
		if next <= pos+4 || next > len(data) {
			return out, fmt.Errorf("the link $%04X of the line at $%04X leads outside the program or backwards", link, base+pos)
		}
		num := int(data[pos+2]) | int(data[pos+3])<<8
		if num <= last {
			return out, fmt.Errorf("line %d at $%04X does not follow line %d", num, base+pos, last)
		}
		zero := -1
		for i := pos + 4; i < next; i++ {
			if data[i] == 0 {
				zero = i
				break
			}
		}
		if zero != next-1 {
			return out, fmt.Errorf("the link of line %d at $%04X does not end at the zero that closes the line", num, base+pos)
		}
		out = append(out, basicLine{Num: num, Body: data[pos+4 : zero]})
		last = num
		pos = next
	}
}

// typeLine is one line of a listing to type: its number and the whole text.
type typeLine struct {
	Num  int
	Text string
}

// parseTypeText reads a listing in print form: one BASIC line a text line
// ("10 print ..."). Blank lines are skipped, a line "Variables:" and what
// follows it (the table export_listing can add) is ignored, CRLF is fine.
func parseTypeText(text string, max int) ([]typeLine, error) {
	var out []typeLine
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimRight(l, "\r \t")
		if strings.TrimSpace(l) == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(l), "variables:") {
			break
		}
		l = strings.TrimLeft(l, " \t")
		n, j := 0, 0
		for j < len(l) && l[j] >= '0' && l[j] <= '9' && j < 6 {
			n = n*10 + int(l[j]-'0')
			j++
		}
		if j == 0 || j == 6 || n > 63999 {
			return out, fmt.Errorf("text line %d does not start with a BASIC line number (0 to 63999): %s", i+1, cli.OneLine(l, 40))
		}
		if len(out) >= max {
			return out, fmt.Errorf("more than %d lines", max)
		}
		out = append(out, typeLine{Num: n, Text: l})
	}
	return out, nil
}

// lineSet is a set of BASIC line numbers written as "10,20-50,100-" ranges.
type lineSet []struct{ lo, hi int }

func parseLineSet(s string) (lineSet, error) {
	var set lineSet
	if len(s) > 400 {
		return nil, errors.New("lines is at most 400 characters")
	}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(strings.TrimSpace(lo))
		if err != nil || a < 0 || a > 63999 {
			return nil, fmt.Errorf("lines: %q is not a line number or a range such as 10-50", cli.OneLine(part, 40))
		}
		b := a
		if isRange {
			if strings.TrimSpace(hi) == "" {
				b = 63999
			} else if b, err = strconv.Atoi(strings.TrimSpace(hi)); err != nil || b < a || b > 63999 {
				return nil, fmt.Errorf("lines: %q is not a range such as 10-50", cli.OneLine(part, 40))
			}
		}
		set = append(set, struct{ lo, hi int }{a, b})
	}
	if len(set) == 0 {
		return nil, errors.New("lines names no line number")
	}
	return set, nil
}

func (s lineSet) has(n int) bool {
	for _, r := range s {
		if n >= r.lo && n <= r.hi {
			return true
		}
	}
	return false
}

// typeInRow is one line that was typed and read back differently.
type typeInRow struct {
	Line      int    `json:"line"`
	Expected  string `json:"expected"`
	Got       string `json:"got"`
	Truncated bool   `json:"truncated,omitempty"`
}

// typeInReport is what compareTypeIn finds.
type typeInReport struct {
	Matched    int
	Mismatches []typeInRow
	NMismatch  int
	Missing    []int // typed lines BASIC did not store
	Extra      []int // stored lines that were not typed
}

func hexCapped(b []byte) (string, bool) {
	if len(b) > typeInHexBytes {
		return fmt.Sprintf("%x", b[:typeInHexBytes]), true
	}
	return fmt.Sprintf("%x", b), false
}

// compareTypeIn compares the lines that were typed (the numbers in typed, in
// the order of typing) with the lines BASIC stored (got) by the build's own
// lines (want).
func compareTypeIn(typed []int, want, got []basicLine) typeInReport {
	w := make(map[int][]byte, len(want))
	for _, l := range want {
		w[l.Num] = l.Body
	}
	g := make(map[int][]byte, len(got))
	for _, l := range got {
		g[l.Num] = l.Body
	}
	var r typeInReport
	seen := map[int]bool{}
	for _, n := range typed {
		seen[n] = true
		gb, ok := g[n]
		if !ok {
			r.Missing = append(r.Missing, n)
			continue
		}
		if string(gb) == string(w[n]) {
			r.Matched++
			continue
		}
		r.NMismatch++
		if len(r.Mismatches) < typeInMaxRows {
			e, t1 := hexCapped(w[n])
			x, t2 := hexCapped(gb)
			r.Mismatches = append(r.Mismatches, typeInRow{Line: n, Expected: e, Got: x, Truncated: t1 || t2})
		}
	}
	for _, l := range got {
		if !seen[l.Num] {
			r.Extra = append(r.Extra, l.Num)
		}
	}
	return r
}

func capInts(v []int) []int {
	if len(v) > typeInMaxRows {
		return v[:typeInMaxRows]
	}
	return v
}

var toolTypeInCheck = &tool{
	name: "type_in_check", title: "Check that a listing types in to the same program",
	description: "Check a BASIC type-in listing the way a person would use it: start a fresh C64 in VICE (no program, VICE from the settings, no sound, " +
		"warp), type the listing into it as keys (NEW first, then each line and RETURN, through the KERNAL keyboard buffer, the " +
		"syntax of the type tool: letters are the unshifted keys, {control codes} by petcat name), read the BASIC program that BASIC " +
		"stored ($2B to $2D) and compare every typed line with the same line of the build's PRG, byte for byte. " +
		"The listing is the target's own (as export_listing writes it), or file: a text file in the project in print form, one BASIC " +
		"line a text line, such as the output of export_listing with case upper; lines picks line numbers (\"10,20-50,100-\"; " +
		"default all). Returns lines_checked, matched, mismatches (line, expected and got as hex, the bytes after the line number up " +
		"to the closing 0, capped), missing (typed, not stored: it did not enter), too_long (more than 80 characters, over the C64's " +
		"logical line: not typed), not_in_build (a file line the build has no line for) and extra (stored but not typed); ok is true when " +
		"nothing is wrong. At most 2000 lines and 200000 keys. A program must not be running (call stop first): the check starts its own VICE " +
		"and stops it.",
	schema: obj(map[string]any{
		"target":          strProp("BASIC or structured BASIC target. Default: the first one.", 100),
		"lines":           strProp("BASIC line numbers to check: numbers and ranges such as \"10,20-50,100-\". Default: all.", 400),
		"file":            strProp("A listing text file of the project in print form (forward slashes), instead of the target's own listing.", maxPathArg),
		"profile":         profileProp,
		"defines":         definesProp,
		"timeout_seconds": intProp("How long the whole check may take, 10 to 600. Default 120.", 10, 600),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target  string           `json:"target"`
			Lines   string           `json:"lines"`
			File    string           `json:"file"`
			Profile string           `json:"profile"`
			Defines map[string]int64 `json:"defines"`
			Timeout int              `json:"timeout_seconds"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Timeout == 0 {
			a.Timeout = typeInDefaultSecs
		}
		if a.Timeout < 10 || a.Timeout > 600 {
			return errResult("timeout_seconds is 10 to 600.")
		}
		var pick lineSet
		if a.Lines != "" {
			var err error
			if pick, err = parseLineSet(a.Lines); err != nil {
				return errResult(err.Error())
			}
		}
		ctl := s.controller()
		if st := ctl.Status(); st.Busy || st.Running {
			return errResult("A program is running or being built. Call stop first: the check starts its own VICE.")
		}
		b, r := s.buildListing(ctx, a.Target, "type_in_check", a.Profile, a.Defines)
		if r != nil {
			return r
		}
		if !b.mach.IsC64() {
			return errResult("type_in_check works on the C64 only.")
		}
		if len(b.prg) < 4 {
			return errResult("The program file is empty.")
		}
		load := int(b.prg[0]) | int(b.prg[1])<<8
		want, err := parseBasicLines(b.prg[2:], load, 1<<16)
		if err != nil {
			return errResult("The built program is not a BASIC program PageZero can read: " + cli.OneLine(err.Error(), 200) + ".")
		}
		// The text to type.
		var text string
		if a.File != "" {
			_, abs, err := projectPath(b.p.Root, a.File)
			if err != nil {
				return errResult(err.Error())
			}
			data, err := fsutil.ReadCapped(abs, typeInMaxFile)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return errResult("The file " + cli.OneLine(a.File, 100) + " does not exist.")
				}
				return errResult("Cannot read the file: " + cli.OneLine(err.Error(), 200))
			}
			text = string(data)
		} else {
			info, err := prginfo.Analyze(b.prg)
			if err != nil || len(info.Listings) == 0 {
				return errResult("This program has no BASIC listing to type.")
			}
			text = prginfo.ExportText(info.Listings[0], prginfo.ExportOptions{})
		}
		all, err := parseTypeText(text, 1<<16)
		if err != nil {
			return errResult(cli.OneLine(err.Error(), 300) + ".")
		}
		wantNum := map[int]bool{}
		for _, l := range want {
			wantNum[l.Num] = true
		}
		var (
			typedNums  []int
			tooLong    []int
			notInBuild []int
			typedLines int
		)
		keys := []byte("NEW\r")
		for _, l := range all {
			if pick != nil && !pick.has(l.Num) {
				continue
			}
			if typedLines+len(tooLong)+len(notInBuild) >= typeInMaxLines {
				return errResult(fmt.Sprintf("More than %d lines to check. Pick fewer with lines.", typeInMaxLines))
			}
			if !wantNum[l.Num] {
				notInBuild = append(notInBuild, l.Num)
				continue
			}
			k, err := petsciiKeys(l.Text)
			if err != nil {
				return errResult(fmt.Sprintf("Line %d cannot be typed: %s.", l.Num, cli.OneLine(err.Error(), 200)))
			}
			if len(k) > typeInLogicalLine {
				tooLong = append(tooLong, l.Num)
				continue
			}
			keys = append(append(keys, k...), 0x0d)
			typedNums = append(typedNums, l.Num)
			typedLines++
			if len(keys) > typeInMaxKeys {
				return errResult(fmt.Sprintf("More than %d keys to type. Pick fewer lines with lines.", typeInMaxKeys))
			}
		}
		if typedLines == 0 && len(tooLong) == 0 && len(notInBuild) == 0 {
			return errResult("There is no line to check: the listing has no line in lines.")
		}
		out := map[string]any{"target": b.ws.Target(), "output": b.doc.Output, "lines_checked": typedLines + len(tooLong) + len(notInBuild), "typed_lines": typedLines, "typed_keys": len(keys)}
		began := time.Now()
		tctx, cancel := context.WithTimeout(ctx, time.Duration(a.Timeout)*time.Second)
		defer cancel()
		var got []basicLine
		var memNote string
		if typedLines > 0 {
			var res typeInResult
			res, err = s.typeInVICE(tctx, ctl, b.p.Root, b.mach, keys)
			if err != nil {
				if ctx.Err() != nil {
					return errResult("Cancelled.")
				}
				if errors.Is(err, context.DeadlineExceeded) {
					return errResult(fmt.Sprintf("The check ran out of time (%d seconds). Pick fewer lines with lines, or raise timeout_seconds.", a.Timeout))
				}
				return errResult("The check failed: " + cli.OneLine(err.Error(), 300))
			}
			out["program"] = map[string]any{"start": res.Start, "end": res.End, "bytes": len(res.Mem)}
			var perr error
			got, perr = parseBasicLines(res.Mem, res.Start, 1<<16)
			if perr != nil {
				memNote = "The program BASIC stored is damaged: " + perr.Error() + "."
			}
		}
		rep := compareTypeIn(typedNums, want, got)
		out["matched"] = rep.Matched
		out["mismatches"] = rep.Mismatches
		out["mismatch_count"] = rep.NMismatch
		out["missing"] = capInts(rep.Missing)
		out["missing_count"] = len(rep.Missing)
		out["too_long"] = capInts(tooLong)
		out["too_long_count"] = len(tooLong)
		out["not_in_build"] = capInts(notInBuild)
		out["not_in_build_count"] = len(notInBuild)
		out["extra"] = capInts(rep.Extra)
		out["extra_count"] = len(rep.Extra)
		if memNote != "" {
			out["warning"] = memNote
		}
		out["ok"] = rep.NMismatch == 0 && len(rep.Missing) == 0 && len(tooLong) == 0 && len(notInBuild) == 0 && len(rep.Extra) == 0 && memNote == ""
		out["duration_ms"] = time.Since(began).Milliseconds()
		return okResult(out)
	},
}

// typeInResult is the BASIC program read from the emulator.
type typeInResult struct {
	Start, End int
	Mem        []byte
}

// typeInVICE starts a fresh C64, waits for READY., types keys and reads the
// BASIC program from memory. The emulator is stopped on return.
func (s *Server) typeInVICE(ctx context.Context, ctl *ide.Controller, root string, mach machine.Profile, keys []byte) (typeInResult, error) {
	env, _, err := ctl.GameTestEnv(mach)
	if err != nil {
		return typeInResult{}, fmt.Errorf("cannot start VICE: %w", err)
	}
	cfg := vice.Config{Exe: env.Exe, SoundDevice: env.SoundDevice, WorkDir: root, ExtraArgs: env.ExtraArgs, Mute: true, Warp: true,
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	if env.NTSC {
		cfg.Video = vice.NTSC
	}
	var sess interface {
		Client() *binmon.Client
		Stop() error
	}
	for try := 0; ; try++ { // a session that is still ending frees its slot soon
		if env.Launch != nil {
			sess, err = env.Launch(ctx, cfg)
		} else {
			sess, err = vice.Launch(ctx, cfg, vice.Program{})
		}
		if !errors.Is(err, vice.ErrAlreadyRunning) || try >= 50 {
			break
		}
		select {
		case <-ctx.Done():
			return typeInResult{}, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err != nil {
		if errors.Is(err, vice.ErrAlreadyRunning) {
			return typeInResult{}, errors.New("an emulator is still running: call stop first")
		}
		return typeInResult{}, err
	}
	defer func() { _ = sess.Stop() }()
	return typeInto(ctx, sess.Client(), keys)
}

// typeIn pacing.
const typeInPoll = 5 * time.Millisecond

// typeInto waits for READY. on the screen of c (a C64 just started), types
// keys through the keyboard buffer and then a marker command, waits for the
// marker and reads the BASIC program. Every monitor access stops the CPU
// until it is resumed, so each is followed by a resume.
func typeInto(ctx context.Context, c *binmon.Client, keys []byte) (typeInResult, error) {
	get := func(addr uint16, n int) ([]byte, error) {
		m, err := c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: addr, End: addr + uint16(n) - 1})
		return m, err
	}
	pause := func(d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.Done():
			return fmt.Errorf("VICE ended: %v", c.Err())
		case <-time.After(d):
			return nil
		}
	}
	_ = c.Resume(ctx)
	for {
		m, err := get(0x0400, 1000)
		_ = c.Resume(ctx)
		if err == nil && strings.Contains(vice.ScreenText(m), "ready.") {
			break
		}
		if err := pause(200 * time.Millisecond); err != nil {
			return typeInResult{}, err
		}
	}
	if err := pause(300 * time.Millisecond); err != nil { // the prompt settles
		return typeInResult{}, err
	}
	if err := c.MemorySet(ctx, binmon.MemMain, 0, typeInMarker, []byte{0}, true); err != nil {
		return typeInResult{}, err
	}
	all := append(append([]byte(nil), keys...), []byte("POKE828,1\r")...)
	for len(all) > 0 {
		cnt, err := get(keyCount, 1)
		if err != nil {
			return typeInResult{}, err
		}
		size, err := get(keyBufLen, 1)
		if err != nil {
			return typeInResult{}, err
		}
		max := int(size[0])
		if max < 1 || max > kernalBufMax {
			max = kernalBufMax
		}
		n := int(cnt[0])
		if n > max {
			n = max
		}
		if k := min(max-n, len(all)); k > 0 {
			if err := c.MemorySet(ctx, binmon.MemMain, 0, keyBuf+uint16(n), all[:k], true); err != nil {
				return typeInResult{}, err
			}
			if err := c.MemorySet(ctx, binmon.MemMain, 0, keyCount, []byte{byte(n + k)}, true); err != nil {
				return typeInResult{}, err
			}
			all = all[k:]
		}
		_ = c.Resume(ctx)
		if err := pause(typeInPoll); err != nil {
			return typeInResult{}, err
		}
	}
	for done := false; !done; {
		m, err := get(typeInMarker, 1)
		_ = c.Resume(ctx)
		if err != nil {
			return typeInResult{}, err
		}
		if done = m[0] == 1; !done {
			if err := pause(20 * time.Millisecond); err != nil {
				return typeInResult{}, err
			}
		}
	}
	ptr, err := get(0x2B, 4)
	if err != nil {
		return typeInResult{}, err
	}
	start, end := int(ptr[0])|int(ptr[1])<<8, int(ptr[2])|int(ptr[3])<<8
	if start < 0x0400 || end < start+2 || end > typeInMemCap {
		_ = c.Resume(ctx)
		return typeInResult{}, fmt.Errorf("BASIC reports a program from $%04X to $%04X", start, end)
	}
	mem := make([]byte, 0, end-start)
	for at := start; at < end; {
		n := min(4096, end-at)
		m, err := get(uint16(at), n)
		if err != nil {
			return typeInResult{}, err
		}
		if len(m) != n {
			return typeInResult{}, fmt.Errorf("the emulator returned %d bytes of %d", len(m), n)
		}
		mem = append(mem, m...)
		at += n
	}
	_ = c.Resume(ctx)
	return typeInResult{Start: start, End: end, Mem: mem}, nil
}
