package toolchain

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// base returns Output without its extension; side files are base+ext.
func base(out string) string { return strings.TrimSuffix(out, filepath.Ext(out)) }

func (r Request) validate() error {
	if len(r.Sources) == 0 {
		return errors.New("no source file")
	}
	if !filepath.IsAbs(r.Output) {
		return errors.New("output path must be absolute")
	}
	for _, s := range r.Sources {
		if !filepath.IsAbs(s) {
			return errors.New("source paths must be absolute")
		}
		if strings.HasPrefix(filepath.Base(s), "-") {
			return fmt.Errorf("source name %q looks like an option", filepath.Base(s))
		}
	}
	return nil
}

func (r Request) dir() string { return filepath.Dir(r.Sources[0]) }

func newPlan(k Kind, r Request, arts Artifacts, steps ...Command) Plan {
	return Plan{Kind: k, Steps: steps, Artifacts: arts, Dirs: []string{filepath.Dir(r.Output)}}
}

// ---- ACME ----

// CPU65C02 is Request.CPU for the 65C02, CPU45GS02 for the MEGA65's 45GS02.
const (
	CPU65C02  = "65c02"
	CPU45GS02 = "45gs02"
)

type acmeAdapter struct{}

func (acmeAdapter) Kind() Kind   { return ACME }
func (acmeAdapter) Name() string { return "ACME" }

func (acmeAdapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkPrograms(ACME, p); err != nil {
		return Plan{}, err
	}
	if err := r.validate(); err != nil {
		return Plan{}, err
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	b := base(r.Output)
	a := Artifacts{PRG: r.Output, Labels: b + ".vs", Listing: b + ".lst", Symbols: b + ".sym"}
	// -l too: a source's !sl "../x" would otherwise write its symbol list anywhere.
	args := []string{"--format", "cbm", "--outfile", a.PRG, "--vicelabels", a.Labels, "-l", a.Symbols, "--report", a.Listing}
	switch r.CPU {
	case CPU65C02:
		args = append(args, "--cpu", "65c02")
	case CPU45GS02:
		args = append(args, "--cpu", "m65") // ACME's name of the 45GS02
	}
	for _, d := range defs {
		args = append(args, "-D"+d.name+"="+strconv.FormatInt(d.value, 10))
	}
	args = append(args, r.Sources[0])
	return newPlan(ACME, r, a, Command{Path: p.Acme, Args: args, Dir: r.dir(), Tool: "acme"}), nil
}

// ACME says so when a source's own !to / !sl comes after the command line's.
var acmeNoise = map[string]bool{
	"Output file already chosen.":           true,
	"Label dump file already chosen.":       true,
	"Symbol list file already chosen.":      true,
	"Symbol list file name already chosen.": true,
}

func (acmeAdapter) Parse(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: "acme"}
	for _, raw := range splitLines(output) {
		if c.full() {
			break
		}
		var sev Severity
		var rest string
		switch {
		case strings.HasPrefix(raw, "Warning - "):
			sev, rest = Warning, raw[len("Warning - "):]
		case strings.HasPrefix(raw, "Error - "):
			sev, rest = Error, raw[len("Error - "):]
		case strings.HasPrefix(raw, "Serious error - "):
			sev, rest = Error, raw[len("Serious error - "):]
		default:
			continue
		}
		file, line, text, ok := acmeLocation(rest)
		if !ok {
			c.add("", 0, 0, sev, rest)
			continue
		}
		if acmeNoise[text] {
			continue
		}
		c.add(file, line, 0, sev, text)
	}
	return c.out
}

// acmeLocation parses "File NAME, line N (Zone Z): TEXT".
func acmeLocation(s string) (file string, line int, text string, ok bool) {
	if !strings.HasPrefix(s, "File ") {
		return
	}
	s = s[len("File "):]
	// The file name may contain ", line "; take the last one followed by a number.
	for i := strings.LastIndex(s, ", line "); i >= 0; i = strings.LastIndex(s[:i], ", line ") {
		rest := s[i+len(", line "):]
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		n, good := atoi(rest[:j])
		if !good {
			continue
		}
		rest = rest[j:]
		if strings.HasPrefix(rest, " (") {
			k := strings.Index(rest, "): ")
			if k < 0 {
				continue
			}
			rest = rest[k+1:]
		}
		if !strings.HasPrefix(rest, ": ") {
			continue
		}
		return s[:i], n, rest[2:], true
	}
	return
}

// ---- 64tass ----

type tassAdapter struct{}

func (tassAdapter) Kind() Kind   { return Tass64 }
func (tassAdapter) Name() string { return "64tass" }

