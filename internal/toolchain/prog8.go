package toolchain

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Prog8 support. Prog8 is compiled by prog8c (a Java program) to 64tass
// assembly, which prog8c then assembles by running "64tass" from PATH. Java is
// needed only for this language and only when prog8c is a jar.
//
// What is verified and what is assumed (from Prog8's sources on GitHub,
// master, versions 11 and 12; prog8c itself was not run here):
//
//	verified in source   options -target, -out, -asmlist, -nosourcelines, -quiet;
//	                     the 64tass command line prog8c uses; "; source: file:line"
//	                     comments in the assembly (on by default, off with
//	                     -nosourcelines); message prefixes "ERROR ", "WARN  ",
//	                     "INFO  " followed by "<file URI or path>:<line>:<col>: text";
//	                     errors go to stderr, warnings and infos to stdout
//	assumed              the generated files are named <module>.asm and
//	                     <module>.prg inside -out (module = the source file's
//	                     name without ".p8"); the URI for a Windows path is
//	                     file:///C:/dir/x.p8:line:col:

// Prog8 is the identifier of the Prog8 toolchain (diagnostic tool names use
// "prog8c" and "64tass").
const Prog8 Kind = "prog8"

// Prog8Tools holds the resolved programs for a Prog8 build.
type Prog8Tools struct {
	// Prog8c is the absolute path of prog8c's jar, or of a launcher
	// (prog8c, prog8c.cmd, a native binary).
	Prog8c string
	// Jar says Prog8c is a jar: it is run as "java -jar".
	Jar bool
	// Java is the java program; used only when Jar is set.
	Java string
	// Tass64 is the 64tass prog8c will call. Its folder is put first in the
	// PATH of prog8c, so a 64tass named in the settings is the one used.
	Tass64 string
}

// Prog8Request describes one Prog8 build.
type Prog8Request struct {
	// Source is the absolute path of the main .p8 file.
	Source string
	// Output is the absolute path of the .prg to write.
	Output string
	// Args are extra prog8c options; see Prog8SafeFlag.
	Args []string
}

// Prog8SafeFlag reports whether a prog8c option may come from a project file.
// Only switches that change code generation or warnings are allowed: nothing
// that takes a path, starts a program or changes where output goes, and not
// -nosourcelines (debugging needs the source comments).
func Prog8SafeFlag(a string) bool {
	switch a {
	case "-noopt", "-varsgolden", "-ignorefootguns", "-warnshadow", "-warnimplicitcasts", "-plaintext":
		return true
	}
	return false
}

// Prog8Dir is the folder prog8c writes into for an output path:
// "build/game.prg" gives "build/game.prog8".
func Prog8Dir(output string) string { return base(output) + ".prog8" }

// Prog8Module is the module name prog8c derives from a source: the file name
// without its extension.
func Prog8Module(source string) string {
	return strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
}

// Prog8Files names the files of a Prog8 build.
type Prog8Files struct {
	Dir  string
	Asm  string // generated assembly, written by prog8c
	Prg  string // the program as prog8c writes it, before it is moved to Output
	List string // 64tass listing with line numbers, written by the second step
	Vice string // VICE labels, written by the second step
}

// Prog8Names returns the files for a request.
func Prog8Names(r Prog8Request) Prog8Files {
	dir := Prog8Dir(r.Output)
	mod := Prog8Module(r.Source)
	return Prog8Files{
		Dir:  dir,
		Asm:  filepath.Join(dir, mod+".asm"),
		Prg:  filepath.Join(dir, mod+".prg"),
		List: filepath.Join(dir, mod+".lines.lst"),
		Vice: filepath.Join(dir, mod+".lines.vs"),
	}
}

// Prog8MapTool is the Command.Tool of the second step; its output is not
// parsed, because the first step already reported it.
const Prog8MapTool = "64tass-map"

