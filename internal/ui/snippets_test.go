package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lang"
	"pagezero/internal/problems"
	"pagezero/internal/snippet"
	"pagezero/internal/toolchain"
)

func snippetWindow(t *testing.T, user map[string]string, proj map[string]string) (*harness, *ide.UserConfig) {
	t.Helper()
	files := map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "start:\n  \n",
	}
	for n, b := range proj {
		files[".pagezero/snippets/"+n] = b
	}
	root := writeProject(t, files)
	h, cfg := scriptWindow(t, root, nil)
	for n, b := range user {
		p := filepath.Join(cfg.Dir, snippet.DirName, n)
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(b), 0o644))
	}
	h.s.snippetsReload()
	h.waitFor("the snippets", func() bool { h.frame(); return h.s.snip.ch == nil })
	return h, cfg
}

const snipUserAsm = `[[snippet]]
prefix = "loop"
name = "My loop"
body = "my ${1:loop}"

[[snippet]]
prefix = "broken"
body = "${1"
`

const snipProjAsm = `[[snippet]]
prefix = "loop"
name = "Project loop"
body = "proj $1"
`

func TestSnippetsProjectOverridesUserOverridesBuiltin(t *testing.T) {
	h, _ := snippetWindow(t, map[string]string{"asm.toml": snipUserAsm}, nil)
	by := map[string]snippet.Snippet{}
	for _, sn := range h.s.snippetSet().For("asm") {
		by[sn.Prefix] = sn
	}
	if by["loop"].Name != "My loop" || by["irq"].Source != snippet.Builtin {
		t.Fatalf("user did not override the built-in: %+v", by)
	}
	h2, _ := snippetWindow(t, map[string]string{"asm.toml": snipUserAsm}, map[string]string{"asm.toml": snipProjAsm})
	for _, sn := range h2.s.snippetSet().For("asm") {
		if sn.Prefix == "loop" && sn.Name != "Project loop" {
			t.Fatalf("project did not override: %+v", sn)
		}
	}
}

func TestSnippetProblemsAndJump(t *testing.T) {
	h, _ := snippetWindow(t, map[string]string{"asm.toml": snipUserAsm}, map[string]string{"bad.toml": "[[snippet\n"})
	var user, proj bool
	for i := 0; i < h.s.probs.Len(); i++ {
		p := h.s.probs.At(i)
		if p.Tool != snippetTool {
			continue
		}
		if p.Severity != toolchain.Error || h.s.problemMessage(p) == p.Key {
			t.Errorf("problem %+v: %q", p, h.s.problemMessage(p))
		}
		switch p.File {
		case userSnipPrefix + "asm.toml":
			user = true
			if p.Line != 6 || !strings.Contains(h.s.problemMessage(p), "broken") {
				t.Errorf("user problem %+v %q", p, h.s.problemMessage(p))
			}
			if !h.s.jump(p) || !strings.HasSuffix(h.s.cur.doc.Path, "asm.toml") {
				t.Errorf("jump: %q", h.s.status)
			}
		case projSnipDir + "/bad.toml":
			proj = true
			if !h.s.jump(p) {
				t.Errorf("jump to the project file: %q", h.s.status)
			}
		}
	}
	if !user || !proj {
		t.Fatalf("problems: user %v project %v", user, proj)
	}
}

func TestInsertSnippetCommand(t *testing.T) {
	h, _ := snippetWindow(t, map[string]string{"asm.toml": snipUserAsm}, nil)
	if !h.s.cmdEnabled(ide.CmdEditInsertSnippet) {
		t.Fatal(h.s.cmdDisabledReason(ide.CmdEditInsertSnippet))
	}
	h.s.ed.SetCaret(h.s.ed.Buf.Len())
	h.s.runCommand(ide.CmdEditInsertSnippet)
	if !h.s.pal.open || len(h.s.pal.items) < 2 {
		t.Fatalf("palette open %v, rows %d", h.s.pal.open, len(h.s.pal.items))
	}
	for i, it := range h.s.pal.items {
		if strings.HasPrefix(it.title, "loop") {
			h.s.paletteRun(i)
			break
		}
	}
	if !strings.Contains(string(h.s.ed.Buf.Bytes()), "my loop") || !h.s.ed.SnippetActive() {
		t.Fatalf("not inserted: %q", h.s.ed.Buf.Bytes())
	}
}

