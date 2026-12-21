package lspserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/ide"
	"pagezero/internal/langedit"
	"pagezero/internal/lsp"
	"pagezero/internal/symidx"
)

// Limits on what a client can make the server hold.
const (
	maxDocs       = 512
	maxFolders    = 16
	indexWait     = 5 * time.Second
	maxCompletion = 800
)

// doc is an open document.
type doc struct {
	uri, path, key string
	langID         string // the client's language ID
	lang           string // symidx language, "" for none
	version        int
	t              *text
	big            bool // over MaxDocBytes: kept, not analysed
	pr             *proj
	rel            string // slash path in the project, "" outside it
	ext            string
	hasC           bool // the folder has C sources (a ".s" file may be GNU assembly)
	live           []diagnostic
	prov           langedit.Provider
	an             *analysis
	mem            *memScan
}

// textVer is the version counter handed to providers: it changes with every
// edit of any document.
func (s *Server) newText(str string) *text {
	s.gen++
	return newText(str, s.gen)
}

func (s *Server) request(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return s.initialize(params)
	case "shutdown":
		s.shutdown = true
		return nil, nil
	case "textDocument/hover":
		return s.hoverReq(params)
	case "textDocument/definition":
		return s.definitionReq(params)
	case "textDocument/references":
		return s.referencesReq(params)
	case "textDocument/prepareRename":
		return s.prepareRenameReq(params)
	case "textDocument/rename":
		return s.renameReq(params)
	case "textDocument/documentSymbol":
		return s.documentSymbolReq(params)
	case "textDocument/completion":
		return s.completionReq(params)
	case "textDocument/inlayHint":
		return s.inlayHintReq(params)
	case "workspace/symbol":
		return s.workspaceSymbolReq(params)
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "method not supported: " + method}
}

func (s *Server) notification(method string, params json.RawMessage) {
	if !s.initialized || s.shutdown {
		return
	}
	switch method {
	case "textDocument/didOpen":
		s.didOpen(params)
	case "textDocument/didChange":
		s.didChange(params)
	case "textDocument/didClose":
		s.didClose(params)
	case "textDocument/didSave":
		s.didSave(params)
	case "workspace/didChangeWatchedFiles":
		s.didChangeWatched(params)
	}
}

type initializeParams struct {
	RootURI          string `json:"rootUri"`
	RootPath         string `json:"rootPath"`
	WorkspaceFolders []struct {
		URI string `json:"uri"`
	} `json:"workspaceFolders"`
	InitializationOptions json.RawMessage `json:"initializationOptions"`
}

func (s *Server) initialize(raw json.RawMessage) (any, *rpcError) {
	if s.initialized {
		return nil, &rpcError{Code: codeInvalidRequest, Message: "the server is already initialized"}
	}
	var p initializeParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, &rpcError{Code: codeInvalidParams, Message: "bad parameters"}
		}
	}
	if len(p.InitializationOptions) > 0 && string(p.InitializationOptions) != "null" {
		// A malformed option is ignored: the defaults are safe.
		_ = json.Unmarshal(p.InitializationOptions, &s.opts)
	}
	var folders []string
	for _, f := range p.WorkspaceFolders {
		if path, ok := uriToPath(f.URI); ok {
			folders = append(folders, path)
		}
	}
	if len(folders) == 0 && p.RootURI != "" {
		if path, ok := uriToPath(p.RootURI); ok {
			folders = append(folders, path)
		}
	}
	if len(folders) == 0 && p.RootPath != "" && filepath.IsAbs(p.RootPath) {
		folders = append(folders, p.RootPath)
	}
	if len(folders) == 0 && s.cfg.Dir != "" {
		folders = append(folders, s.cfg.Dir)
	}
	for i, f := range folders {
		if i >= maxFolders {
			break
		}
		if st, err := os.Stat(filepath.Join(f, "pagezero.toml")); err == nil && !st.IsDir() {
			s.addProject(filepath.Clean(f))
		}
	}
	s.initialized = true
	caps := map[string]any{
		"positionEncoding":        "utf-16",
		"textDocumentSync":        map[string]any{"openClose": true, "change": 2, "save": map[string]any{"includeText": false}},
		"hoverProvider":           true,
		"definitionProvider":      true,
		"referencesProvider":      true,
		"renameProvider":          map[string]any{"prepareProvider": true},
		"documentSymbolProvider":  true,
		"workspaceSymbolProvider": true,
		"completionProvider": map[string]any{
			"triggerCharacters": []string{".", "!", "@"},
			"resolveProvider":   false,
		},
	}
	if s.opts.InlayHints {
		caps["inlayHintProvider"] = true
	}
	version := s.cfg.Version
	if version == "" {
		version = "dev"
	}
	return map[string]any{
		"capabilities": caps,
		"serverInfo":   map[string]any{"name": "pagezero", "version": version},
	}, nil
}

