package toolchain

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// MOSpeed support. MOSpeed is the BASIC V2 cross compiler of the BasicV2
// project (https://github.com/EgonOlsen71/basicv2, Java). PageZero is only an
// adapter: it runs the jar the user set in tools.mospeed_jar with the java of
// tools.java and reads what it prints and writes.
//
// Verified against MOSpeed 1.0.7.3 (the MoSpeedCL source and real runs with
// Temurin 21, see testdata/mospeed/README.md): the main class
// com.sixtyfour.cbmnative.shell.MoSpeedCL (the dist scripts run it with -cp);
// options are "/name=value" or "-name=value", split at the first "="; the
// output is "++<source>.prg" unless -target is given (then exactly that name,
// resolved against the working directory); with -generatesrc=true it also
// writes <target>.il, .nl (6502 assembly with a "LINE_<n>:" label before each
// BASIC line), .asc (only for a source with labels) and .dbg ("<asm line>\t.$<hex
// addr>\t<text>" per assembled line); exit 0 on success, 10 for a BASIC error,
// 15 for an assembler error, 6 for an unreadable source; messages go to
// stdout. The error messages and the end of the program part are described in
// MoSpeedParse and MoSpeedBlocks.

// MoSpeed is the identifier of MOSpeed, in diagnostics and in a target's
// compiler key.
const MoSpeed Kind = "mospeed"

// MoSpeedMainClass is the class that has MOSpeed's command line.
const MoSpeedMainClass = "com.sixtyfour.cbmnative.shell.MoSpeedCL"

// MoSpeedTools holds the resolved programs of a MOSpeed build.
type MoSpeedTools struct {
	Jar  string // absolute path of basicv2.jar
	Java string // absolute path of java
}

// The boolean options of MOSpeed a project may set. Every option here only
// changes how code is generated.
var mospeedBoolOptions = map[string]bool{
	"constfolding": true, "constprop": true, "constopt": true, "ilangopt": true, "nlangopt": true,
	"smartlinker": true, "deadstoreopt": true, "deadstoreoptstr": true, "deadcodeopt": true,
	"loopopt": true, "floatopt": true, "xfloatopt": true, "intopt": true, "alloff": true,
	"inlineasm": true, "printopt": true, "arrayopt": true, "assignmentopt": true, "varopt": true,
	"tolower": true, "flipcase": true, "nondecimals": true, "boost": true, "bigram": true,
}

// The numeric (address) options a project may set.
var mospeedAddrOptions = map[string]bool{
	"progstart": true, "varstart": true, "varend": true, "runtimestart": true, "sysbuffer": true,
}

// MoSpeedOption checks one option a project file asks for, written
// "name=value" (a leading "/" or "-" is accepted), and returns the command
// line argument for it. Only the options of the whitelist pass; nothing that
// names a file (-target, -specops, -symboltable), starts a program (-vice),
// uses the network (-deploy), writes more files (-multipart, -compression,
// -generatesrc) or changes the output format (-platform, -addressheader) is
// allowed.
func MoSpeedOption(opt string) (string, bool) {
	opt = strings.TrimLeft(opt, "/-")
	name, value, ok := strings.Cut(opt, "=")
	if !ok || len(opt) > 200 {
		return "", false
	}
	name = strings.ToLower(name)
	switch {
	case mospeedBoolOptions[name]:
		value = strings.ToLower(value)
		if value != "true" && value != "false" {
			return "", false
		}
	case mospeedAddrOptions[name]:
		if _, ok := mospeedNumber(value); !ok {
			return "", false
		}
	case name == "compactlevel":
		if n, ok := atoi(value); !ok || len(value) > 2 || n > 99 {
			return "", false
		}
	case name == "forcedints":
		if value == "" || !mospeedNameList(value) {
			return "", false
		}
	case name == "memhole":
		if !mospeedHoles(value) {
			return "", false
		}
	default:
		return "", false
	}
	return "-" + name + "=" + value, true
}

// mospeedNumber parses "12345" or "$c000" in 0-65535.
func mospeedNumber(s string) (int, bool) {
	if h, ok := strings.CutPrefix(s, "$"); ok {
		if h == "" || len(h) > 4 {
			return 0, false
		}
		n, err := strconv.ParseUint(h, 16, 16)
		return int(n), err == nil
	}
	n, ok := atoi(s)
	return n, ok && len(s) <= 5 && n <= 0xffff
}

