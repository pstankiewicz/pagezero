package ui

import (
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/snippet"
	"pagezero/internal/toolchain"
)

// Snippets (package snippet): TOML files in the snippets folder of the user's
// config folder and of the project's .pagezero folder. They hold text, never
// commands, so a project needs no trust for them. The files are read on a
// goroutine; the editor lists the snippets in its completion popup and the
// command "Insert Snippet" lists them in the palette.

const (
	snippetTool = "snippets"
	// userSnipPrefix starts the file name of a problem in the user's folder.
	userSnipPrefix = "user snippets/"
	projSnipDir    = ".pagezero/" + snippet.DirName
)

type snipState struct {
	started bool
	root    string
	set     *snippet.Set
	probs   []problems.Problem
	ch      chan snipLoad
}

type snipLoad struct {
	user, proj snippet.Files
	issues     []snippet.Issue
}

// userSnippetDir is the user's snippets folder, or "".
func (s *state) userSnippetDir() string {
	if s.cfg == nil || s.cfg.Dir == "" {
		return ""
	}
	return filepath.Join(s.cfg.Dir, snippet.DirName)
}

// snippetSet returns the snippets known now (the built-in ones before the
// first load is done).
func (s *state) snippetSet() *snippet.Set {
	if s.snip.set == nil {
		s.snip.set = &snippet.Set{Builtin: snippet.BuiltinFiles()}
	}
	return s.snip.set
}

// snipPoll starts the first load once the workspace is known, loads again
// when the project changes, and takes in a finished load.
func (s *state) snipPoll() {
	sn := &s.snip
	if s.wsLoaded && (!sn.started || sn.root != s.scriptRoot()) {
		sn.started = true
		s.snippetsReload()
	}
	if sn.ch == nil {
		return
	}
	select {
	case r := <-sn.ch:
		sn.ch = nil
		set := s.snippetSet()
		set.User, set.Project = r.user, r.proj
		sn.probs = sn.probs[:0]
		for _, is := range r.issues {
			sev := toolchain.Error
			if is.Key == "snip_unknown_key" {
				sev = toolchain.Warning
			}
			sn.probs = append(sn.probs, problems.Problem{File: is.File, Line: is.Line, Col: is.Col, Severity: sev,
				Key: is.Key, Arg: is.Arg, Message: is.Msg, Tool: snippetTool})
		}
		s.lspRefreshDiags()
	default:
	}
}

// snippetsReload reads the snippet files again.
func (s *state) snippetsReload() {
	sn := &s.snip
	root := s.scriptRoot()
	sn.root = root
	userDir := s.userSnippetDir()
	ch := make(chan snipLoad, 1)
	sn.ch = ch
	wake := s.wake
	// A load that finds no files, where none were known, changes nothing the
	// window shows: it asks for no frame. The next frame, whatever its cause,
	// takes the result in.
	had := len(sn.probs) > 0 || (sn.set != nil && (len(sn.set.User) > 0 || len(sn.set.Project) > 0))
	go func() {
		var r snipLoad
		defer func() {
			_ = recover() // a bug here must not take the IDE down
			ch <- r
			if wake != nil && (had || len(r.user) > 0 || len(r.proj) > 0 || len(r.issues) > 0) {
				wake()
			}
		}()
		var is1, is2 []snippet.Issue
		r.user, is1 = snippet.ReadDir(userDir, snippet.User, "", func(b string) string { return userSnipPrefix + b })
		if root != "" {
			r.proj, is2 = snippet.ReadDir(filepath.Join(root, filepath.FromSlash(projSnipDir)), snippet.Project, root,
				func(b string) string { return projSnipDir + "/" + b })
		}
		r.issues = append(is1, is2...)
	}()
}

// snippetSaved loads the snippets again after a snippet file was saved.
func (s *state) snippetSaved(od *openDoc) {
	if od == nil || od.doc.Path == "" || !strings.EqualFold(filepath.Ext(od.doc.Path), ".toml") {
		return
	}
	dir := filepath.Dir(od.doc.Path)
	if u := s.userSnippetDir(); u != "" && sameFile(dir, u) {
		s.snippetsReload()
		return
	}
	if root := s.scriptRoot(); root != "" && sameFile(dir, filepath.Join(root, filepath.FromSlash(projSnipDir))) {
		s.snippetsReload()
	}
}