func (tassAdapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkPrograms(Tass64, p); err != nil {
		return Plan{}, err
	}
	if err := r.validate(); err != nil {
		return Plan{}, err
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	b := base(r.Output)
	a := Artifacts{PRG: r.Output, Labels: b + ".vs", Listing: b + ".lst"}
	args := []string{"--cbm-prg", "-a", "-o", a.PRG, "--vice-labels", "-l", a.Labels, "-L", a.Listing, "--line-numbers"}
	switch r.CPU {
	case CPU65C02:
		args = append(args, "--m65c02")
	case CPU45GS02:
		args = append(args, "--m45gs02")
	}
	for _, d := range defs {
		args = append(args, "-D", d.name+"="+strconv.FormatInt(d.value, 10))
	}
	args = append(args, r.Sources[0])
	return newPlan(Tass64, r, a, Command{Path: p.Tass64, Args: args, Dir: r.dir(), Tool: "64tass"}), nil
}

func (tassAdapter) Parse(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: "64tass"}
	for _, raw := range splitLines(output) {
		if c.full() {
			break
		}
		loc, word, text, ok := findSeverity(raw, "error", "warning", "fatal", "note")
		if !ok {
			continue
		}
		file, line, col, ok := splitLocColon(loc)
		if !ok {
			continue
		}
		c.add(file, line, col, severityOf(word), text)
	}
	return c.out
}

// ---- KickAssembler ----

type kickAdapter struct{}

func (kickAdapter) Kind() Kind   { return KickAss }
func (kickAdapter) Name() string { return "KickAssembler" }

func (kickAdapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkPrograms(KickAss, p); err != nil {
		return Plan{}, err
	}
	if err := r.validate(); err != nil {
		return Plan{}, err
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	outDir := filepath.Dir(r.Output)
	stem := strings.TrimSuffix(filepath.Base(r.Sources[0]), filepath.Ext(r.Sources[0]))
	// Verified with KickAssembler 5.25: with an absolute -o and the same
	// folder as -odir, the program is written to -o, the debug dump next to it
	// named after the program (-o stem + ".dbg"), and the VICE symbols and the
	// ".sym" file in -odir named after the first source (stem + ".vs"). A
	// relative -o or a different -odir leaves files in the working directory.
	a := Artifacts{PRG: r.Output, Labels: filepath.Join(outDir, stem+".vs")}
	args := []string{"-jar", p.KickAssJar, r.Sources[0], "-odir", outDir, "-o", r.Output, "-vicesymbols"}
	if r.DebugInfo {
		args = append(args, "-debugdump")
		a.DebugInfo = base(r.Output) + ".dbg"
	}
	for _, d := range defs {
		args = append(args, ":"+d.name+"="+strconv.FormatInt(d.value, 10))
	}
	return newPlan(KickAss, r, a, Command{Path: p.Java, Args: args, Dir: r.dir(), Tool: "kickass"}), nil
}

// Parse reads the two shapes KickAssembler 5.25 prints on stdout (verified
// with the real tool). The first error of a run is printed as a block, and
// that is the only shape when a run has one error:
//
//	Error: Unknown symbol 'far'
//	at line 6, column 7 in e.asm
//
// A run with several errors first prints a summary, then the block of the
// first one again:
//
//	Got 2 errors and 0 warnings while executing:
//	  (/path/main.asm 4:7) Error: Unknown symbol 'nowhere'
//	  (/path/lib.asm 2:8) Error: Syntax error
//	  ...
//
// The summary lists the first five. When it is present it is used and the
// block is skipped (it repeats the first line). An error without a position
// ("Error: Inputfile 'x' doesn't exist.") is kept with no file.
func (kickAdapter) Parse(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: "kickass"}
	lines := splitLines(output)
	for _, raw := range lines {
		if c.full() {
			break
		}
		if file, line, col, sev, text, ok := kickSummary(raw); ok {
			c.add(file, line, col, sev, text)
		}
	}
	if len(c.out) > 0 {
		return c.out
	}
	for i, raw := range lines {
		if c.full() {
			break
		}
		sev, text, ok := kickHead(raw)
		if !ok {
			continue
		}
		placed := false
		for j := i + 1; j < len(lines) && j <= i+3; j++ {
			if _, _, ok := kickHead(lines[j]); ok {
				break // the next message: this one has no place
			}
			if line, col, file, ok := kickAt(lines[j]); ok {
				c.add(file, line, col, sev, text)
				placed = true
				break
			}
		}
		if !placed {
			c.add("", 0, 0, sev, text)
		}
	}
	return c.out
}

// kickHead recognises "Error: text" and "Warning: text".
func kickHead(raw string) (Severity, string, bool) {
	t := strings.TrimLeft(raw, " \t")
	if s, ok := strings.CutPrefix(t, "Error: "); ok {
		return Error, s, true
	}
	if s, ok := strings.CutPrefix(t, "Warning: "); ok {
		return Warning, s, true
	}
	return 0, "", false
}