// mospeedNameList accepts a list of BASIC variable names for -forcedints:
// letters, digits, % $ ( ) ! _ and commas.
func mospeedNameList(s string) bool {
	if len(s) > 200 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '%' || c == '$' || c == '(' || c == ')' || c == '!' || c == '_' || c == ',':
		default:
			return false
		}
	}
	return true
}

// mospeedHoles accepts "start-end,start-end" with numbers like mospeedNumber.
func mospeedHoles(s string) bool {
	if s == "" || len(s) > 120 {
		return false
	}
	parts := strings.Split(s, ",")
	if len(parts) > 8 {
		return false
	}
	for _, p := range parts {
		a, b, ok := strings.Cut(p, "-")
		if !ok {
			return false
		}
		if _, ok := mospeedNumber(a); !ok {
			return false
		}
		if _, ok := mospeedNumber(b); !ok {
			return false
		}
	}
	return true
}

// MoSpeedRequest describes one MOSpeed run.
type MoSpeedRequest struct {
	// Source is the absolute path of the BASIC text file.
	Source string
	// Output is the absolute path of the .prg to write. Its name must be
	// plain (see PlanMoSpeed): MOSpeed gets only the name, and runs in the
	// folder of the output.
	Output string
	// Args are the project's options, "name=value", each checked by
	// MoSpeedOption.
	Args []string
	// GenerateSrc asks for the intermediate files (.il, .nl, .asc, .dbg)
	// next to the output.
	GenerateSrc bool
}

// MoSpeedFiles names the files of a run.
type MoSpeedFiles struct {
	PRG string
	IL  string // intermediate language
	NL  string // 6502 assembly of the whole program, with the runtime
	ASC string // the BASIC text MOSpeed compiled (labels turned into numbers)
	DBG string // address of every assembled line
}

// MoSpeedNames returns the files a request writes (the extra ones only with
// GenerateSrc).
func MoSpeedNames(r MoSpeedRequest) MoSpeedFiles {
	return MoSpeedFiles{PRG: r.Output, IL: r.Output + ".il", NL: r.Output + ".nl", ASC: r.Output + ".asc", DBG: r.Output + ".dbg"}
}

// plainTargetName accepts a file name MOSpeed can take as -target=<name>:
// no "=", no separators, not starting with "-" or "/", no control characters.
func plainTargetName(n string) bool {
	if n == "" || len(n) > 100 || n[0] == '-' || n[0] == '/' || n[0] == '.' {
		return false
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		if c < 0x21 || c == 0x7f || strings.IndexByte(`=/\:*?"<>|`, c) >= 0 {
			return false
		}
	}
	return true
}

// PlanMoSpeed builds the command: java -cp <jar> MoSpeedCL <options>
// -target=<name> <source>, run in the folder of the output. The program
// paths come from the settings only.
func PlanMoSpeed(r MoSpeedRequest, t MoSpeedTools) (Plan, MoSpeedFiles, error) {
	var zero MoSpeedFiles
	switch {
	case !filepath.IsAbs(r.Source) || !filepath.IsAbs(r.Output):
		return Plan{}, zero, errors.New("paths must be absolute")
	case t.Jar == "" || t.Java == "":
		return Plan{}, zero, errors.New("the MOSpeed jar or java is missing")
	case !plainTargetName(filepath.Base(r.Output)):
		return Plan{}, zero, fmt.Errorf("output name %q cannot be given to MOSpeed (it must not contain = or look like an option)", filepath.Base(r.Output))
	case strings.HasPrefix(filepath.Base(r.Source), "-"):
		return Plan{}, zero, fmt.Errorf("source name %q looks like an option", filepath.Base(r.Source))
	}
	args := []string{"-Xmx768m", "-Djava.awt.headless=true", "-cp", t.Jar, MoSpeedMainClass}
	for _, a := range r.Args {
		flag, ok := MoSpeedOption(a)
		if !ok {
			return Plan{}, zero, fmt.Errorf("MOSpeed option %q is not allowed", a)
		}
		args = append(args, flag)
	}
	if r.GenerateSrc {
		args = append(args, "-generatesrc=true")
	}
	args = append(args, "-target="+filepath.Base(r.Output), r.Source)
	dir := filepath.Dir(r.Output)
	f := MoSpeedNames(r)
	cmd := Command{Path: t.Java, Args: args, Dir: dir, Tool: "mospeed"}
	return Plan{Kind: MoSpeed, Steps: []Command{cmd}, Artifacts: Artifacts{PRG: r.Output}, Dirs: []string{dir}}, f, nil
}