// ---- documents ----

type didOpenParams struct {
	TextDocument struct {
		URI        string `json:"uri"`
		LanguageID string `json:"languageId"`
		Version    int    `json:"version"`
		Text       string `json:"text"`
	} `json:"textDocument"`
}

func (s *Server) didOpen(raw json.RawMessage) {
	var p didOpenParams
	if json.Unmarshal(raw, &p) != nil || p.TextDocument.URI == "" {
		return
	}
	td := p.TextDocument
	if old := s.docs[td.URI]; old != nil {
		s.forget(old)
	}
	if len(s.docs) >= maxDocs {
		s.logf("more than %d documents open; %s is not analysed", maxDocs, td.URI)
		return
	}
	d := &doc{uri: td.URI, langID: strings.ToLower(td.LanguageID), version: td.Version}
	d.t = s.newText(td.Text)
	d.big = len(td.Text) > MaxDocBytes
	if path, ok := uriToPath(td.URI); ok {
		d.path, d.key = path, pathKey(path)
		d.ext = strings.ToLower(filepath.Ext(path))
		d.lang = symidx.LangOf(path)
		d.pr = s.projectFor(path)
		d.rel = d.pr.rel(path)
		d.hasC = dirHasC(filepath.Dir(path))
		s.paths[d.key] = d
	} else {
		d.pr = &proj{}
	}
	if d.lang == "" {
		d.lang = langOfID(d.langID)
	}
	s.docs[td.URI] = d
	s.syncIndex(d)
	s.schedule(d)
}

// langOfID maps the language ID of a client to a language the server knows;
// a file name is the better source, so this is the fallback.
func langOfID(id string) string {
	switch id {
	case "asm", "assembly", "assembler", "acme", "64tass", "kickass", "ca65", "dasm", "zpasm", "6502", "6502asm", "asm6502":
		return symidx.LangAsm
	case "basic", "c64basic", "basicv2":
		return symidx.LangBasic
	case "sbasic", "sbas":
		return symidx.LangSBasic
	}
	return ""
}

func dirHasC(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	names, _ := f.Readdirnames(2000)
	for _, n := range names {
		if strings.EqualFold(filepath.Ext(n), ".c") {
			return true
		}
	}
	return false
}

type didChangeParams struct {
	TextDocument struct {
		URI     string `json:"uri"`
		Version int    `json:"version"`
	} `json:"textDocument"`
	ContentChanges []struct {
		Range *lsp.Range `json:"range"`
		Text  string     `json:"text"`
	} `json:"contentChanges"`
}

func (s *Server) didChange(raw json.RawMessage) {
	var p didChangeParams
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	d := s.docs[p.TextDocument.URI]
	if d == nil {
		return
	}
	str := d.t.s
	// one line index per notification, updated by each change
	var x *lsp.LineIndex
	for _, c := range p.ContentChanges {
		if c.Range == nil {
			str, x = c.Text, nil
		} else {
			if x == nil {
				x = lsp.NewLineIndex(str)
			}
			a, b := x.Offset(c.Range.Start), x.Offset(c.Range.End)
			if b < a {
				a, b = b, a
			}
			x = x.Replace(a, b, c.Text)
			str = x.Text()
		}
		if len(str) > 4*MaxDocBytes {
			// Far past the limit: stop copying the text on every edit.
			d.big = true
			str = ""
			break
		}
	}
	d.version = p.TextDocument.Version
	d.t = s.newText(str)
	d.big = d.big || len(str) > MaxDocBytes
	d.live = nil
	s.syncIndex(d)
	s.schedule(d)
}