func TestSnippetCompletionItems(t *testing.T) {
	h, _ := snippetWindow(t, map[string]string{"asm.toml": snipUserAsm}, nil)
	items := h.s.snippetItems(h.s.cur)
	var found bool
	for _, it := range items {
		if it.Insert == "loop" && it.Snippet != nil && strings.Contains(it.Detail, "snippet: My loop") {
			found = true
		}
	}
	if !found {
		t.Fatalf("items %+v", items)
	}
}

func TestSnippetEmptyListExplainsAndOffersTheCommand(t *testing.T) {
	root := writeProject(t, map[string]string{"a.txt": "x\n"})
	h, cfg := scriptWindow(t, root, nil)
	h.s.runCommand(ide.CmdEditInsertSnippet)
	if !h.s.pal.open || len(h.s.pal.items) != 1 || !strings.Contains(h.s.pal.items[0].title, "No snippets") {
		t.Fatalf("empty state: %+v", h.s.pal.items)
	}
	h.s.paletteRun(0)
	if _, err := os.Stat(filepath.Join(cfg.Dir, snippet.DirName, "text.toml")); err != nil {
		t.Fatalf("the user file was not made: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(cfg.Dir, snippet.DirName, "text.toml"))
	if string(b) != snippetTemplate {
		t.Fatal("template")
	}
	// The commented example parses without a snippet or an issue.
	sn, is := snippet.ParseFile("t.toml", b, snippet.User)
	if len(sn) != 0 || len(is) != 0 {
		t.Fatalf("%v %v", sn, is)
	}
}

func TestSnippetCommandsDisabledReasons(t *testing.T) {
	h, _ := snippetWindow(t, nil, nil)
	h.s.ed.Buf.SetReadOnly(true)
	if h.s.cmdEnabled(ide.CmdEditInsertSnippet) || !strings.Contains(h.s.cmdDisabledReason(ide.CmdEditInsertSnippet), "edit") {
		t.Fatalf("read only text: %q", h.s.cmdDisabledReason(ide.CmdEditInsertSnippet))
	}
	h.s.ed.Buf.SetReadOnly(false)
	if !h.s.cmdEnabled(ide.CmdEditInsertSnippet) || !h.s.cmdEnabled(ide.CmdEditOpenSnippets) {
		t.Fatal("should be enabled")
	}
}

func TestSnippetMessagesInBothLocales(t *testing.T) {
	h, _ := snippetWindow(t, nil, nil)
	keys := []string{"snip_toml", "snip_too_big", "snip_too_many", "snip_too_many_files", "snip_read", "snip_unknown_key",
		"snip_not_text", "snip_body_type", "snip_no_body", "snip_no_prefix", "snip_bad_prefix", "snip_long_name",
		"snip_body_too_long", "snip_body_number", "snip_body_many", "snip_body_expect_number", "snip_body_missing_brace",
		"snip_body_missing_choice_end", "snip_body_nested", "snip_body_choice_end", "snip_body_after_number"}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		for _, k := range keys {
			p := snippetProblem(k)
			msg, ok := h.s.snippetMessage(p)
			if !ok || msg == k || strings.Contains(msg, "{{") {
				t.Errorf("%s %s: %q", lang, k, msg)
			}
		}
	}
}

func snippetProblem(key string) problems.Problem {
	return problems.Problem{Tool: snippetTool, Key: key, Arg: "pfx\x1f3\x1f4"}
}

// TestEmptySnippetListNamesTheLanguage checks that the empty list shows the
// language's display name, as the status bar does, not its id.
func TestEmptySnippetListNamesTheLanguage(t *testing.T) {
	h, _ := snippetWindow(t, nil, nil)
	h.s.cur.doc.Lang = lang.Language{ID: "zz-id", Name: "Zed Language"}
	h.s.ed.SetCaret(h.s.ed.Buf.Len())
	h.s.runCommand(ide.CmdEditInsertSnippet)
	if !h.s.pal.open || len(h.s.pal.items) != 1 {
		t.Fatalf("palette open %v, rows %d", h.s.pal.open, len(h.s.pal.items))
	}
	if got := h.s.pal.items[0].title; !strings.Contains(got, "Zed Language") || strings.Contains(got, "zz-id") {
		t.Fatalf("empty list says %q", got)
	}
}

func TestBuiltinSnippetTitleFollowsLanguage(t *testing.T) {
	h, _ := snippetWindow(t, nil, nil)
	h.s.disp.Do(ide.CmdViewLanguagePl)
	h.frame()
	for _, it := range h.s.snippetItems(h.s.cur) {
		if it.Insert == "irq" && !strings.Contains(it.Detail, "przerwania") {
			t.Fatalf("detail %q", it.Detail)
		}
	}
}