// BasicLines maps BASIC line numbers to the lines of a source file.
type BasicLines struct {
	File string // project-relative slash path of the source
	byNo map[int]int
	text map[int]string
	// refs maps a BASIC line number to the source lines that jump to it.
	refs map[int][]int
}

// maxBasicLines bounds the numbered lines one source contributes.
const maxBasicLines = 200000

// NewBasicLines indexes the numbered lines of a BASIC text: a line starts
// with its number, after optional blanks. The first line with a number wins.
// LF, CRLF and CR end lines.
//
// A source that uses labels instead of numbers (MOSpeed decides by the first
// line that is not blank: it does not start with a digit) is renumbered by
// MOSpeed: every line that is not empty and does not start with "!" (after
// blanks) becomes line 100, 110, 120 and so on, in order (verified against
// MOSpeed 1.0.7.3, whose Preprocessor numbers from 100 in steps of 10). The
// index follows that numbering, so errors and the debug map of a label
// source reach the right line.
func NewBasicLines(file string, src []byte) *BasicLines {
	b := &BasicLines{File: file, byNo: map[int]int{}, text: map[int]string{}, refs: map[int][]int{}}
	type srcLine struct {
		text []byte
		no   int
	}
	var all []srcLine
	line := 1
	for i := 0; i < len(src) && len(all) < 4*maxBasicLines; {
		j := i
		for j < len(src) && src[j] != '\n' && src[j] != '\r' {
			j++
		}
		all = append(all, srcLine{src[i:j], line})
		line++
		if j+1 < len(src) && src[j] == '\r' && src[j+1] == '\n' {
			j++
		}
		i = j + 1
	}
	labels := false
	for _, l := range all {
		if t := strings.TrimSpace(string(l.text)); t != "" {
			labels = len(l.text) == 0 || l.text[0] < '0' || l.text[0] > '9'
			break
		}
	}
	if labels {
		n := mospeedFirstLine
		for _, l := range all {
			if len(l.text) == 0 || strings.HasPrefix(strings.TrimSpace(string(l.text)), "!") {
				continue
			}
			if len(b.byNo) < maxBasicLines {
				b.byNo[n] = l.no
				b.text[n] = strings.TrimSpace(string(l.text))
			}
			n += mospeedLineStep
		}
		return b
	}
	for _, l := range all {
		if n, rest, ok := leadingNumber(l.text); ok && len(b.byNo) < maxBasicLines {
			if _, dup := b.byNo[n]; !dup {
				b.byNo[n] = l.no
				b.text[n] = strings.TrimSpace(string(rest))
			}
			b.scanJumps(rest, l.no)
		}
	}
	return b
}

// maxRefs bounds the jump references one source contributes.
const maxRefs = 200000

// scanJumps records the line numbers a statement text jumps to: the numbers
// after GOTO, GOSUB (also in ON ... GOTO a,b,c), THEN, RUN and LIST, outside
// strings, and nothing after REM. BASIC ignores blanks and tokenizes keywords
// anywhere, so they are looked for without word boundaries. One pass, linear.
func (b *BasicLines) scanJumps(text []byte, srcLine int) {
	inStr := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		low := c | 0x20
		if low == 'r' && hasFold(text[i:], "rem") {
			return
		}
		if low == 'd' && hasFold(text[i:], "data") {
			// DATA holds text up to the next colon outside quotes.
			q := false
			for i < len(text) && (q || text[i] != ':') {
				if text[i] == '"' {
					q = !q
				}
				i++
			}
			continue
		}
		var kw int
		list := false
		switch {
		case low == 'g' && hasFold(text[i:], "gosub"):
			kw, list = 5, true
		case low == 'g' && hasFold(text[i:], "goto"):
			kw, list = 4, true
		case low == 'g' && goToLen(text[i:]) > 0:
			kw, list = goToLen(text[i:]), true
		case low == 't' && hasFold(text[i:], "then"):
			kw = 4
		case low == 'r' && hasFold(text[i:], "run"):
			kw = 3
		case low == 'l' && hasFold(text[i:], "list"):
			kw = 4
		default:
			continue
		}
		j := i + kw
		for {
			for j < len(text) && text[j] == ' ' {
				j++
			}
			st := j
			n := 0
			for j < len(text) && text[j] >= '0' && text[j] <= '9' && j-st < 8 {
				n = n*10 + int(text[j]-'0')
				j++
			}
			if j == st {
				break
			}
			if len(b.refs) < maxRefs {
				if r := b.refs[n]; len(r) == 0 || r[len(r)-1] != srcLine {
					b.refs[n] = append(r, srcLine)
				}
			}
			for j < len(text) && text[j] == ' ' {
				j++
			}
			if !list || j >= len(text) || text[j] != ',' {
				break
			}
			j++
		}
		i = j - 1
	}
}

