package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"pagezero/internal/cli"
	"pagezero/internal/prginfo"
	"pagezero/internal/project"
)

// The export_listing tool: Build > Export PRG BASIC Listing as Source for a
// BASIC target, written to a project file. The text comes from the same
// code as the menu command (prginfo.Analyze, ExportName and ExportText).

var toolExportListing = &tool{
	name: "export_listing", title: "Export the BASIC listing as a file", destructive: true,
	description: "Build a BASIC or structured BASIC target and write its BASIC listing to a project file, as Build > Export PRG " +
		"BASIC Listing as Source does (the same text: petcat text of the built PRG, lower case keywords, {control codes}, " +
		"a .bas file that PageZero can tokenize again). Returns the path written and a summary (lines, bytes), not the text. " +
		"case \"list\" (default) keeps the text as LIST shows it in PageZero; \"upper\" writes every letter outside {control codes} in " +
		"upper case for a printed type-in listing (shifted letters are not told apart: for reading, not for tokenizing). " +
		"variables true adds the table of long names and their two-letter BASIC names after the listing (structured BASIC " +
		"only; then the file is no longer tokenizable). path is relative to the project and must stay inside it; default: " +
		"the PRG's path with .bas (name.<dialect>.bas for a dialect other than BASIC V2). An existing file is replaced only " +
		"with overwrite. Needs a trusted folder.",
	schema: obj(map[string]any{
		"target":    strProp("Target name. Default: the first BASIC or structured BASIC target.", 100),
		"case":      enumProp("\"list\" (default): as the IDE exports it. \"upper\": letters outside {control codes} in upper case, for print.", "list", "upper"),
		"variables": boolProp("Add the long name to BASIC name table (structured BASIC). Default false."),
		"profile":   profileProp,
		"defines":   definesProp,
		"dialect":   strProp("Listing of this BASIC dialect id (the ids the IDE lists for the PRG). Default: BASIC V2.", 40),
		"path":      strProp("Project file to write (forward slashes). Default: the PRG's path with .bas.", maxPathArg),
		"overwrite": boolProp("Replace path when it exists. Default false."),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target    string           `json:"target"`
			Profile   string           `json:"profile"`
			Defines   map[string]int64 `json:"defines"`
			Case      string           `json:"case"`
			Variables bool             `json:"variables"`
			Dialect   string           `json:"dialect"`
			Path      string           `json:"path"`
			Overwrite bool             `json:"overwrite"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Case != "" && a.Case != "list" && a.Case != "upper" {
			return errResult("case must be \"list\" or \"upper\".")
		}
		b, r := s.buildListing(ctx, a.Target, "export_listing", a.Profile, a.Defines)
		if r != nil {
			return r
		}
		info, err := prginfo.Analyze(b.prg)
		if err != nil || len(info.Listings) == 0 {
			return errResult("This program has no BASIC listing to export.")
		}
		idx := 0
		if a.Dialect != "" {
			idx = -1
			ids := make([]string, len(info.Listings))
			for i, l := range info.Listings {
				ids[i] = l.Dialect
				if l.Dialect == a.Dialect {
					idx = i
				}
			}
			if idx < 0 {
				return errResult("The program has no listing for dialect " + cli.OneLine(a.Dialect, 40) + "; the dialects are " + strings.Join(ids, ", ") + ".")
			}
		}
		opt := prginfo.ExportOptions{Upper: a.Case == "upper"}
		if a.Variables {
			if b.doc.Language != string(project.LangSBASIC) || len(b.t.Sources) == 0 {
				return errResult("variables needs a structured BASIC target; this one is " + cli.OneLine(b.doc.Language, 40) + ".")
			}
			res, ok := compileSource(b.p, b.t, b.mach.BasicStart, b.defs, b.over)
			if !ok {
				return errResult("Cannot read the source for the variable table.")
			}
			for _, v := range variableList(res) {
				opt.Vars = append(opt.Vars, prginfo.ExportVar{Name: v.Name, Basic: v.Basic})
			}
		}
		l := info.Listings[idx]
		data := []byte(prginfo.ExportText(l, opt))
		out := a.Path
		if out == "" {
			base := strings.TrimSuffix(b.doc.Output, filepath.Ext(b.doc.Output))
			out = prginfo.ExportName(base, idx, l) + ".bas"
		}
		rel, r := writeProjectText(b.p.Root, out, data, a.Overwrite)
		if r != nil {
			return r
		}
		res := map[string]any{
			"target": b.ws.Target(), "output": b.doc.Output, "path": rel, "dialect": l.Dialect,
			"lines": textLines(data), "bytes": len(data),
			"case": map[bool]string{false: "list", true: "upper"}[opt.Upper], "variables": len(opt.Vars),
		}
		if b.doc.Profile != "" {
			res["profile"] = b.doc.Profile
		}
		if len(b.doc.Defines) > 0 {
			res["defines"] = b.doc.Defines
		}
		if l.Truncated {
			res["warning"] = "The listing ends early: the program ends inside a line."
		}
		return okResult(res)
	},
}

// textLines counts the lines of text; a last line without a newline counts.
func textLines(b []byte) int {
	n := bytes.Count(b, []byte("\n"))
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n
}
