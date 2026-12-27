package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/machine"
	"pagezero/internal/project"
)

// The listing tool: the numbered BASIC listing of the built program, read
// back from its PRG, and for structured BASIC the map from the source to
// the BASIC lines and the variable names.

// maxSourceRead bounds a source file the listing tool compiles.
const maxSourceRead = 4 << 20

// listLine is one line of the listing.
type listLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"` // petcat text, without the number
	// ListLength is what LIST shows: the number, a space and the text, a
	// {control code} counting as one character.
	ListLength int  `json:"list_length"`
	Over       bool `json:"over_screen_line,omitempty"`
}

// listedLength counts the characters LIST shows for a petcat text line.
func listedLength(text string) int {
	n := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '{' {
			if j := strings.IndexByte(text[i:], '}'); j > 0 {
				i += j
			}
		}
		n++
	}
	return n
}

// parseListing splits petcat text into numbered lines.
func parseListing(text string, screen int) []listLine {
	var out []listLine
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		l = strings.TrimLeft(l, " ") // petcat pads the numbers
		i := 0
		num := 0
		for i < len(l) && l[i] >= '0' && l[i] <= '9' && i < 6 {
			num = num*10 + int(l[i]-'0')
			i++
		}
		if i == 0 {
			continue
		}
		body := strings.TrimPrefix(l[i:], " ")
		ll := listLine{Number: num, Text: body, ListLength: listedLength(l)}
		ll.Over = screen > 0 && ll.ListLength > screen
		out = append(out, ll)
	}
	return out
}

// projectFS gives the structured BASIC compiler the files of the project
// only (as the build does).
type projectFS struct{ p *project.Project }

func (f projectFS) ReadFile(path string) ([]byte, error) {
	rel, ok := f.p.Rel(filepath.FromSlash(path))
	if !ok {
		return nil, errors.New("outside the project folder")
	}
	abs, err := f.p.Resolve(rel)
	if err != nil {
		return nil, err
	}
	return fsutil.ReadCapped(abs, maxSourceRead)
}

// builtListing is a built BASIC target with its PRG read back.
type builtListing struct {
	ws   *cli.Workspace
	p    *project.Project
	t    *project.Target
	doc  cli.BuildDoc
	prg  []byte
	mach machine.Profile
	// defs and over are the profile's defines and the call's defines, for
	// compiling the source again as the build did.
	defs, over map[string]int64
}

// buildListing builds a BASIC or structured BASIC target and reads its PRG.
func (s *Server) buildListing(ctx context.Context, target, what, profile string, defines map[string]int64) (*builtListing, *toolResult) {
	ws, r := s.openBasic(ctx, target)
	if r != nil {
		return nil, r
	}
	if r := setProfile(ws, profile); r != nil {
		return nil, r
	}
	ws.SetDefines(defines)
	p := ws.Project()
	t, ok := p.Target(ws.Target())
	if !ok {
		return nil, errResult("Unknown target.")
	}
	doc := ws.Build(false)
	if ctx.Err() != nil {
		return nil, errResult("Cancelled.")
	}
	if doc.Language != string(project.LangBASIC) && doc.Language != string(project.LangSBASIC) {
		return nil, errResult("The " + what + " tool lists BASIC and structured BASIC targets; this one is " + cli.OneLine(doc.Language, 40) + ".")
	}
	if !doc.OK {
		res := okResult(map[string]any{"built": false, "problems": doc.Problems})
		res.isError = true
		return nil, res
	}
	if !strings.EqualFold(filepath.Ext(doc.Output), ".prg") {
		return nil, errResult("The " + what + " tool reads a PRG; this target builds " + filepath.Ext(doc.Output) + ".")
	}
	_, prgAbs, err := projectPath(p.Root, doc.Output)
	if err != nil {
		return nil, errResult("The program is not in the project folder.")
	}
	prg, err := fsutil.ReadCapped(prgAbs, maxGamePRG)
	if err != nil {
		return nil, errResult("Cannot read the program: " + cli.OneLine(err.Error(), 200))
	}
	mach, _ := p.MachineProfile()
	return &builtListing{ws: ws, p: p, t: t, doc: doc, prg: prg, mach: mach, defs: p.Profiles[doc.Profile].Defines, over: ws.Defines()}, nil
}