// goToLen returns the length of "GO TO" (blanks between the words allowed,
// any case) at the start of b, or 0.
func goToLen(b []byte) int {
	if !hasFold(b, "go") {
		return 0
	}
	j := 2
	for j < len(b) && b[j] == ' ' {
		j++
	}
	if hasFold(b[j:], "to") {
		return j + 2
	}
	return 0
}

// hasFold reports whether b starts with the lower-case word w, ignoring case.
func hasFold(b []byte, w string) bool {
	if len(b) < len(w) {
		return false
	}
	for i := 0; i < len(w); i++ {
		if b[i]|0x20 != w[i] {
			return false
		}
	}
	return true
}

// Jumps returns the source lines that jump to BASIC line n (GOTO, GOSUB, ON,
// THEN, RUN, LIST), in order. It is empty for a source with labels.
func (b *BasicLines) Jumps(n int) []int {
	if b == nil {
		return nil
	}
	return b.refs[n]
}

// The numbering MOSpeed gives a source that uses labels.
const (
	mospeedFirstLine = 100
	mospeedLineStep  = 10
)

// leadingNumber reads blanks and a decimal number (at most 7 digits) from
// the start of a line.
func leadingNumber(l []byte) (n int, rest []byte, ok bool) {
	i := 0
	for i < len(l) && (l[i] == ' ' || l[i] == '\t') {
		i++
	}
	st := i
	for i < len(l) && l[i] >= '0' && l[i] <= '9' && i-st < 8 {
		n = n*10 + int(l[i]-'0')
		i++
	}
	if i == st || i-st > 7 {
		return 0, nil, false
	}
	return n, l[i:], true
}

// Line returns the source line (1-based) of BASIC line n.
func (b *BasicLines) Line(n int) (int, bool) {
	if b == nil {
		return 0, false
	}
	l, ok := b.byNo[n]
	return l, ok
}

// Text returns the source text of BASIC line n without its number.
func (b *BasicLines) Text(n int) string {
	if b == nil {
		return ""
	}
	return b.text[n]
}

// MoSpeedParse reads the output of a MOSpeed run into diagnostics. The
// messages MOSpeed prints are "!!! Error compiling BASIC program: Error in
// line N: <text>", "!!! Error compiling: <text>" followed by "Error at: N
// <line>", "!!! Error running assembler: <text>", "Caused by: <text>" and
// "WARNING: <text>"; the progress marks ("*") and the banner are skipped.
// BASIC line numbers are mapped to source lines through lines (which may be
// nil); a number that is not in the source stays in the text.
func MoSpeedParse(output string, lines *BasicLines) []Diagnostic {
	var out []Diagnostic
	last := -1 // index of the last error, for "Error at:" and "Caused by:"
	add := func(sev Severity, basicLine int, msg string) {
		if len(out) >= maxDiagnostics {
			return
		}
		msg = cleanMessage(msg)
		if msg == "" {
			return
		}
		d := Diagnostic{Severity: sev, Message: msg, Tool: "mospeed"}
		if basicLine >= 0 {
			if l, ok := lines.Line(basicLine); ok {
				d.File, d.Line = lines.File, l
			} else {
				d.Message = cleanMessage("BASIC line " + strconv.Itoa(basicLine) + ": " + msg)
			}
		}
		if n := len(out); n > 0 && out[n-1].Message == d.Message && out[n-1].Line == d.Line && out[n-1].Severity == sev {
			return // the same error is printed twice
		}
		out = append(out, d)
		if sev == Error {
			last = len(out) - 1
		}
	}
	for _, raw := range splitLines(output) {
		line := strings.TrimSpace(stripANSI(raw))
		line = strings.TrimSpace(strings.TrimLeft(line, "*"))
		switch {
		case line == "":
		case strings.HasPrefix(line, "!!!"):
			rest := strings.TrimSpace(strings.TrimLeft(line, "!"))
			if _, msg, ok := strings.Cut(rest, ": "); ok {
				rest = msg
			}
			rest = mospeedAssemblerText(rest)
			if num, ok := strings.CutPrefix(rest, mospeedMissingLine); ok {
				if n, ok := atoi(strings.TrimSpace(num)); ok {
					if refs := lines.Jumps(n); len(refs) > 0 {
						for _, l := range refs[:min(len(refs), maxMissingRefs)] {
							if len(out) < maxDiagnostics {
								out = append(out, Diagnostic{File: lines.File, Line: l, Severity: Error,
									Message: cleanMessage(rest), Tool: "mospeed"})
								last = len(out) - 1
							}
						}
						continue
					}
				}
			}
			if n, msg, ok := mospeedErrorInLine(rest); ok {
				add(Error, n, msg)
			} else {
				add(Error, -1, rest)
			}
		case strings.HasPrefix(line, "Error in line "):
			if n, msg, ok := mospeedErrorInLine(line); ok {
				add(Error, n, msg)
			} else {
				add(Error, -1, line)
			}
		case strings.HasPrefix(line, "Error at: "):
			if last >= 0 && out[last].Line == 0 && out[last].File == "" {
				if n, _, ok := leadingNumber([]byte(strings.TrimPrefix(line, "Error at: "))); ok {
					if l, ok := lines.Line(n); ok {
						out[last].File, out[last].Line = lines.File, l
					} else {
						out[last].Message = cleanMessage("BASIC line " + strconv.Itoa(n) + ": " + out[last].Message)
					}
				}
			}
		case strings.HasPrefix(line, "Caused by: "):
			if last >= 0 {
				out[last].Message = cleanMessage(out[last].Message + " (" + strings.TrimPrefix(line, "Caused by: ") + ")")
			}
		case strings.HasPrefix(line, "WARNING: "):
			add(Warning, -1, strings.TrimPrefix(line, "WARNING: "))
		case mospeedFatalPrefix(line):
			add(Error, -1, line)
		}
	}
	return out
}

