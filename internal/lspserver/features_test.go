package lspserver

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"pagezero/internal/lsp"
)

const mainSrc = "* = $c000\nstart lda #1\n sta $d020\n jsr helper\n jmp start\n!src \"lib.asm\"\n"
const libSrc = "helper lda #2\n rts\n"

func twoFiles() map[string]string {
	return map[string]string{"pagezero.toml": tomlOne, "main.asm": mainSrc, "lib.asm": libSrc}
}

func TestHoverMemoryAndInstruction(t *testing.T) {
	r := newRig(t, rigOpts{files: twoFiles()})
	u := r.open("main.asm", "asm", mainSrc)
	var h hoverResult
	r.ok("textDocument/hover", at(u, 2, 7), &h) // $d020
	if !strings.Contains(h.Contents.Value, "D020") {
		t.Errorf("memory hover: %q", h.Contents.Value)
	}
	if h.Range == nil || h.Range.Start.Line != 2 {
		t.Errorf("range %+v", h.Range)
	}
	r.ok("textDocument/hover", at(u, 1, 7), &h) // lda
	if !strings.Contains(strings.ToLower(h.Contents.Value), "lda") || !strings.Contains(h.Contents.Value, "|") {
		t.Errorf("instruction hover: %q", h.Contents.Value)
	}
	if x := r.call("textDocument/hover", at(u, 0, 0)); x.Error != nil {
		t.Errorf("%+v", x.Error)
	}
}

func TestDefinitionAndReferencesAcrossFiles(t *testing.T) {
	r := newRig(t, rigOpts{files: twoFiles()})
	u := r.open("main.asm", "asm", mainSrc)
	var locs []location
	r.ok("textDocument/definition", at(u, 3, 7), &locs) // helper
	if len(locs) != 1 || !strings.HasSuffix(locs[0].URI, "lib.asm") || locs[0].Range.Start.Line != 0 {
		t.Fatalf("definition %+v", locs)
	}
	r.ok("textDocument/definition", at(u, 4, 7), &locs) // start, same file
	if len(locs) != 1 || locs[0].URI != u || locs[0].Range.Start.Line != 1 {
		t.Fatalf("definition in file %+v", locs)
	}
	r.ok("textDocument/references", at(u, 3, 7), &locs)
	if len(locs) != 2 {
		t.Fatalf("references %+v", locs)
	}
	var files []string
	for _, l := range locs {
		files = append(files, l.URI[strings.LastIndex(l.URI, "/")+1:])
	}
	if strings.Join(files, ",") != "main.asm,lib.asm" && strings.Join(files, ",") != "lib.asm,main.asm" {
		t.Errorf("files %v", files)
	}
}

func TestRenameWithPrepare(t *testing.T) {
	r := newRig(t, rigOpts{files: twoFiles()})
	u := r.open("main.asm", "asm", mainSrc)
	var prep struct {
		Range       lsp.Range
		Placeholder string
	}
	r.ok("textDocument/prepareRename", at(u, 3, 7), &prep)
	if prep.Placeholder != "helper" || prep.Range.Start.Character != 5 || prep.Range.End.Character != 11 {
		t.Errorf("prepare %+v", prep)
	}
	var we workspaceEdit
	p := at(u, 3, 7)
	p["newName"] = "assist"
	r.ok("textDocument/rename", p, &we)
	if len(we.Changes) != 2 {
		t.Fatalf("changes %+v", we.Changes)
	}
	for uri, es := range we.Changes {
		if len(es) != 1 || es[0].NewText != "assist" {
			t.Errorf("%s: %+v", uri, es)
		}
	}
	// A mnemonic is not renamable; a clash is refused with a message.
	p = at(u, 3, 7)
	p["newName"] = "start"
	if x := r.call("textDocument/rename", p); x.Error == nil || !strings.Contains(x.Error.Message, "start") {
		t.Errorf("clash: %+v", x.Error)
	}
	if x := r.call("textDocument/prepareRename", at(u, 0, 0)); x.Error == nil {
		t.Error("prepareRename on a number should fail")
	}
}

