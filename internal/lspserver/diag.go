package lspserver

import (
	"io"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
	"pagezero/internal/lsp"
	"pagezero/internal/symidx"
	"pagezero/internal/zpasm"
)

const (
	source         = "pagezero"
	maxDiagnostics = 200
	maxMessageLen  = 500
)

// schedule arms the debounce timer of a document: the diagnostics are
// computed when the text has been quiet for the debounce time.
func (s *Server) schedule(d *doc) {
	if t := s.timers[d.uri]; t != nil {
		t.Stop()
	}
	uri, ver := d.uri, d.t.ver
	s.timers[uri] = time.AfterFunc(s.cfg.Debounce, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		cur := s.docs[uri]
		if cur == nil || cur.t.ver != ver || s.shutdown || s.ctx.Err() != nil {
			return
		}
		delete(s.timers, uri)
		s.refreshDiags(cur)
	})
}

// refreshDiags computes the live diagnostics of a document and publishes
// them with the problems of the last build.
func (s *Server) refreshDiags(d *doc) {
	d.live = s.liveDiags(d)
	s.publish(d)
}

func (s *Server) publish(d *doc) {
	s.notify("textDocument/publishDiagnostics", map[string]any{
		"uri": d.uri, "version": d.version, "diagnostics": s.mergedDiags(d.uri, d.live, d.pr),
	})
}

// mergedDiags is the live diagnostics of a document and the build problems
// of its file.
func (s *Server) mergedDiags(uri string, live []diagnostic, pr *proj) []diagnostic {
	out := make([]diagnostic, 0, len(live))
	out = append(out, live...)
	if pr != nil {
		for _, b := range s.buildDiags[pr.root][uri] {
			if len(out) >= maxDiagnostics {
				break
			}
			out = append(out, b)
		}
	}
	return out
}

func clip(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	if len(s) > maxMessageLen {
		s = s[:maxMessageLen]
		for len(s) > 0 && s[len(s)-1] >= 0x80 && s[len(s)-1] < 0xC0 {
			s = s[:len(s)-1] // do not cut a UTF-8 sequence
		}
		s += "..."
	}
	return s
}

// identEnd is the end of the word that starts at byte column col of a line,
// or col+1 when there is none there.
func identEnd(line string, col int) int {
	e := col
	for e < len(line) && (line[e] == '_' || line[e] == '.' || line[e] == '@' || line[e] >= '0' && line[e] <= '9' ||
		line[e] >= 'a' && line[e] <= 'z' || line[e] >= 'A' && line[e] <= 'Z' || line[e] >= 0x80) {
		e++
	}
	if e == col {
		e = min(col+1, len(line))
	}
	return e
}

// lineRange is the range of a diagnostic at a 0-based line and byte column
// col (negative: unknown, the whole line without its indent). end, when
// positive, is the byte column after the problem.
func (t *text) lineRange(line, col, end int) lsp.Range {
	if line < 0 || line >= t.Lines() {
		line = max(min(line, t.Lines()-1), 0)
		col, end = -1, 0
	}
	l := t.lineString(line)
	if col < 0 || col > len(l) {
		a := len(l) - len(strings.TrimLeft(l, " \t"))
		return t.colRange(line, a, len(strings.TrimRight(l, " \t")))
	}
	if end <= col {
		end = identEnd(l, col)
	}
	return t.colRange(line, col, end)
}

// liveDiags are the problems the built-in analysis finds in a document's
// text now: the assembler for assembly (as the gutter of the window uses it)
// and the BASIC checks for BASIC. Nothing here starts a program.
func (s *Server) liveDiags(d *doc) []diagnostic {
	if d.big {
		return nil
	}
	var out []diagnostic
	add := func(r lsp.Range, sev int, code, msg string) {
		if len(out) < maxDiagnostics {
			out = append(out, diagnostic{Range: r, Severity: sev, Source: source, Code: code, Message: clip(msg)})
		}
	}
	switch d.lang {
	case symidx.LangAsm:
		a := s.analyse(d)
		if a == nil || a.res == nil {
			return nil
		}
		for _, x := range a.res.Diagnostics {
			if !sameRel(x.File, d.rel) {
				continue
			}
			sev := sevError
			if x.Severity == zpasm.SevWarning {
				sev = sevWarning
			}
			col := -1
			if x.Col > 0 {
				col = x.Col - 1
			}
			add(d.t.lineRange(x.Line-1, col, 0), sev, "", x.Message)
		}
	case symidx.LangBasic:
		dia := basic.ResolveDialect([]byte(d.t.s[:min(len(d.t.s), 2000)]), basic.DialectForMachine(d.path, d.pr.machine()))
		src := d.t.Bytes()
		_, _, diags := basic.Tokenize(src, basic.Options{Dialect: dia})
		diags = append(diags, basic.LintDialect(src, dia)...)
		for _, x := range diags {
			sev := sevInfo
			switch x.Severity {
			case basic.Error:
				sev = sevError
			case basic.Warning:
				sev = sevWarning
			}
			add(d.t.lineRange(x.Line, x.Col, x.End), sev, x.Code, x.Message)
		}
	case symidx.LangSBasic:
		_, diags := sbasic.Compile(d.t.Bytes(), sbasic.Options{Path: filepath.Base(d.path), Defines: d.pr.defaultDefines()})
		for _, x := range diags {
			if x.File != "" && x.File != filepath.Base(d.path) && x.File != d.path {
				continue // a problem of an included file
			}
			sev := sevInfo
			switch x.Severity {
			case sbasic.Error:
				sev = sevError
			case sbasic.Warning:
				sev = sevWarning
			}
			add(d.t.lineRange(x.Line-1, x.Col-1, x.EndCol-1), sev, x.Code, x.Message)
		}
	}
	return dedupeDiags(out)
}