// kickSummary parses "  (FILE LINE:COL) Error: text". FILE may hold spaces
// and, on Windows, a drive letter; the position is after its last space.
func kickSummary(raw string) (file string, line, col int, sev Severity, text string, ok bool) {
	t, found := strings.CutPrefix(strings.TrimLeft(raw, " \t"), "(")
	if !found {
		return
	}
	i, j := strings.Index(t, ") Error: "), strings.Index(t, ") Warning: ")
	word, at := "Error", i
	if i < 0 || j >= 0 && j < i {
		word, at = "Warning", j
	}
	if at < 0 {
		return
	}
	text = t[at+len(") "+word+": "):]
	loc := t[:at]
	sp := strings.LastIndexByte(loc, ' ')
	if sp < 1 {
		return
	}
	ls, cs, found := strings.Cut(loc[sp+1:], ":")
	if !found {
		return
	}
	l, ok1 := atoi(ls)
	cl, ok2 := atoi(cs)
	if !ok1 || !ok2 {
		return
	}
	return strings.TrimSpace(loc[:sp]), l, cl, severityOf(strings.ToLower(word)), text, true
}

// kickAt parses "at line N, column M in FILE".
func kickAt(s string) (line, col int, file string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "at line ") {
		return
	}
	s = s[len("at line "):]
	i := strings.Index(s, ", column ")
	if i < 0 {
		return
	}
	line, ok1 := atoi(s[:i])
	s = s[i+len(", column "):]
	j := strings.Index(s, " in ")
	if j < 0 || !ok1 {
		return 0, 0, "", false
	}
	col, ok2 := atoi(s[:j])
	file = strings.Trim(strings.TrimSpace(s[j+4:]), `"'`)
	return line, col, file, ok2 && file != ""
}

// ---- ca65 + ld65 ----

type ca65Adapter struct{}

func (ca65Adapter) Kind() Kind   { return CA65 }
func (ca65Adapter) Name() string { return "ca65/ld65" }

// Plan assembles every source with ca65 and links the objects with ld65 using
// cc65's stock c64-asm.cfg and its BASIC start header (__EXEHDR__, from c64.lib);
// for the 65C02 (Commander X16) cx16-asm.cfg and cx16.lib, the same layout.
// The entry source (Sources[0]) is linked first: the header's SYS enters the
// start of the first object's CODE segment.
func (ca65Adapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkPrograms(CA65, p); err != nil {
		return Plan{}, err
	}
	if err := r.validate(); err != nil {
		return Plan{}, err
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	b := base(r.Output)
	a := Artifacts{PRG: r.Output, Labels: b + ".lbl", Map: b + ".map"}
	if r.DebugInfo {
		a.DebugInfo = b + ".dbg"
	}
	objDir := b + ".obj"
	target := "c64"
	if r.CPU == CPU65C02 {
		target = "cx16" // ca65's cx16 target assembles for the 65C02
	}
	var steps []Command
	var objects []string
	used := map[string]int{}
	for _, src := range r.Sources {
		stem := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		key := strings.ToLower(stem)
		name := stem
		if n := used[key]; n > 0 {
			name = fmt.Sprintf("%s-%d", stem, n)
		}
		used[key]++
		obj := filepath.Join(objDir, name+".o")
		args := []string{"-t", target}
		if r.DebugInfo {
			args = append(args, "-g")
		}
		args = append(args, "--include-dir", filepath.Join(p.CC65Home, "asminc"))
		for _, d := range defs {
			args = append(args, "-D", d.name+"="+strconv.FormatInt(d.value, 10))
		}
		args = append(args, "-o", obj, src)
		steps = append(steps, Command{Path: p.Ca65, Args: args, Dir: r.dir(), Tool: "ca65"})
		objects = append(objects, obj)
	}
	link := []string{
		"-C", filepath.Join(p.CC65Home, "cfg", target+"-asm.cfg"), "-u", "__EXEHDR__",
		"--lib-path", filepath.Join(p.CC65Home, "lib"), "--cfg-path", filepath.Join(p.CC65Home, "cfg"),
		"-o", a.PRG, "-Ln", a.Labels, "-m", a.Map,
	}
	if a.DebugInfo != "" {
		link = append(link, "--dbgfile", a.DebugInfo)
	}
	link = append(link, objects...)
	link = append(link, filepath.Join(p.CC65Home, "lib", target+".lib"))
	steps = append(steps, Command{Path: p.Ld65, Args: link, Dir: r.dir(), Tool: "ld65", NeedsPrevious: true})
	pl := newPlan(CA65, r, a, steps...)
	pl.Dirs = append(pl.Dirs, objDir)
	return pl, nil
}

// Parse reads ca65's "file(5): Error: text" (or "file:5:3: Error: text"),
// ld65's "ld65: Warning: file(45): text" / "ld65: Error: text" and its
// "Unresolved external 'x' referenced in:" blocks.
func (ca65Adapter) Parse(tool, output string, m Mapper) []Diagnostic {
	return parseCA65Style(tool, output, m)
}

// parseCA65Style reads the messages of the cc65 family (cc65, ca65, ld65).
func parseCA65Style(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: tool}
	lines := splitLines(output)
	for i := 0; i < len(lines) && !c.full(); i++ {
		raw := lines[i]
		if rest, ok := strings.CutPrefix(raw, "ld65: "); ok {
			word, text, ok := strings.Cut(rest, ": ")
			if !ok || (word != "Error" && word != "Warning") {
				continue
			}
			c.tool = "ld65"
			if file, line, ok := splitLocParen(firstParen(text)); ok {
				c.add(file, line, 0, severityOf(word), strings.TrimSpace(afterParen(text)))
			} else {
				c.add("", 0, 0, severityOf(word), text)
			}
			continue
		}
		if name, ok := unresolved(raw); ok {
			c.tool = "ld65"
			msg := "Unresolved external '" + name + "' (not defined in any source)"
			found := false
			for j := i + 1; j < len(lines) && j <= i+20; j++ {
				if !strings.HasPrefix(lines[j], " ") && !strings.HasPrefix(lines[j], "\t") {
					break
				}
				if file, line, ok := splitLocParen(strings.TrimSpace(lines[j])); ok {
					c.add(file, line, 0, Error, msg)
					found = true
				}
				i = j
			}
			if !found {
				c.add("", 0, 0, Error, msg)
			}
			continue
		}
		loc, word, text, ok := findSeverity(raw, "Error", "Warning", "Fatal", "Note")
		if !ok {
			continue
		}
		c.tool = tool
		if file, line, ok := splitLocParen(loc); ok {
			c.add(file, line, 0, severityOf(word), text)
		} else if file, line, col, ok := splitLocColon(loc); ok {
			c.add(file, line, col, severityOf(word), text)
		}
	}
	return c.out
}