// snippetProblemPath is the file of a problem in the user's snippets folder.
func (s *state) snippetProblemPath(p problems.Problem) (string, bool) {
	base, ok := strings.CutPrefix(p.File, userSnipPrefix)
	dir := s.userSnippetDir()
	if p.Tool != snippetTool || !ok || base == "" || dir == "" || strings.ContainsAny(base, `/\:`) {
		return "", false
	}
	return filepath.Join(dir, base), true
}

// snippetMessage translates a problem of a snippet file. Each ID is written
// out so the locale check can see it is used.
func (s *state) snippetMessage(d problems.Problem) (string, bool) {
	if d.Tool != snippetTool {
		return "", false
	}
	data := map[string]any{"Value": d.Arg, "Arg1": "", "Arg2": "", "Arg3": ""}
	for i, a := range d.ArgList() {
		if i < 3 {
			data["Arg"+string(rune('1'+i))] = a
		}
	}
	switch d.Key {
	case "snip_toml":
		return s.tr.TF("snip_toml", data), true
	case "snip_too_big":
		return s.tr.TF("snip_too_big", data), true
	case "snip_too_many":
		return s.tr.TF("snip_too_many", data), true
	case "snip_too_many_files":
		return s.tr.TF("snip_too_many_files", data), true
	case "snip_read":
		return s.tr.TF("snip_read", data), true
	case "snip_unknown_key":
		return s.tr.TF("snip_unknown_key", data), true
	case "snip_not_text":
		return s.tr.TF("snip_not_text", data), true
	case "snip_body_type":
		return s.tr.TF("snip_body_type", data), true
	case "snip_no_body":
		return s.tr.TF("snip_no_body", data), true
	case "snip_no_prefix":
		return s.tr.TF("snip_no_prefix", data), true
	case "snip_bad_prefix":
		return s.tr.TF("snip_bad_prefix", data), true
	case "snip_long_name":
		return s.tr.TF("snip_long_name", data), true
	case "snip_body_too_long":
		return s.tr.TF("snip_body_too_long", data), true
	case "snip_body_number":
		return s.tr.TF("snip_body_number", data), true
	case "snip_body_many":
		return s.tr.TF("snip_body_many", data), true
	case "snip_body_expect_number":
		return s.tr.TF("snip_body_expect_number", data), true
	case "snip_body_missing_brace":
		return s.tr.TF("snip_body_missing_brace", data), true
	case "snip_body_missing_choice_end":
		return s.tr.TF("snip_body_missing_choice_end", data), true
	case "snip_body_nested":
		return s.tr.TF("snip_body_nested", data), true
	case "snip_body_choice_end":
		return s.tr.TF("snip_body_choice_end", data), true
	case "snip_body_after_number":
		return s.tr.TF("snip_body_after_number", data), true
	}
	return "", false
}

// snippetItems gives the completion popup of a document the snippets of its
// language.
func (s *state) snippetItems(od *openDoc) []view.CompletionItem {
	var out []view.CompletionItem
	for _, sn := range s.snippetSet().For(od.doc.Lang.ID) {
		out = append(out, view.CompletionItem{
			Label:   sn.Prefix,
			Detail:  s.snippetDetail(sn),
			Insert:  sn.Prefix,
			Snippet: sn.Tpl,
			Kind:    view.KindSnippet,
		})
	}
	return out
}

// snippetName is the title of a snippet; the built-in ones have a title per
// language (builtinSnippetKeys), the others keep the name written in the file.
func (s *state) snippetName(sn snippet.Snippet) string {
	if sn.Source != snippet.Builtin {
		return sn.Name
	}
	key, ok := builtinSnippetKeys[sn.Prefix]
	if !ok {
		return sn.Name
	}
	return s.tr.T(key)
}