// writeProjectText writes data to a file of the project for an export tool,
// with the checks of write_file (a path inside the project, no .git, no
// program or script, no link out). An existing file is replaced only with
// overwrite. It returns the project path written.
func writeProjectText(root, path string, data []byte, overwrite bool) (string, *toolResult) {
	rel, abs, err := projectPath(root, path)
	if err != nil {
		return "", errResult(err.Error())
	}
	if rel == "" || strings.HasSuffix(rel, "/") {
		return "", errResult("The path names a folder.")
	}
	if len(data) > maxWrite {
		return "", errResult("The text is longer than 512 KiB.")
	}
	if msg := checkWritable(rel); msg != "" {
		return "", errResult(msg)
	}
	if msg := checkWritableReal(root, abs); msg != "" {
		return "", errResult(msg)
	}
	if strings.EqualFold(path_Base(rel), project.FileName) {
		return "", errResult("pagezero.toml is not written by an export.")
	}
	if st, err := os.Lstat(abs); err == nil {
		if st.IsDir() {
			return "", errResult(rel + " is a folder.")
		}
		if !overwrite {
			return "", errResult(rel + " exists; pass overwrite true to replace it, or another path.")
		}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", errResult(fileError("Cannot write", rel, err))
	}
	if _, _, err := projectPath(root, rel); err != nil {
		return "", errResult(err.Error())
	}
	if err := writeAtomic(abs, data); err != nil {
		return "", errResult(fileError("Cannot write", rel, err))
	}
	return rel, nil
}