type uriParams struct {
	TextDocument textDocumentID `json:"textDocument"`
}

func (s *Server) didClose(raw json.RawMessage) {
	var p uriParams
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	d := s.docs[p.TextDocument.URI]
	if d == nil {
		return
	}
	s.forget(d)
	s.gen++
	// The file on disk is the truth again: the index reads it.
	if d.pr != nil && d.rel != "" && d.pr.hasProject() && d.pr.started {
		d.pr.index().UpdateFile(d.rel)
	}
	s.notify("textDocument/publishDiagnostics", map[string]any{"uri": d.uri, "diagnostics": s.mergedDiags(d.uri, nil, d.pr)})
}

func (s *Server) forget(d *doc) {
	delete(s.docs, d.uri)
	if s.paths[d.key] == d {
		delete(s.paths, d.key)
	}
	if t := s.timers[d.uri]; t != nil {
		t.Stop()
		delete(s.timers, d.uri)
	}
}

func (s *Server) didSave(raw json.RawMessage) {
	var p uriParams
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	d := s.docs[p.TextDocument.URI]
	if d == nil {
		return
	}
	s.gen++
	s.startBuild(d.pr)
}

func (s *Server) didChangeWatched(raw json.RawMessage) {
	var p struct {
		Changes []struct {
			URI  string `json:"uri"`
			Type int    `json:"type"`
		} `json:"changes"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	for i, c := range p.Changes {
		if i >= 1000 {
			break
		}
		path, ok := uriToPath(c.URI)
		if !ok || s.paths[pathKey(path)] != nil {
			continue // an open document is the truth
		}
		for _, pr := range s.projs {
			if pr.p == nil || !pr.started || !within(pr.root, path) {
				continue
			}
			if rel, ok := pr.p.Rel(path); ok {
				if c.Type == 3 {
					pr.index().Remove(rel)
				} else {
					pr.index().UpdateFile(rel)
				}
			}
		}
	}
	s.gen++
}

// syncIndex gives the symbol index the text of an open document.
func (s *Server) syncIndex(d *doc) {
	pr := d.pr
	if pr == nil || d.rel == "" || d.big || symidx.LangOf(d.rel) == "" {
		return
	}
	if !pr.hasProject() {
		pr.index().Update(d.rel, d.t.Bytes())
		pr.synced = true
		return
	}
	if pr.started && pr.synced {
		pr.index().Update(d.rel, d.t.Bytes())
	}
}

// readyIndex returns the symbol index of a project when it is built, waiting
// for it a few seconds; nil when it is not available. The first time it also
// gives the index the unsaved text of the open documents, which the scan of
// the disk does not know.
func (s *Server) readyIndex(pr *proj) *ide.SymbolIndex { return s.index(pr, true) }

// indexNow is readyIndex without the wait: nil while the index is built.
func (s *Server) indexNow(pr *proj) *ide.SymbolIndex { return s.index(pr, false) }

func (s *Server) index(pr *proj, wait bool) *ide.SymbolIndex {
	if pr == nil || pr.err != nil {
		return nil
	}
	x := pr.index()
	if pr.hasProject() {
		deadline := time.Now().Add(indexWait)
		for {
			if done, _ := x.Done(); done {
				break
			}
			if !wait || time.Now().After(deadline) {
				return nil
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if !pr.synced {
		pr.synced = true
		for _, d := range s.docs {
			if d.pr == pr && d.rel != "" && !d.big && symidx.LangOf(d.rel) != "" {
				x.Update(d.rel, d.t.Bytes())
			}
		}
	}
	return x
}