// mospeedMissingLine is the start of the assembler error for a jump to a line
// that is not in the program; the diagnostic goes to each statement that
// jumps there (at most maxMissingRefs).
const (
	mospeedMissingLine = "Missing line number in BASIC program: "
	maxMissingRefs     = 20
)

// mospeedErrorInLine reads "Error in line N: text" ("N" may be "??").
func mospeedErrorInLine(s string) (n int, msg string, ok bool) {
	rest, ok := strings.CutPrefix(s, "Error in line ")
	if !ok {
		return 0, "", false
	}
	num, msg, _ := strings.Cut(rest, ":")
	n, ok = atoi(strings.TrimSpace(num))
	if !ok {
		return -1, strings.TrimSpace(msg), true
	}
	return n, strings.TrimSpace(msg), true
}

// mospeedFatalPrefix recognises the messages MOSpeed prints before it exits
// with an error and that do not start with "!!!".
func mospeedFatalPrefix(s string) bool {
	for _, p := range []string{
		"Failed to ", "Can't delete", "Invalid ", "No input file", "Source file is empty",
		"Target platform", "Parse error", "Exception in thread",
	} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// mospeedAssemblerText drops the position MOSpeed puts before an assembler
// error ("Line 793\t.dc7\tMissing line number in BASIC program: 99\t"): it
// is a line of the generated assembly, of no use in the source.
func mospeedAssemblerText(s string) string {
	if !strings.HasPrefix(s, "Line ") || !strings.Contains(s, "\t") {
		return s
	}
	parts := strings.Split(s, "\t")
	if len(parts) < 3 {
		return s
	}
	return strings.TrimSpace(strings.Join(parts[2:], " "))
}

// ParseMoSpeedConstants reads the constants MOSpeed writes at the top of its
// assembly (".nl"): "NAME = $B867". Only hexadecimal values of up to four
// digits are kept (decimal ones are zero-page cells and buffers); a name is
// kept once, the first value wins. At most 20000 are read.
func ParseMoSpeedConstants(nl []byte) map[string]int {
	out := map[string]int{}
	s := string(nl)
	for len(s) > 0 && len(out) < 20000 {
		line := s
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			line, s = s[:i], s[i+1:]
		} else {
			s = ""
		}
		if len(line) > 200 || line == "" || line[0] == ';' {
			continue
		}
		name, val, ok := strings.Cut(line, "=")
		name, val = strings.TrimSpace(name), strings.TrimSpace(val)
		hex, ok2 := strings.CutPrefix(val, "$")
		if !ok || !ok2 || !isIdent(name) || len(hex) == 0 || len(hex) > 4 {
			continue
		}
		n, err := strconv.ParseUint(hex, 16, 16)
		if err != nil {
			continue
		}
		if _, dup := out[name]; !dup {
			out[name] = int(n)
		}
	}
	return out
}