// builtinSnippetKeys are the message ids of the built-in snippet titles.
var builtinSnippetKeys = map[string]string{
	"loop": "snip_b_loop",
	"irq":  "snip_b_irq",
	"for":  "snip_b_for",
}

func (s *state) snippetDetail(sn snippet.Snippet) string {
	return s.tr.TF("snip_detail", map[string]any{"Name": s.snippetName(sn), "Preview": sn.Tpl.Preview(60)})
}

// snippetComplete opens the popup with the snippets alone when no provider
// had anything to show.
func (s *state) snippetComplete(od *openDoc, ed *view.Editor, auto bool) {
	if ed.CompletionOpen() {
		return
	}
	items := s.snippetItems(od)
	if len(items) == 0 {
		return
	}
	caret := ed.CaretOffset()
	ed.ShowCompletion(items, ed.WordStart(caret))
	if !ed.CompletionOpen() && !auto {
		s.status = s.tr.T("lsp_no_completions")
	}
}

// insertSnippetList is the command "Insert Snippet": the snippets of the
// language in the palette's list.
func (s *state) insertSnippetList() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	od, ed := t.od, t.ed
	var items []palItem
	for _, sn := range s.snippetSet().For(od.doc.Lang.ID) {
		items = append(items, palItem{
			title:   sn.Prefix + "  " + s.snippetDetail(sn),
			cat:     snippetSource(s, sn),
			enabled: true,
			run: func() {
				if ed.InsertSnippet(sn.Tpl) {
					s.focus = true
				}
			},
		})
	}
	if len(items) == 0 {
		// An empty list says how to fill it and offers the command.
		name := od.doc.Lang.Name
		if name == "" {
			name = s.tr.T("lang_plain_text")
		}
		items = []palItem{{title: s.tr.TF("snip_list_empty", map[string]any{"Lang": name}), enabled: true, run: s.openSnippets}}
	}
	s.openRefs(s.tr.T("snip_list_hint"), items)
}

func snippetSource(s *state, sn snippet.Snippet) string {
	switch sn.Source {
	case snippet.Project:
		return s.tr.T("snip_src_project")
	case snippet.User:
		return s.tr.T("snip_src_user")
	}
	return s.tr.T("snip_src_builtin")
}

// snippetTemplate is the start of a new snippet file.
const snippetTemplate = `# PageZero snippets for this language. Type the prefix, then Tab or Enter in
# the completion list, or run Edit > Insert Snippet. Save the file to load it.
#
# Body: $1 ${1:default} ${1|a,b,c|} are tab stops (Tab moves on; the same
# number is edited together); $0 is where the caret ends. A bare $1 is a tab
# stop only with one digit and no hex digit after it, so $0400, $20 and $d020
# are plain text; write ${10} for stops of 10 and more.
#
# [[snippet]]
# prefix = "fill"
# name = "Fill the screen"
# description = "Writes a value to the first 256 bytes of screen memory"
# body = """
# ldx #0
# lda #${1:32}
# ${2:fill}
#     sta $0400,x
#     inx
#     bne ${2:fill}
# $0"""
`

// openSnippets opens the user's snippet file of the language of the shown
// file; a missing file is made with a commented example.
func (s *state) openSnippets() {
	t := s.fgroup().cur()
	dir := s.userSnippetDir()
	if t == nil || t.od == nil || dir == "" {
		return
	}
	name := t.od.doc.Lang.ID
	if name == "" || strings.ContainsAny(name, `/\:.`) {
		name = snippet.AllName
	}
	path := filepath.Join(dir, name+".toml")
	if _, err := os.Stat(path); err != nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": dir, "Err": s.osErrText(err)})
			return
		}
		if err := writeExcl(path, []byte(snippetTemplate)); err != nil && !os.IsExist(err) {
			s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(path), "Err": s.osErrText(err)})
			return
		}
		s.status = s.tr.TF("snip_new_made", map[string]any{"Name": filepath.Base(path)})
	}
	s.openPath(path)
}

func (s *state) registerSnippetCommands() {
	s.disp.On(ide.CmdEditInsertSnippet, s.insertSnippetList)
	s.disp.On(ide.CmdEditOpenSnippets, s.openSnippets)
}
