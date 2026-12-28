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
	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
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
// follows it (the table export_listing can add) is ignored, CRLF and a UTF-8
// byte order mark are fine. A line number that comes again keeps the text of
// its last line (BASIC does the same) and is returned once in dup.
func parseTypeText(text string, max int) (out []typeLine, dup []int, err error) {
	text = strings.TrimPrefix(text, "\xEF\xBB\xBF")
	at := map[int]int{}
	dupSeen := map[int]bool{}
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
			return out, dup, fmt.Errorf("text line %d does not start with a BASIC line number (0 to 63999): %s", i+1, cli.OneLine(l, 40))
		}
		if k, ok := at[n]; ok {
			out[k].Text = l
			if !dupSeen[n] {
				dupSeen[n] = true
				dup = append(dup, n)
			}
			continue
		}
		if len(out) >= max {
			return out, dup, fmt.Errorf("more than %d lines", max)
		}
		at[n] = len(out)
		out = append(out, typeLine{Num: n, Text: l})
	}
	return out, dup, nil
}

// hasLowerOutsideCodes reports whether s has a lower case ASCII letter that is
// not inside a {control code}.
func hasLowerOutsideCodes(s string) bool {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '{':
			if end := strings.IndexByte(s[i:], '}'); end > 0 {
				i += end
			}
		case c >= 'a' && c <= 'z':
			return true
		}
	}
	return false
}

// lowerOutsideCodes lower-cases the ASCII letters of s outside {control codes}.
func lowerOutsideCodes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '{' {
			if end := strings.IndexByte(s[i:], '}'); end > 0 {
				b.WriteString(s[i : i+end+1])
				i += end
				continue
			}
		}
		if c >= 'A' && c <= 'Z' {
			c += 0x20
		}
		b.WriteByte(c)
	}
	return b.String()
}

// fileLineBody turns one listing text line ("10 print ...") into the stored
// body BASIC V2 would hold, by the rules of a .bas source: a lower case letter
// is the unshifted letter, a capital the shifted one, {codes} by petcat name.
// With upper (a listing with no lower case letter: a print listing) the
// capitals are the unshifted letters. why is set when the line cannot be read.
func fileLineBody(num int, text string, upper bool) (body []byte, why string) {
	if upper {
		text = lowerOutsideCodes(text)
	}
	prg, _, diags := basic.Tokenize([]byte(text), basic.Options{})
	if prg == nil {
		for _, d := range diags {
			if d.Severity == basic.Error {
				return nil, cli.OneLine(d.Message, 100)
			}
		}
		return nil, "the line is not BASIC source"
	}
	lines, err := parseBasicLines(prg[2:], 0x0801, 2)
	if err != nil || len(lines) != 1 || lines[0].Num != num {
		return nil, "the line has no statement"
	}
	return lines[0].Body, ""
}