// firstParen returns the "file(N)" prefix of "file(N): text", or text itself.
func firstParen(s string) string {
	if i := strings.Index(s, "): "); i >= 0 {
		return s[:i+1]
	}
	return s
}

func afterParen(s string) string {
	if i := strings.Index(s, "): "); i >= 0 {
		return s[i+3:]
	}
	return s
}

func unresolved(s string) (string, bool) {
	const pre, post = "Unresolved external '", "' referenced in:"
	t := strings.TrimRight(s, " \t")
	if !strings.HasPrefix(t, pre) || !strings.HasSuffix(t, post) || len(t) < len(pre)+len(post) {
		return "", false
	}
	return t[len(pre) : len(t)-len(post)], true
}

// ---- DASM ----

type dasmAdapter struct{}

func (dasmAdapter) Kind() Kind   { return DASM }
func (dasmAdapter) Name() string { return "DASM" }

func (dasmAdapter) Plan(r Request, p Programs) (Plan, error) {
	if err := checkPrograms(DASM, p); err != nil {
		return Plan{}, err
	}
	if err := r.validate(); err != nil {
		return Plan{}, err
	}
	defs, err := sortedDefines(r.Defines)
	if err != nil {
		return Plan{}, err
	}
	b := base(r.Output)
	a := Artifacts{PRG: r.Output, Listing: b + ".lst", Symbols: b + ".sym"}
	// -f1: two-byte load address, then the data (a PRG).
	args := []string{r.Sources[0], "-f1", "-o" + a.PRG, "-l" + a.Listing, "-s" + a.Symbols}
	for _, d := range defs {
		args = append(args, "-D"+d.name+"="+strconv.FormatInt(d.value, 10))
	}
	return newPlan(DASM, r, a, Command{Path: p.Dasm, Args: args, Dir: r.dir(), Tool: "dasm"}), nil
}

// Parse reads "file (12): error: text" and "file (5): warning: text", and
// "Fatal assembly error: text".
func (dasmAdapter) Parse(tool, output string, m Mapper) []Diagnostic {
	c := collector{m: m, tool: "dasm"}
	for _, raw := range splitLines(output) {
		if c.full() {
			break
		}
		if rest, ok := strings.CutPrefix(raw, "Fatal assembly error: "); ok {
			c.add("", 0, 0, Error, rest)
			continue
		}
		loc, word, text, ok := findSeverity(raw, "error", "warning")
		if !ok {
			continue
		}
		if file, line, ok := splitLocParen(loc); ok {
			c.add(file, line, 0, severityOf(word), text)
		}
	}
	return c.out
}