// PlanProg8 builds the steps: prog8c for the c64 target, then a second 64tass
// run over the generated assembly that writes the listing and labels in the
// format the debug loaders know (prog8c's own listing has no line numbers).
// The second run writes no program.
func PlanProg8(r Prog8Request, t Prog8Tools) (Plan, Prog8Files, error) {
	var zero Prog8Files
	switch {
	case !filepath.IsAbs(r.Source) || !filepath.IsAbs(r.Output):
		return Plan{}, zero, errors.New("paths must be absolute")
	case strings.HasPrefix(filepath.Base(r.Source), "-"):
		return Plan{}, zero, fmt.Errorf("source name %q looks like an option", filepath.Base(r.Source))
	case t.Prog8c == "" || t.Tass64 == "" || t.Jar && t.Java == "":
		return Plan{}, zero, errors.New("prog8c, 64tass or java is missing")
	}
	for _, a := range r.Args {
		if !Prog8SafeFlag(a) {
			return Plan{}, zero, fmt.Errorf("prog8c option %q is not allowed", a)
		}
	}
	f := Prog8Names(r)
	var args []string
	prog := t.Prog8c
	if t.Jar {
		prog = t.Java
		args = append(args, "-jar", t.Prog8c)
	}
	args = append(args, "-target", "c64", "-out", f.Dir, "-asmlist")
	args = append(args, r.Args...)
	// The base name: prog8c writes source paths relative to its working
	// directory (srcDir), and a path it relativises itself is wrong when a
	// folder is reached through a symbolic link (macOS /var).
	args = append(args, filepath.Base(r.Source))
	sep := string(os.PathListSeparator)
	env := []string{"PATH=" + filepath.Dir(t.Tass64) + sep + os.Getenv("PATH")}
	srcDir := filepath.Dir(r.Source)
	compile := Command{Path: prog, Args: args, Dir: srcDir, Tool: "prog8c", Env: env}
	// The flags of prog8c's own 64tass run, minus the output, plus the
	// listing with line numbers and VICE labels.
	mapArgs := []string{
		"--cbm-prg", "--ascii", "--case-sensitive", "--long-branch", "-Wall", "-Wno-implied-reg",
		"--no-monitor", "-Wno-shadow", "--no-output", "--line-numbers",
		"--vice-labels", "--labels=" + f.Vice, "--list=" + f.List, f.Asm,
	}
	relist := Command{Path: t.Tass64, Args: mapArgs, Dir: f.Dir, Tool: Prog8MapTool, NeedsPrevious: true}
	a := Artifacts{PRG: r.Output, GeneratedAsm: f.Asm, Listing: f.List, Labels: f.Vice}
	return Plan{Kind: Prog8, Steps: []Command{compile, relist}, Artifacts: a, Dirs: []string{filepath.Dir(r.Output), f.Dir}}, f, nil
}

// FinishProg8 moves the program prog8c wrote into the output path.
func FinishProg8(f Prog8Files, output string) error {
	st, err := os.Stat(f.Prg)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("prog8c did not write %s", filepath.Base(f.Prg))
	}
	if err := os.Rename(f.Prg, output); err != nil {
		return fmt.Errorf("cannot move %s to %s: %w", filepath.Base(f.Prg), filepath.Base(output), err)
	}
	return nil
}

// Prog8Parse reads the output of a Prog8 step into diagnostics. The output of
// prog8c has its own messages ("ERROR file:line:col: text") and carries the
// messages of the 64tass it ran ("file:line:col: error: text"), which refer to
// the generated assembly; the caller maps those back to .p8 lines.
func Prog8Parse(tool, output string, m Mapper) []Diagnostic {
	if tool == Prog8MapTool {
		return nil
	}
	c := collector{m: m, tool: "prog8c"}
	for _, raw := range splitLines(output) {
		if c.full() {
			break
		}
		line := strings.TrimSpace(stripANSI(raw))
		if sev, rest, ok := prog8Severity(line); ok {
			file, ln, col, text := prog8Location(rest)
			c.add(file, ln, col, sev, text)
			continue
		}
		if rest, ok := strings.CutPrefix(line, "File not found: "); ok {
			c.add("", 0, 0, Error, "File not found: "+rest)
			continue
		}
		if loc, word, text, ok := findSeverity(line, "error", "warning", "fatal", "note"); ok {
			if file, ln, col, ok := splitLocColon(loc); ok {
				c.tool = "64tass"
				c.add(file, ln, col, severityOf(word), text)
				c.tool = "prog8c"
			}
		}
	}
	return c.out
}

func prog8Severity(line string) (Severity, string, bool) {
	for _, p := range []struct {
		prefix string
		sev    Severity
	}{{"ERROR ", Error}, {"WARN ", Warning}, {"INFO ", Info}} {
		if rest, ok := strings.CutPrefix(line, p.prefix); ok {
			return p.sev, strings.TrimLeft(rest, " "), true
		}
	}
	return 0, "", false
}

// prog8Location splits "<file>:<line>:<col>: text". The file is a path or a
// file:// URI (percent-encoded). A message without a location is returned
// whole.
func prog8Location(s string) (file string, line, col int, text string) {
	tok, rest, _ := strings.Cut(s, " ")
	if !strings.HasSuffix(tok, ":") {
		return "", 0, 0, s
	}
	f, ln, cl, ok := splitLocColon(strings.TrimSuffix(tok, ":"))
	if !ok || ln == 0 {
		return "", 0, 0, s
	}
	return prog8File(f), ln, cl, strings.TrimSpace(rest)
}

// prog8File turns the file part of a position into a plain path.
func prog8File(f string) string {
	rest, ok := strings.CutPrefix(f, "file://")
	if !ok {
		return f
	}
	if u, err := url.PathUnescape(rest); err == nil {
		rest = u
	}
	// file:///C:/dir/x.p8 -> C:/dir/x.p8
	if len(rest) >= 3 && rest[0] == '/' && rest[2] == ':' && (rest[1] >= 'A' && rest[1] <= 'Z' || rest[1] >= 'a' && rest[1] <= 'z') {
		rest = rest[1:]
	}
	return rest
}

// stripANSI removes ESC [ ... <letter> colour sequences.
func stripANSI(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == ';') {
				i++
			}
			continue // s[i] is the final letter, skipped by the loop's i++
		}
	}
	return b.String()
}
