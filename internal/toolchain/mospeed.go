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
// What is verified and what is assumed (from the MoSpeedCL source and the
// "MOSPEED native compiler" document of release 1.0.7.3; MOSpeed itself was
// not run here, no Java was installed):
//
//	verified in source   the main class com.sixtyfour.cbmnative.shell.MoSpeedCL
//	                     (the dist scripts run it with -cp); options are
//	                     "/name=value" or "-name=value", split at the first
//	                     "="; the output is "++<source>.prg" unless -target is
//	                     given (then exactly that name, resolved against the
//	                     working directory); with -generatesrc=true it also
//	                     writes <target>.il, .nl (6502 assembly with ";",
//	                     "LINE_<n>:" and ";" lines before each BASIC line),
//	                     .asc and .dbg ("<asm line>\t.$<hex addr>\t<text>"
//	                     per assembled line); exit 0 on success, 10 for a
//	                     BASIC error, 15 for a compile or assembler error, 6
//	                     for an unreadable source, other codes for bad
//	                     options and write failures; messages go to stdout
//	assumed              the layout of the .nl and .dbg text beyond that (the
//	                     parser accepts what it can read and skips the rest)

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
}

// maxBasicLines bounds the numbered lines one source contributes.
const maxBasicLines = 200000

// NewBasicLines indexes the numbered lines of a BASIC text: a line starts
// with its number, after optional blanks. The first line with a number wins.
// A source that uses labels instead of numbers has an empty index. LF, CRLF
// and CR end lines.
func NewBasicLines(file string, src []byte) *BasicLines {
	b := &BasicLines{File: file, byNo: map[int]int{}, text: map[int]string{}}
	line := 1
	for i := 0; i < len(src); {
		j := i
		for j < len(src) && src[j] != '\n' && src[j] != '\r' {
			j++
		}
		if n, rest, ok := leadingNumber(src[i:j]); ok && len(b.byNo) < maxBasicLines {
			if _, dup := b.byNo[n]; !dup {
				b.byNo[n] = line
				b.text[n] = strings.TrimSpace(string(rest))
			}
		}
		line++
		if j+1 < len(src) && src[j] == '\r' && src[j+1] == '\n' {
			j++
		}
		i = j + 1
	}
	return b
}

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
