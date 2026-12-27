package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/buildinfo"
	"pagezero/internal/cli"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
	"pagezero/internal/memdoc"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/zpasm"
)

// addr is an address argument: a JSON number or a string in any notation the
// IDE reads ($D020, 0xD020, %1010, decimal, a label while debugging).
type addr string

func (a *addr) UnmarshalJSON(b []byte) error {
	var n json.Number
	if len(b) > 0 && b[0] != '"' {
		if err := json.Unmarshal(b, &n); err != nil {
			return fmt.Errorf("an address is a number or a string")
		}
		*a = addr(n.String())
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("an address is a number or a string")
	}
	*a = addr(s)
	return nil
}

// parse reads the address. in is the debug information whose labels count
// (nil for none).
func (a addr) parse(in *ide.Debug) (uint16, *toolResult) {
	s := strings.TrimSpace(string(a))
	if s == "" || len(s) > 100 {
		return 0, errResult("An address is needed: a number, or a string like $D020 or 0xD020.")
	}
	var v uint16
	var err error
	if in != nil {
		v, err = ide.ParseAddr(in.Info(), s)
	} else {
		v, err = ide.ParseAddr(nil, s)
	}
	if err != nil {
		return 0, errResult(cli.OneLine(err.Error(), 200) + ". Use a number between 0 and 65535, or $0000 to $FFFF.")
	}
	return v, nil
}

var toolProjectInfo = &tool{
	name: "project_info", title: "Project information", readOnly: true, open: true,
	description: "Describe the project: name, machine, targets (language, sources, output), source languages, and whether the " +
		"folder is trusted. Works without trust, like memory_doc and asm_info; every other tool needs it.",
	schema: obj(map[string]any{}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct{}
		if r := decode(args, &a); r != nil {
			return r
		}
		root, err := Root(s.cfg.Dir)
		if err != nil {
			return errResult("Cannot tell the project folder: " + cli.OneLine(err.Error(), 300))
		}
		var set settings.Settings
		trusted := false
		if st, err := s.cfg.Env.LoadSettings(); err == nil {
			set, trusted = st, st.Trusts(root)
		}
		_ = set
		info := map[string]any{"root": root, "trusted": trusted, "pagezero": buildinfo.Get(s.cfg.Version)}
		if !trusted {
			info["how_to_trust"] = "Open the folder in PageZero and choose File > Trust Project Folder. Until then only project_info, memory_doc and asm_info work."
		}
		p, err := project.Load(root)
		if err != nil {
			info["error"] = projectLoadError(err)
			return okResult(info)
		}
		info["name"] = p.Name
		info["machine"] = machineID(p)
		if p.Expansion != "" {
			info["expansion"] = p.Expansion
		}
		info["default_profile"] = p.DefaultProfile
		type targetInfo struct {
			Name      string   `json:"name"`
			Language  string   `json:"language"`
			Assembler string   `json:"assembler,omitempty"`
			Output    string   `json:"output"`
			Sources   []string `json:"sources"`
		}
		targets := make([]targetInfo, 0, len(p.Targets))
		langs := map[string]bool{}
		for _, t := range p.Targets {
			src := t.Sources
			if src == nil {
				src = []string{}
			}
			targets = append(targets, targetInfo{Name: t.Name, Language: string(t.Language), Assembler: t.Assembler, Output: t.Output, Sources: src})
			langs[string(t.Language)] = true
		}
		var languages []string
		for l := range langs {
			languages = append(languages, l)
		}
		sort.Strings(languages)
		info["targets"] = targets
		info["languages"] = languages
		return okResult(info)
	},
}

func machineID(p *project.Project) string {
	if p.Machine == "" {
		return machine.C64.ID
	}
	return p.Machine
}

// projectLoadError words a pagezero.toml that cannot be loaded.
func projectLoadError(err error) string {
	var ve *project.ValidationError
	if errors.As(err, &ve) {
		var parts []string
		for i, is := range ve.Issues {
			if i == 10 {
				parts = append(parts, "...")
				break
			}
			msg := is.Message
			if is.Field != "" {
				msg = is.Field + ": " + msg
			}
			if is.Line > 0 {
				msg = "line " + strconv.Itoa(is.Line) + ": " + msg
			}
			parts = append(parts, cli.OneLine(msg, 300))
		}
		return "pagezero.toml has mistakes: " + strings.Join(parts, "; ")
	}
	return cli.OneLine(err.Error(), 300)
}