// bodyKeys makes the keys that type a stored BASIC line body: every byte is
// the PETSCII code of its key (a shifted letter is $C1 to $DA, a graphic its
// SHIFT or C= code), except the tokens, which are typed as their keyword
// text. Inside quotes, after REM and in DATA bytes are never keywords. It
// gives a reason instead of keys when a person cannot type the body: a RETURN
// ($0D or $8D) would enter the line early and run the rest in direct mode, and
// DEL ($14) would delete a character.
func bodyKeys(body []byte) (keys []byte, why string) {
	quote, rem, data := false, false, false
	for _, b := range body {
		switch {
		case b == 0x0d || b == 0x8d && (quote || rem || data): // $8D outside text is the GOSUB token
			return nil, "a RETURN code ($0D or $8D) in the line cannot be typed: it would enter the line early"
		case b == 0x14:
			return nil, "a DEL code ($14) in the line cannot be typed: it deletes a character"
		case rem || quote:
			keys = append(keys, b)
			if b == '"' && !rem {
				quote = false
			}
		case b == '"':
			quote = true
			keys = append(keys, b)
		case data:
			if b == ':' {
				data = false
			}
			keys = append(keys, b)
		case b >= 0x80 && int(b-0x80) < len(basic.Keywords):
			for _, c := range []byte(basic.Keywords[b-0x80].Text) {
				if c >= 'a' && c <= 'z' {
					c -= 0x20
				}
				keys = append(keys, c)
			}
			rem = b == 0x8f
			data = b == 0x83
		case b > 0x80 && b != 0xff:
			return nil, fmt.Sprintf("the byte $%02X is not a BASIC V2 token", b)
		default:
			keys = append(keys, b)
		}
	}
	return keys, ""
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

// capInts caps v at typeInMaxRows; an empty list is [] in JSON, never null.
func capInts(v []int) []int {
	if len(v) == 0 {
		return []int{}
	}
	if len(v) > typeInMaxRows {
		return v[:typeInMaxRows]
	}
	return v
}

var toolTypeInCheck = &tool{
	name: "type_in_check", title: "Check that a listing types in to the same program",
	description: "Check a BASIC type-in listing the way a person would use it: start a fresh C64 in VICE (no program, VICE from the settings, no sound, " +
		"warp), type the listing into it as keys (NEW first, then each line and RETURN, through the KERNAL keyboard buffer, as PETSCII " +
		"key codes, the keywords as their full text), read the BASIC program that BASIC " +
		"stored ($2B to $2D) and compare every typed line with the same line of the build's PRG, byte for byte. " +
		"The listing is the target's own (made from the PRG's line bytes, so shifted letters and graphics are typed with their " +
		"shift), or file: a text file in the project (forward slashes or backslashes) in print form, one BASIC line a text line, " +
		"read by the rules of a .bas source (a lower case letter is the unshifted letter, a capital the shifted one, {control codes} by " +
		"petcat name; UTF-8 BOM and CRLF are fine), except that a file with no lower case letter outside {codes} is a print listing " +
		"(such as export_listing with case upper) and its capitals are the unshifted letters. lines picks line numbers (\"10,20-50,100-\"; " +
		"default all). Returns lines_checked, matched, mismatches (line, expected and got as hex, the bytes after the line number up " +
		"to the closing 0, capped), missing (typed, not stored: it did not enter), too_long (80 characters or more with the number, " +
		"over what the C64 screen editor enters as one line: not typed), untypeable (line and reason: a RETURN or DEL code in the line; " +
		"not typed), not_in_build (a file line the build has no line for), duplicate (a file line number that comes twice: the last " +
		"text is checked) and extra (stored but not typed); ok is true when nothing is wrong. Only BASIC V2 targets (not Simon's BASIC, TSB " +
		"or TSBneo). At most 2000 lines and 200000 keys. A program must not be running (call stop first): the check starts its own VICE " +
		"and stops it; stop also ends a check.",
	schema: obj(map[string]any{
		"target":          strProp("BASIC or structured BASIC target. Default: the first one.", 100),
		"lines":           strProp("BASIC line numbers to check: numbers and ranges such as \"10,20-50,100-\". Default: all.", 400),
		"file":            strProp("A listing text file of the project in print form, instead of the target's own listing.", maxPathArg),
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
		if d, ok := basic.DialectByID(b.t.Dialect); b.t.Dialect != "" && ok && !d.IsV2() {
			return errResult("type_in_check types into a plain C64: this target is " + cli.OneLine(d.Name, 40) + ", whose keywords need the extension.")
		}
		if len(b.t.Sources) > 0 && !basic.DialectForPath(b.t.Sources[0]).IsV2() {
			return errResult("type_in_check types into a plain C64: the source of this target is a BASIC extension dialect.")
		}
		wantNum := map[int]bool{}
		for _, l := range want {
			wantNum[l.Num] = true
		}
		// The lines to type: number and body (the stored form), from the
		// build itself or from the file.
		type cand struct {
			num  int
			body []byte
			why  string
		}
		var cands []cand
		var dup []int
		var notInBuild []int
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
			all, d, err := parseTypeText(string(data), 1<<16)
			if err != nil {
				return errResult(cli.OneLine(err.Error(), 300) + ".")
			}
			dup = d
			upper := true // a listing with no lower case letter is a print listing
			for _, l := range all {
				if hasLowerOutsideCodes(l.Text) {
					upper = false
					break
				}
			}
			for _, l := range all {
				if pick != nil && !pick.has(l.Num) {
					continue
				}
				if len(cands)+len(notInBuild) >= typeInMaxLines {
					return errResult(fmt.Sprintf("More than %d lines to check. Pick fewer with lines.", typeInMaxLines))
				}
				if !wantNum[l.Num] {
					notInBuild = append(notInBuild, l.Num)
					continue
				}
				body, why := fileLineBody(l.Num, l.Text, upper)
				cands = append(cands, cand{l.Num, body, why})
			}
		} else {
			for _, l := range want {
				if pick != nil && !pick.has(l.Num) {
					continue
				}
				if len(cands) >= typeInMaxLines {
					return errResult(fmt.Sprintf("More than %d lines to check. Pick fewer with lines.", typeInMaxLines))
				}
				cands = append(cands, cand{l.Num, l.Body, ""})
			}
		}
		var (
			typedNums   []int
			tooLong     []int
			untypeable  = []map[string]any{}
			nUntypeable int
			typedLines  int
		)
		keys := []byte("NEW\r")
		for _, c := range cands {
			k, why := c.body, c.why
			if why == "" {
				k, why = bodyKeys(c.body)
			}
			if why != "" {
				nUntypeable++
				if len(untypeable) < typeInMaxRows {
					untypeable = append(untypeable, map[string]any{"line": c.num, "reason": why})
				}
				continue
			}
			// The number, a space and the keys: a line of 80 keys or more
			// moves the cursor to the next screen line, so RETURN enters
			// an empty line instead of this one.
			if len(strconv.Itoa(c.num))+1+len(k) >= typeInLogicalLine {
				tooLong = append(tooLong, c.num)
				continue
			}
			keys = append(keys, strconv.Itoa(c.num)...)
			keys = append(append(keys, ' '), k...)
			keys = append(keys, 0x0d)
			typedNums = append(typedNums, c.num)
			typedLines++
			if len(keys) > typeInMaxKeys {
				return errResult(fmt.Sprintf("More than %d keys to type. Pick fewer lines with lines.", typeInMaxKeys))
			}
		}
		if len(cands) == 0 && len(notInBuild) == 0 {
			return errResult("There is no line to check: the listing has no line in lines.")
		}
		out := map[string]any{"target": b.ws.Target(), "output": b.doc.Output, "lines_checked": len(cands) + len(notInBuild), "typed_lines": typedLines, "typed_keys": len(keys)}
		began := time.Now()
		tctx, cancel := context.WithTimeout(ctx, time.Duration(a.Timeout)*time.Second)
		defer cancel()
		tctx, stopWatch := s.cancelOnStop(tctx)
		defer stopWatch()
		var got []basicLine
		var memNote string
		if typedLines > 0 {
			var res typeInResult
			res, err = s.typeInVICE(tctx, ctl, b.p.Root, b.mach, keys)
			if err != nil {
				if ctx.Err() != nil {
					return errResult("Cancelled.")
				}
				if errors.Is(context.Cause(tctx), errTypeInStopped) {
					return errResult("Stopped: the check was ended by the stop tool.")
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
		if rep.Mismatches == nil {
			rep.Mismatches = []typeInRow{}
		}
		out["mismatches"] = rep.Mismatches
		out["mismatch_count"] = rep.NMismatch
		out["missing"] = capInts(rep.Missing)
		out["missing_count"] = len(rep.Missing)
		out["too_long"] = capInts(tooLong)
		out["too_long_count"] = len(tooLong)
		out["untypeable"] = untypeable
		out["untypeable_count"] = nUntypeable
		out["not_in_build"] = capInts(notInBuild)
		out["not_in_build_count"] = len(notInBuild)
		out["duplicate"] = capInts(dup)
		out["duplicate_count"] = len(dup)
		out["extra"] = capInts(rep.Extra)
		out["extra_count"] = len(rep.Extra)
		if memNote != "" {
			out["warning"] = memNote
		}
		out["ok"] = rep.NMismatch == 0 && len(rep.Missing) == 0 && len(tooLong) == 0 && nUntypeable == 0 && len(notInBuild) == 0 && len(dup) == 0 && len(rep.Extra) == 0 && memNote == ""
		out["duration_ms"] = time.Since(began).Milliseconds()
		return okResult(out)
	},
}

// typeInResult is the BASIC program read from the emulator.
type typeInResult struct {
	Start, End int
	Mem        []byte
}

// errTypeInStopped is the cause of a check that the stop tool ended.
var errTypeInStopped = errors.New("type_in_check: ended by stop")

// cancelOnStop returns a context that ends when a control tool (stop, pause)
// comes while the check runs, with the cause errTypeInStopped. The returned
// function ends the watching.
func (s *Server) cancelOnStop(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	seen := s.intr.Load()
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-tick.C:
				if s.intr.Load() != seen {
					cancel(errTypeInStopped)
					return
				}
			}
		}
	}()
	return ctx, func() { close(done); cancel(nil) }
}

// typeInSession is the emulator the check types into.
type typeInSession interface {
	Client() *binmon.Client
	Stop() error
}

// typeInStopTimeout is how long Stop waits for VICE to quit before it kills
// it. It is below cancelWait, the time Serve waits for calls after the input
// ended, so the emulator is gone before the server returns.
const typeInStopTimeout = 1500 * time.Millisecond

// typeInVICE starts a fresh C64, waits for READY., types keys and reads the
// BASIC program from memory. The emulator is stopped on return.
func (s *Server) typeInVICE(ctx context.Context, ctl *ide.Controller, root string, mach machine.Profile, keys []byte) (typeInResult, error) {
	env, _, err := ctl.GameTestEnv(mach)
	if err != nil {
		return typeInResult{}, fmt.Errorf("cannot start VICE: %w", err)
	}
	cfg := vice.Config{Exe: env.Exe, SoundDevice: env.SoundDevice, WorkDir: root, ExtraArgs: env.ExtraArgs, Mute: true, Warp: true, NoHostKeys: true,
		StartTimeout: 60 * time.Second, StopTimeout: typeInStopTimeout}
	if env.NTSC {
		cfg.Video = vice.NTSC
	}
	launch := func(ctx context.Context) (typeInSession, error) {
		if env.Launch != nil {
			return env.Launch(ctx, cfg)
		}
		return vice.Launch(ctx, cfg, vice.Program{})
	}
	return runTypeIn(ctx, launch, keys)
}

// runTypeIn starts the emulator with launch (again while a session that is
// still ending holds the slot), types keys and reads the program. The
// emulator it started is stopped, and Stop has returned, before it returns,
// whatever happened.
func runTypeIn(ctx context.Context, launch func(context.Context) (typeInSession, error), keys []byte) (typeInResult, error) {
	var sess typeInSession
	var err error
	for try := 0; ; try++ { // a session that is still ending frees its slot soon
		sess, err = launch(ctx)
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