func TestRenameLocalLabelScope(t *testing.T) {
	src := "a1 ldx #0\n.loop dex\n bne .loop\n rts\nb1 ldx #0\n.loop dex\n bne .loop\n rts\n"
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": tomlOne, "main.asm": src}})
	u := r.open("main.asm", "asm", src)
	var we workspaceEdit
	p := at(u, 2, 6)
	p["newName"] = "again"
	r.ok("textDocument/rename", p, &we)
	es := we.Changes[u]
	if len(es) != 2 || es[0].Range.Start.Line != 1 || es[1].Range.Start.Line != 2 {
		t.Errorf("only the first routine's .loop changes: %+v", es)
	}
}

func TestDocumentSymbolsAndWorkspaceSymbols(t *testing.T) {
	r := newRig(t, rigOpts{files: twoFiles()})
	u := r.open("main.asm", "asm", mainSrc)
	var syms []documentSymbol
	r.ok("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": u}}, &syms)
	if len(syms) != 1 || syms[0].Name != "start" || syms[0].SelectionRange.Start.Line != 1 {
		t.Errorf("outline %+v", syms)
	}
	var ws []symbolInformation
	r.ok("workspace/symbol", map[string]any{"query": "helper"}, &ws)
	if len(ws) != 1 || !strings.HasSuffix(ws[0].Location.URI, "lib.asm") {
		t.Errorf("workspace symbols %+v", ws)
	}
}

func TestCompletion(t *testing.T) {
	src := "start nop\n ld\n"
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": tomlOne, "main.asm": src, "lib.asm": libSrc}})
	u := r.open("main.asm", "asm", src)
	var res struct{ Items []completionItem }
	r.ok("textDocument/completion", at(u, 1, 3), &res)
	found := map[string]*completionItem{}
	for i := range res.Items {
		found[strings.ToLower(res.Items[i].Label)] = &res.Items[i]
	}
	if found["lda"] == nil || found["ldx"] == nil {
		t.Fatalf("mnemonics missing in %d items", len(res.Items))
	}
	if te := found["lda"].TextEdit; te == nil || te.Range.Start.Character != 1 || te.Range.End.Character != 3 {
		t.Errorf("edit %+v", te)
	}
	// Project labels and I/O names.
	src2 := "start nop\n sta he\n sta bord\n!src \"lib.asm\"\n"
	r.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": u, "version": 2}, "contentChanges": []any{map[string]any{"text": src2}}})
	r.ok("textDocument/completion", at(u, 1, 7), &res)
	ok := false
	for _, it := range res.Items {
		ok = ok || it.Label == "helper"
	}
	if !ok {
		t.Errorf("helper not completed: %d items", len(res.Items))
	}
}

func TestLiveDiagnosticsAndDebounce(t *testing.T) {
	r := newRig(t, rigOpts{})
	u := r.open("main.asm", "asm", "* = $c000\n lda #1\n bogus $zz\n")
	ds := r.diagsOf(u)
	if len(ds) == 0 || ds[0].Severity != sevError || ds[0].Range.Start.Line != 2 {
		t.Fatalf("diagnostics %+v", ds)
	}
	// Rapid typing: one publication after the quiet time, with the final text.
	for i := 0; i < 5; i++ {
		r.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": u, "version": 2 + i},
			"contentChanges": []any{map[string]any{"range": map[string]any{"start": pos(2, 0), "end": pos(2, 100)}, "text": " nop"}}})
	}
	ds = r.diagsOf(u)
	if len(ds) != 0 {
		t.Errorf("after the fix: %+v", ds)
	}
	time.Sleep(200 * time.Millisecond)
	extra := 0
	for {
		select {
		case b := <-r.msgs:
			if strings.Contains(string(b), "publishDiagnostics") {
				extra++
			}
			continue
		default:
		}
		break
	}
	if extra != 0 {
		t.Errorf("%d extra publications: debounce failed", extra)
	}
}