var toolMemoryDoc = &tool{
	name: "memory_doc", title: "Documentation of an address", readOnly: true, open: true,
	description: "The documentation of a memory address of the project's machine: the register or variable name, the chip, " +
		"what each bit does, and what the CPU sees there for each processor port setting (the built-in memory map).",
	schema: obj(map[string]any{
		"address": addrProp("The address, 0 to 65535."),
	}, "address"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Address addr `json:"address"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		v, r := a.Address.parse(nil)
		if r != nil {
			return r
		}
		// A lookup: it runs nothing, so it needs no trust. The machine comes
		// from pagezero.toml as project_info reads it; the C64 when the file
		// cannot be loaded.
		id := machine.C64.ID
		if root, err := Root(s.cfg.Dir); err == nil {
			if p, err := project.Load(root); err == nil {
				id = machineID(p)
			}
		}
		set, ok := memdoc.For(id)
		if !ok {
			return errResult("There is no memory documentation for the machine " + quoteShort(id) + ".")
		}
		loc, err := i18n.New("en")
		if err != nil {
			return errResult("Internal error: the texts are not available.")
		}
		cell := set.Cell(v)
		md := set.Markdown(cell, memdoc.Options{Lang: "en", L: memdoc.Labels{Tr: func(id string, data map[string]any) string { return loc.TF(id, data) }}})
		return textResult(md, map[string]any{
			"address": int(v), "hex": memdoc.Hex4(v), "machine": id, "name": cell.Name(), "chip": cell.Chip,
			"markdown": md,
		})
	},
}

var toolAsmInfo = &tool{
	name: "asm_info", title: "Cycles and bytes of 6502 code", readOnly: true, open: true,
	description: "Assemble a few lines of 6502 code with the built-in assembler (ACME or 64tass syntax) and report, for each " +
		"instruction, its address, bytes, mnemonic and cycles (\"4+\" means one more cycle when a page is crossed; \"2+\" for a " +
		"branch: one more when taken, two when taken across a page), and the totals. The code starts at $C000 unless it sets *=.",
	schema: obj(map[string]any{
		"code":    strProp("The assembly source, at most 16 KiB. Labels and data directives work; includes do not.", 16<<10),
		"dialect": enumProp("The syntax. Default acme.", "acme", "64tass"),
		"cpu":     enumProp("The processor. Default 6502 (with the undocumented opcodes).", "6502", "65c02"),
	}, "code"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Code    string `json:"code"`
			Dialect string `json:"dialect"`
			CPU     string `json:"cpu"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if len(a.Code) > 16<<10 {
			return errResult("The code is longer than 16 KiB.")
		}
		dialect := zpasm.ACME
		if a.Dialect != "" {
			d, ok := zpasm.ParseDialect(a.Dialect)
			if !ok {
				return errResult("The dialect is acme or 64tass.")
			}
			dialect = d
		}
		cpu := m6502.NMOS6502
		if a.CPU != "" {
			c, ok := m6502.ParseCPU(a.CPU)
			if !ok {
				return errResult("The cpu is 6502 or 65c02.")
			}
			cpu = c
		}
		const entry = "snippet.asm"
		res := zpasm.Assemble(zpasm.Options{Dialect: dialect, Entry: entry, CPU: cpu,
			Files: zpasm.MapSource{entry: "*=$c000\n" + a.Code}, MaxStatements: 200000, MaxPasses: 8})
		type row struct {
			Line     int    `json:"line"`
			Address  string `json:"address"`
			Bytes    string `json:"bytes"`
			Mnemonic string `json:"mnemonic,omitempty"`
			Cycles   string `json:"cycles,omitempty"`
		}
		var rows []row
		var problems []cli.Problem
		srcLines := strings.Split(strings.ReplaceAll(a.Code, "\r\n", "\n"), "\n")
		for _, d := range res.Diagnostics {
			msg := cli.OneLine(d.Message, 300) + localLabelHint(d.Message, srcLines, d.Line-2, d.Col, dialect)
			problems = append(problems, cli.Problem{Line: max(d.Line-1, 0), Col: d.Col, Severity: d.Severity.String(), Message: msg})
			if len(problems) == 50 {
				break
			}
		}
		totalBytes, totalCycles := 0, 0
		for i := range res.Items {
			it := &res.Items[i]
			if it.File != entry {
				continue
			}
			var hex []string
			for _, b := range it.Bytes {
				hex = append(hex, fmt.Sprintf("%02X", b))
			}
			rw := row{Line: it.Line - 1, Address: memdoc.Hex4(uint16(it.Addr)), Bytes: strings.Join(hex, " ")}
			if it.Kind == zpasm.ItemInstr {
				rw.Mnemonic, rw.Cycles = it.Mnemonic, it.CyclesText()
				totalCycles += it.Cycles
			}
			totalBytes += len(it.Bytes)
			if len(rows) < 2000 {
				rows = append(rows, rw)
			}
		}
		if rows == nil {
			rows = []row{}
		}
		if problems == nil {
			problems = []cli.Problem{}
		}
		out := map[string]any{"ok": res.OK(), "items": rows, "bytes": totalBytes, "cycles": totalCycles, "problems": problems}
		if !res.OK() {
			var b strings.Builder
			for _, p := range problems {
				if p.Line > 0 {
					b.WriteString("line " + strconv.Itoa(p.Line))
					if p.Col > 0 {
						b.WriteString(", column " + strconv.Itoa(p.Col))
					}
					b.WriteString(": ")
				}
				b.WriteString(p.String() + "\n")
			}
			return &toolResult{text: "The code does not assemble:\n" + strings.TrimSpace(b.String()), isError: true}
		}
		return okResult(out)
	},
}

// localLabelHint explains a syntax error at an '@' or '.' that is followed by
// a digit: a local label name cannot start with one. i is the 0-based index
// of the source line and col the 1-based column of the error.
func localLabelHint(msg string, lines []string, i, col int, d zpasm.Dialect) string {
	if !strings.Contains(msg, "unexpected '@'") && !strings.Contains(msg, "unexpected '.'") {
		return ""
	}
	if i < 0 || i >= len(lines) || col < 1 || col >= len(lines[i]) {
		return ""
	}
	if c := lines[i][col]; c < '0' || c > '9' {
		return ""
	}
	if d == zpasm.Tass64 {
		return " (hint: a local label in 64tass starts with _, for example _loop1; @ and . are not local label prefixes there)"
	}
	return " (hint: a local label is @name or .name, and the name must start with a letter or _, not a digit: use @a1 or @_1)"
}