// dedupeDiags drops a generic error ("syntax error ...") when a more
// specific error starts at the same position: the assembler may report one
// mistake twice ("'$' must be followed by hexadecimal digits" and "syntax
// error: unexpected '$'"). Errors that are equally specific all stay. Order
// is kept.
func dedupeDiags(in []diagnostic) []diagnostic {
	type pos struct{ line, ch int }
	generic := func(d diagnostic) bool { return strings.HasPrefix(d.Message, "syntax error") }
	specific := map[pos]bool{}
	for _, d := range in {
		if d.Severity == sevError && !generic(d) {
			specific[pos{d.Range.Start.Line, d.Range.Start.Character}] = true
		}
	}
	out := in[:0:0]
	for _, d := range in {
		if d.Severity == sevError && generic(d) && specific[pos{d.Range.Start.Line, d.Range.Start.Character}] {
			continue
		}
		out = append(out, d)
	}
	return out
}

// ---- build problems on save ----

const untrustedText = "PageZero does not build %s because the folder is not trusted. " +
	"Open the folder in PageZero and choose File > Trust Project Folder. Only the built-in checks run until then."

// startBuild builds the project when a file is saved and publishes the
// problems of the build. A build runs the project's assemblers and
// compilers, so it needs a trusted folder (the rule of pagezero build and
// pagezero mcp); the built-in checks go on without it.
func (s *Server) startBuild(pr *proj) {
	if pr == nil || !pr.hasProject() || !s.opts.build() {
		return
	}
	if pr.building {
		pr.again = true
		return
	}
	env := s.cfg.Env
	env.Stdout, env.Stderr = io.Discard, io.Discard
	env.Ctx = s.ctx
	ws, probs := cli.Open(pr.root, s.opts.Target, env)
	if ws == nil {
		if len(probs) > 0 {
			s.logf("no build: %s", probs[0].Message)
		}
		return
	}
	if !ws.Trusted() {
		if !pr.told {
			pr.told = true
			s.notify("window/logMessage", map[string]any{"type": 3, "message": strings.Replace(untrustedText, "%s", pr.root, 1)})
		}
		return
	}
	pr.building = true
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		doc := ws.Build(false)
		s.mu.Lock()
		defer s.mu.Unlock()
		pr.building = false
		if s.ctx.Err() != nil || s.shutdown {
			return
		}
		s.applyBuild(pr, doc)
		if pr.again {
			pr.again = false
			s.startBuild(pr)
		}
	}()
}

// applyBuild replaces the build problems of a project and publishes the
// files that gained or lost some.
func (s *Server) applyBuild(pr *proj, doc cli.BuildDoc) {
	old := s.buildDiags[pr.root]
	next := map[string][]diagnostic{}
	if doc.Error != "" {
		s.notify("window/logMessage", map[string]any{"type": 2, "message": "build: " + clip(doc.Error)})
	}
	for _, p := range doc.Problems {
		if p.File == "" || strings.Contains(p.File, "..") && !safeRelFile(p.File) {
			continue
		}
		abs := filepath.Join(pr.root, filepath.FromSlash(p.File))
		if !within(pr.root, abs) {
			continue
		}
		uri := pathToURI(abs)
		if od := s.paths[pathKey(abs)]; od != nil {
			uri = od.uri
		}
		if len(next[uri]) >= maxDiagnostics {
			continue
		}
		sev := sevInfo
		switch p.Severity {
		case "error":
			sev = sevError
		case "warning":
			sev = sevWarning
		}
		next[uri] = append(next[uri], diagnostic{Range: s.problemRange(abs, p), Severity: sev, Source: p.Tool, Message: clip(p.Message)})
		if p.Tool == "" {
			next[uri][len(next[uri])-1].Source = source
		}
	}
	s.buildDiags[pr.root] = next
	for uri := range old {
		if _, still := next[uri]; !still {
			s.publishURI(uri, pr)
		}
	}
	for uri := range next {
		s.publishURI(uri, pr)
	}
}

func safeRelFile(p string) bool {
	for _, el := range strings.Split(p, "/") {
		if el == ".." {
			return false
		}
	}
	return true
}

// publishURI publishes a file's diagnostics, open or not.
func (s *Server) publishURI(uri string, pr *proj) {
	if d := s.docs[uri]; d != nil {
		s.publish(d)
		return
	}
	s.notify("textDocument/publishDiagnostics", map[string]any{"uri": uri, "diagnostics": s.mergedDiags(uri, nil, pr)})
}

// problemRange places a problem of a build in a file: the text of the open
// document, else the file on disk (for the UTF-16 columns).
func (s *Server) problemRange(abs string, p cli.Problem) lsp.Range {
	line, col := max(p.Line-1, 0), -1
	if p.Col > 0 {
		col = p.Col - 1
	}
	t := s.textOf(abs)
	if t == nil {
		return lsp.Range{Start: lsp.Position{Line: line, Character: max(col, 0)}, End: lsp.Position{Line: line, Character: max(col, 0) + 1}}
	}
	return t.lineRange(line, col, 0)
}

// textOf is the text of a file: the open document, else the file on disk
// when it is small. nil when it cannot be read.
func (s *Server) textOf(abs string) *text {
	if d := s.paths[pathKey(abs)]; d != nil {
		if d.big {
			return nil
		}
		return d.t
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxDocBytes+1))
	if err != nil || len(b) > MaxDocBytes {
		return nil
	}
	return newText(string(b), 0)
}