func TestOtherAssemblersGetNoBuiltinDiagnostics(t *testing.T) {
	toml := "name = \"k\"\n[[targets]]\nname = \"main\"\nassembler = \"ca65\"\nsources = [\"main.s\"]\n"
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": toml, "main.s": ".segment \"CODE\"\n lda #1\n"}})
	u := r.open("main.s", "asm", ".segment \"CODE\"\n lda #1\n .proc foo\n .endproc\n")
	if ds := r.diagsOf(u); len(ds) != 0 {
		t.Errorf("false diagnostics for ca65: %+v", ds)
	}
	var syms []documentSymbol
	r.ok("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": u}}, &syms)
	if len(syms) == 0 {
		t.Error("outline works for every assembler")
	}
}

func TestACMEAndTass64(t *testing.T) {
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": "name = \"t\"\n[[targets]]\nname = \"main\"\nassembler = \"64tass\"\nsources = [\"main.asm\"]\n", "main.asm": "*=$c000\nloop lda #1\n jmp loop\n"}})
	u := r.open("main.asm", "asm", "*=$c000\nloop lda #1\n jmp bad_label\n")
	ds := r.diagsOf(u)
	if len(ds) == 0 || !strings.Contains(strings.ToLower(ds[0].Message), "bad_label") {
		t.Errorf("64tass diagnostics %+v", ds)
	}
}

func TestBasic(t *testing.T) {
	src := "10 print \"hi\"\n20 goto 10\n15 rem\n"
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": "name = \"b\"\n[[targets]]\nname = \"main\"\nsources = [\"main.bas\"]\n", "main.bas": src}})
	u := r.open("main.bas", "basic", src)
	ds := r.diagsOf(u)
	if len(ds) == 0 {
		t.Error("the line out of order is not reported")
	}
	var locs []location
	r.ok("textDocument/definition", at(u, 1, 8), &locs)
	if len(locs) != 1 || locs[0].Range.Start.Line != 0 {
		t.Errorf("GOTO 10 definition %+v", locs)
	}
	var syms []documentSymbol
	r.ok("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": u}}, &syms)
	if len(syms) != 3 {
		t.Errorf("line outline %+v", syms)
	}
	var h hoverResult
	r.ok("textDocument/hover", at(u, 0, 4), &h)
	if h.Contents.Value == "" {
		t.Error("keyword hover")
	}
}

func TestBasicRenameVariable(t *testing.T) {
	src := "10 ab=1\n20 print ab\n"
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": "name = \"b\"\n[[targets]]\nname = \"main\"\nsources = [\"main.bas\"]\n", "main.bas": src}})
	u := r.open("main.bas", "basic", src)
	var we workspaceEdit
	p := at(u, 1, 10)
	p["newName"] = "CD"
	r.ok("textDocument/rename", p, &we)
	if len(we.Changes[u]) != 2 {
		t.Errorf("%+v", we.Changes)
	}
}

// ---- positions ----

func TestUTF16PositionsAndCRLF(t *testing.T) {
	// The emoji takes two UTF-16 units and four bytes; CRLF line ends.
	src := "* = $c000\r\nmsg !text \"é😀\", 0\r\nstart jsr target\r\n rts\r\ntarget rts\r\n"
	r := newRig(t, rigOpts{files: map[string]string{"pagezero.toml": tomlOne, "main.asm": src}})
	u := r.open("main.asm", "asm", src)
	var locs []location
	r.ok("textDocument/references", at(u, 2, 11), &locs)
	if len(locs) != 2 {
		t.Fatalf("references %+v", locs)
	}
	var we workspaceEdit
	p := at(u, 2, 11)
	p["newName"] = "dest"
	r.ok("textDocument/rename", p, &we)
	es := we.Changes[u]
	if len(es) != 2 || es[0].Range.Start != (lsp.Position{Line: 2, Character: 10}) || es[0].Range.End.Character != 16 {
		t.Errorf("edits %+v", es)
	}
	// Outline of a line after the emoji line, CRLF.
	var syms []documentSymbol
	r.ok("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": u}}, &syms)
	if len(syms) != 3 || syms[1].SelectionRange.End.Character != 5 {
		t.Errorf("outline %+v", syms)
	}
}

