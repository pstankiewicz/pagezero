package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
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

var toolListing = &tool{
	name: "listing", title: "List the BASIC program",
	description: "Build a BASIC or structured BASIC target and return its numbered BASIC listing, read back from the built PRG " +
		"(petcat text: lower case keywords, {control codes}), with each line's LIST length (the number, a space and the " +
		"text; over_screen_line when it is over what the screen editor takes, 80 on the C64). For structured BASIC also " +
		"source_lines (each .sbas line and the BASIC line it became) and variables (each long name and its two-letter " +
		"BASIC name, PROC and FUNCTION locals as proc.name).",
	schema: obj(map[string]any{
		"target":  strProp("Target name. Default: the first BASIC or structured BASIC target.", 100),
		"profile": profileProp,
		"defines": definesProp,
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target  string           `json:"target"`
			Profile string           `json:"profile"`
			Defines map[string]int64 `json:"defines"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		ws, r := s.openBasic(ctx, a.Target)
		if r != nil {
			return r
		}
		if r := setProfile(ws, a.Profile); r != nil {
			return r
		}
		ws.SetDefines(a.Defines)
		p := ws.Project()
		t, ok := p.Target(ws.Target())
		if !ok {
			return errResult("Unknown target.")
		}
		doc := ws.Build(false)
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		if doc.Language != string(project.LangBASIC) && doc.Language != string(project.LangSBASIC) {
			return errResult("The listing tool lists BASIC and structured BASIC targets; this one is " + cli.OneLine(doc.Language, 40) + ".")
		}
		if !doc.OK {
			res := okResult(map[string]any{"built": false, "problems": doc.Problems})
			res.isError = true
			return res
		}
		if !strings.EqualFold(filepath.Ext(doc.Output), ".prg") {
			return errResult("The listing tool reads a PRG; this target builds " + filepath.Ext(doc.Output) + ".")
		}
		_, prgAbs, err := projectPath(p.Root, doc.Output)
		if err != nil {
			return errResult("The program is not in the project folder.")
		}
		prg, err := fsutil.ReadCapped(prgAbs, maxGamePRG)
		if err != nil {
			return errResult("Cannot read the program: " + cli.OneLine(err.Error(), 200))
		}
		mach, _ := p.MachineProfile()
		def := basic.DialectFor(mach)
		if d, ok := basic.DialectByID(t.Dialect); ok && t.Dialect != "" {
			def = d
		}
		text, dialect, err := basic.DetokenizeListing(prg, def)
		if err != nil && len(text) == 0 {
			return errResult("The program cannot be listed: " + cli.OneLine(err.Error(), 200))
		}
		lines := parseListing(string(text), mach.ScreenLineChars)
		out := map[string]any{"target": ws.Target(), "output": doc.Output, "dialect": dialect.ID, "lines": lines}
		if doc.Profile != "" {
			out["profile"] = doc.Profile
		}
		if len(doc.Defines) > 0 {
			out["defines"] = doc.Defines
		}
		if err != nil {
			out["warning"] = "The listing ends early: " + cli.OneLine(err.Error(), 200)
		}
		if doc.Language == string(project.LangSBASIC) && len(t.Sources) > 0 {
			s.addSourceMap(out, p, t, mach.BasicStart, prg, ws.Project().Profiles[doc.Profile].Defines, ws.Defines())
		}
		var sb strings.Builder
		for _, l := range lines {
			sb.WriteString(strconv.Itoa(l.Number) + " " + l.Text + "\n")
		}
		b, _ := marshal(out)
		return textResult(sb.String()+"\n"+string(b), out)
	},
}

// addSourceMap compiles the structured BASIC source again (as the build
// did) for the line map and the names.
func (s *Server) addSourceMap(out map[string]any, p *project.Project, t *project.Target, load uint16, prg []byte, defines, overrides map[string]int64) {
	src, err := p.Resolve(strings.ReplaceAll(t.Sources[0], `\`, "/"))
	if err != nil {
		return
	}
	data, err := fsutil.ReadCapped(src, maxSourceRead)
	if err != nil {
		return
	}
	var dialect *basic.Dialect
	if t.Dialect != "" {
		dialect, _ = basic.DialectByID(t.Dialect)
	}
	res, _ := sbasic.Compile(data, sbasic.Options{Dialect: dialect, Path: src, Root: p.Root, FS: projectFS{p}, LoadAddress: int(load), Defines: defines, Overrides: overrides})
	type srcLine struct {
		File  string `json:"file"`
		Line  int    `json:"line"`
		Basic int    `json:"basic_line"`
	}
	seen := map[string]bool{}
	var sl []srcLine
	for _, l := range res.Lines {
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
			sl = append(sl, srcLine{File: rel, Line: part.Line, Basic: l.Number})
		}
	}
	sort.SliceStable(sl, func(i, j int) bool {
		if sl[i].File != sl[j].File {
			return sl[i].File < sl[j].File
		}
		return sl[i].Line < sl[j].Line
	})
	type name struct {
		Name  string `json:"name"`
		Basic string `json:"basic"`
	}
	names := make([]name, 0, len(res.Names))
	for long, short := range res.Names {
		names = append(names, name{Name: long, Basic: short})
	}
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })
	out["source_lines"] = sl
	out["variables"] = names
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