// path_Base is the last element of a slash path.
func path_Base(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

var toolListing = &tool{
	name: "listing", title: "List the BASIC program",
	description: "Build a BASIC or structured BASIC target and return its numbered BASIC listing, read back from the built PRG " +
		"(petcat text: lower case keywords, {control codes}), with each line's LIST length (the number, a space and the " +
		"text; over_screen_line when it is over what the screen editor takes, 80 on the C64). For structured BASIC also " +
		"source_lines (each .sbas line and the BASIC line it became) and variables (each long name and its two-letter " +
		"BASIC name, PROC and FUNCTION locals as proc.name). The result can be large (a 800 line program is over 100 KB): " +
		"parts picks what is returned (lines, source_lines, variables; default all), from_line and to_line keep the BASIC " +
		"line numbers in a range (lines and source_lines), and path writes the JSON result to a project file and returns " +
		"only a summary (path must end in .json; an existing file is replaced only with overwrite).",
	schema: obj(map[string]any{
		"target":  strProp("Target name. Default: the first BASIC or structured BASIC target.", 100),
		"profile": profileProp,
		"defines": definesProp,
		"parts": map[string]any{"type": "array", "maxItems": 3, "uniqueItems": true,
			"description": "What to return: lines (the numbered listing), source_lines and variables (structured BASIC). Default: all.",
			"items":       map[string]any{"type": "string", "enum": []string{"lines", "source_lines", "variables"}}},
		"from_line": intProp("Keep BASIC lines numbered from this one (lines and source_lines). Default: the first.", 0, 65535),
		"to_line":   intProp("Keep BASIC lines numbered up to this one. Default: the last.", 0, 65535),
		"path":      strProp("Write the JSON result to this .json project file (forward slashes) and return a summary with the path instead of the data.", maxPathArg),
		"overwrite": boolProp("Replace path when it exists. Default false."),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target    string           `json:"target"`
			Profile   string           `json:"profile"`
			Defines   map[string]int64 `json:"defines"`
			Parts     []string         `json:"parts"`
			From      *int             `json:"from_line"`
			To        *int             `json:"to_line"`
			Path      string           `json:"path"`
			Overwrite bool             `json:"overwrite"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		want := map[string]bool{"lines": true, "source_lines": true, "variables": true}
		if len(a.Parts) > 0 {
			want = map[string]bool{}
			for _, p := range a.Parts {
				if p != "lines" && p != "source_lines" && p != "variables" {
					return errResult("Unknown part " + strconv.Quote(cli.OneLine(p, 40)) + "; use lines, source_lines or variables.")
				}
				want[p] = true
			}
		}
		if a.Path != "" && !strings.HasSuffix(strings.ToLower(a.Path), ".json") {
			return errResult("path must name a .json file: listing writes its JSON result there and never replaces a source (export_listing writes the text).")
		}
		from, to := 0, 65535
		if a.From != nil {
			from = *a.From
		}
		if a.To != nil {
			to = *a.To
		}
		if from < 0 || to > 65535 || from > to {
			return errResult("from_line must be 0 or more and not above to_line, which is at most 65535.")
		}
		b, r := s.buildListing(ctx, a.Target, "listing", a.Profile, a.Defines)
		if r != nil {
			return r
		}
		p, t, doc, prg, mach := b.p, b.t, b.doc, b.prg, b.mach
		def := basic.DialectFor(mach)
		if d, ok := basic.DialectByID(t.Dialect); ok && t.Dialect != "" {
			def = d
		}
		text, dialect, err := basic.DetokenizeListing(prg, def)
		if err != nil && len(text) == 0 {
			return errResult("The program cannot be listed: " + cli.OneLine(err.Error(), 200))
		}
		all := parseListing(string(text), mach.ScreenLineChars)
		lines := make([]listLine, 0, len(all))
		for _, l := range all {
			if l.Number >= from && l.Number <= to {
				lines = append(lines, l)
			}
		}
		out := map[string]any{"target": b.ws.Target(), "output": doc.Output, "dialect": dialect.ID, "total_lines": len(all)}
		if doc.Profile != "" {
			out["profile"] = doc.Profile
		}
		if len(doc.Defines) > 0 {
			out["defines"] = doc.Defines
		}
		if want["lines"] {
			out["lines"] = lines
		}
		if err != nil {
			out["warning"] = "The listing ends early: " + cli.OneLine(err.Error(), 200)
		}
		if (want["source_lines"] || want["variables"]) && doc.Language == string(project.LangSBASIC) && len(t.Sources) > 0 {
			s.addSourceMap(out, p, t, mach.BasicStart, prg, want, from, to, b.defs, b.over)
		}
		if a.Path != "" {
			data, _ := marshal(out)
			rel, r := writeProjectText(p.Root, a.Path, data, a.Overwrite)
			if r != nil {
				return r
			}
			sum := map[string]any{"target": out["target"], "output": doc.Output, "path": rel, "bytes": len(data), "total_lines": len(all)}
			if want["lines"] {
				sum["lines"] = len(lines)
			}
			if v, ok := out["source_lines"].([]listSrcLine); ok {
				sum["source_lines"] = len(v)
			}
			if v, ok := out["variables"].([]listVarName); ok {
				sum["variables"] = len(v)
			}
			for _, k := range []string{"warning", "stale"} {
				if v, ok := out[k]; ok {
					sum[k] = v
				}
			}
			return okResult(sum)
		}
		var sb strings.Builder
		if want["lines"] {
			for _, l := range lines {
				sb.WriteString(strconv.Itoa(l.Number) + " " + l.Text + "\n")
			}
			sb.WriteByte('\n')
		}
		j, _ := marshal(out)
		return textResult(sb.String()+string(j), out)
	},
}

// listSrcLine maps a source line to the BASIC line it went into.
type listSrcLine struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Basic int    `json:"basic_line"`
}

// listVarName is a long variable name and its BASIC name.
type listVarName struct {
	Name  string `json:"name"`
	Basic string `json:"basic"`
}

// compileSource compiles the structured BASIC source of a target again (as
// the build did).
func compileSource(p *project.Project, t *project.Target, load uint16, defs, over map[string]int64) (sbasic.Result, bool) {
	src, err := p.Resolve(strings.ReplaceAll(t.Sources[0], `\`, "/"))
	if err != nil {
		return sbasic.Result{}, false
	}
	data, err := fsutil.ReadCapped(src, maxSourceRead)
	if err != nil {
		return sbasic.Result{}, false
	}
	var dialect *basic.Dialect
	if t.Dialect != "" {
		dialect, _ = basic.DialectByID(t.Dialect)
	}
	res, _ := sbasic.Compile(data, sbasic.Options{Dialect: dialect, Path: src, Root: p.Root, FS: projectFS{p}, LoadAddress: int(load), Defines: defs, Overrides: over})
	return res, true
}

// variableList is the long names of a compile and their BASIC names, by name.
func variableList(res sbasic.Result) []listVarName {
	names := make([]listVarName, 0, len(res.Names))
	for long, short := range res.Names {
		names = append(names, listVarName{Name: long, Basic: short})
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })
	return names
}

// addSourceMap compiles the structured BASIC source again (as the build
// did) for the line map and the names, as far as want asks; the source
// lines are those that went into BASIC lines from..to.
func (s *Server) addSourceMap(out map[string]any, p *project.Project, t *project.Target, load uint16, prg []byte, want map[string]bool, from, to int, defs, over map[string]int64) {
	res, ok := compileSource(p, t, load, defs, over)
	if !ok {
		return
	}
	if want["source_lines"] {
		seen := map[string]bool{}
		sl := []listSrcLine{}
		for _, l := range res.Lines {
			if l.Number < from || l.Number > to {
				continue
			}
			for _, part := range l.Parts {
				rel, ok := p.Rel(filepath.FromSlash(part.File))
				if !ok {
					continue
				}
				rel = filepath.ToSlash(rel)
				k := rel + ":" + strconv.Itoa(part.Line)
				if seen[k] {
					continue
				}
				seen[k] = true
				sl = append(sl, listSrcLine{File: rel, Line: part.Line, Basic: l.Number})
			}
		}
		sort.SliceStable(sl, func(i, j int) bool {
			if sl[i].File != sl[j].File {
				return sl[i].File < sl[j].File
			}
			return sl[i].Line < sl[j].Line
		})
		out["source_lines"] = sl
	}
	if want["variables"] {
		out["variables"] = variableList(res)
	}
	if listingStale(res, load, prg) {
		out["stale"] = "The sources changed since the build, or the PRG is not the compiled listing: the map may not match."
	}
}

// listingStale reports whether the compiled source does not tokenize to the
// built PRG. The bytes are compared, not the text: the compiler and the
// detokeniser spell the same bytes differently ({white} and {wht}).
func listingStale(res sbasic.Result, load uint16, prg []byte) bool {
	want, _, _ := basic.Tokenize([]byte(res.Text), basic.Options{LoadAddress: load, Dialect: res.Dialect})
	return !bytes.Equal(want, prg)
}