func TestUTF16RangeAfterEmoji(t *testing.T) {
	tx := newText("a😀b é\nx\r\ny", 1)
	if p := tx.pos(len("a😀")); p.Character != 3 {
		t.Errorf("after the emoji: %+v", p)
	}
	if p := tx.pos(len("a😀b é")); p.Character != 6 || p.Line != 0 {
		t.Errorf("end of line: %+v", p)
	}
	if got := tx.lineString(1); got != "x" {
		t.Errorf("CRLF line %q", got)
	}
	if got := applyChange("a😀b", &lsp.Range{Start: lsp.Position{Character: 3}, End: lsp.Position{Character: 4}}, "XY"); got != "a😀XY" {
		t.Errorf("incremental edit %q", got)
	}
	if got := applyChange("one\r\ntwo\r\n", &lsp.Range{Start: lsp.Position{Line: 1}, End: lsp.Position{Line: 1, Character: 3}}, "2"); got != "one\r\n2\r\n" {
		t.Errorf("CRLF edit %q", got)
	}
}

func TestIncrementalEditsReachTheAnalysis(t *testing.T) {
	r := newRig(t, rigOpts{files: twoFiles()})
	u := r.open("main.asm", "asm", mainSrc)
	// Rename a use to a name that is defined: hover on it now explains it.
	r.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": u, "version": 2}, "contentChanges": []any{
		map[string]any{"range": map[string]any{"start": pos(2, 5), "end": pos(2, 10)}, "text": "$d021"}}})
	var h hoverResult
	r.ok("textDocument/hover", at(u, 2, 7), &h)
	if !strings.Contains(h.Contents.Value, "D021") {
		t.Errorf("hover after edit: %q", h.Contents.Value)
	}
}

func TestURIs(t *testing.T) {
	for _, c := range []struct{ uri, win, unix string }{
		{"file:///C:/Users/me/a%20b.asm", `C:\Users\me\a b.asm`, "/C:/Users/me/a b.asm"},
		{"file:///c%3A/Users/me/x.asm", `C:\Users\me\x.asm`, "/c:/Users/me/x.asm"},
		{"file://server/share/x.asm", `\\server\share\x.asm`, ""},
		{"file:///home/me/x.asm", "", "/home/me/x.asm"},
	} {
		if got, ok := uriToPathOS(c.uri, true); (got != c.win) || ok != (c.win != "") {
			t.Errorf("windows %s: %q %v", c.uri, got, ok)
		}
		if got, ok := uriToPathOS(c.uri, false); (got != c.unix) || ok != (c.unix != "") {
			t.Errorf("unix %s: %q %v", c.uri, got, ok)
		}
	}
	if _, ok := uriToPath("untitled:Untitled-1"); ok {
		t.Error("untitled is not a file")
	}
	if got := pathToURIOS(`C:\Users\me\a b.asm`, true); got != "file:///C:/Users/me/a%20b.asm" {
		t.Errorf("%s", got)
	}
	if got := pathToURIOS(`\\server\share\x.asm`, true); got != "file://server/share/x.asm" {
		t.Errorf("%s", got)
	}
	if got := pathToURIOS("/home/me/x y.asm", false); got != "file:///home/me/x%20y.asm" {
		t.Errorf("%s", got)
	}
}

// ---- trust ----

func TestBuildOnSaveNeedsATrustedFolder(t *testing.T) {
	r := newRig(t, rigOpts{untrusted: true})
	u := r.open("main.asm", "asm", "* = $c000\n nop\n")
	r.notify("textDocument/didSave", map[string]any{"textDocument": map[string]any{"uri": u}})
	note := r.waitNote("window/logMessage", nil)
	if !strings.Contains(string(note), "not trusted") || !strings.Contains(string(note), "Trust Project Folder") {
		t.Errorf("message %s", note)
	}
	time.Sleep(100 * time.Millisecond)
	r.mu.Lock()
	n := r.builds
	r.mu.Unlock()
	if n != 0 {
		t.Fatalf("an untrusted folder was built %d times", n)
	}
	// The built-in analysis still works.
	r.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": u, "version": 2}, "contentChanges": []any{map[string]any{"text": "* = $c000\n bogus $zz\n"}}})
	got := false
	for i := 0; i < 5 && !got; i++ {
		got = len(r.diagsOf(u)) > 0
	}
	if !got {
		t.Error("no live diagnostics in an untrusted folder")
	}
}

func TestBuildOnSavePublishesProblems(t *testing.T) {
	r := newRig(t, rigOpts{})
	u := r.open("main.asm", "asm", "* = $c000\n nop\n")
	r.diagsOf(u)
	r.mu.Lock()
	r.buildFn = func() (*buildResult, error) { return failingBuild(), nil }
	r.mu.Unlock()
	r.notify("textDocument/didSave", map[string]any{"textDocument": map[string]any{"uri": u}})
	for {
		ds := r.diagsOf(u)
		if len(ds) == 1 && ds[0].Source == "acme" {
			if ds[0].Range.Start.Line != 1 || !strings.Contains(ds[0].Message, "boom") {
				t.Errorf("%+v", ds[0])
			}
			break
		}
	}
	r.mu.Lock()
	n := r.builds
	r.mu.Unlock()
	if n != 1 {
		t.Errorf("builds %d", n)
	}
}

func TestNoProjectFallsBackToTheFile(t *testing.T) {
	root := writeFiles(t, map[string]string{"a.asm": "* = $c000\nfoo lda #1\n jmp foo\n"})
	r := newRig(t, rigOpts{files: map[string]string{"x.txt": ""}})
	u := pathToURI(root + "/a.asm")
	r.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": u, "languageId": "asm", "version": 1, "text": "* = $c000\nfoo lda #1\n jmp foo\n"}})
	var locs []location
	r.ok("textDocument/definition", at(u, 2, 7), &locs)
	if len(locs) != 1 || locs[0].Range.Start.Line != 1 {
		t.Errorf("definition without a project: %+v", locs)
	}
	var we workspaceEdit
	p := at(u, 2, 7)
	p["newName"] = "bar"
	r.ok("textDocument/rename", p, &we)
	if len(we.Changes[u]) != 2 {
		t.Errorf("rename without a project: %+v", we.Changes)
	}
	r.notify("textDocument/didSave", map[string]any{"textDocument": map[string]any{"uri": u}})
	time.Sleep(100 * time.Millisecond)
	if r.builds != 0 {
		t.Error("built without a project")
	}
}

var _ = json.Marshal

func TestManyChangesInOneNotificationStayFast(t *testing.T) {
	big := strings.Repeat("nop\n", 500_000)
	r := newRig(t, rigOpts{})
	u := r.open("main.asm", "asm", big)
	var changes []any
	for i := 0; i < 400; i++ {
		changes = append(changes, map[string]any{"range": map[string]any{"start": pos(i, 0), "end": pos(i, 0)}, "text": ";"})
	}
	start := time.Now()
	r.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": u, "version": 2}, "contentChanges": changes})
	var h hoverResult
	r.ok("textDocument/hover", at(u, 399, 1), &h)
	if d := time.Since(start); d > speedFactor*1500*time.Millisecond {
		t.Errorf("400 changes took %v", d)
	}
}
