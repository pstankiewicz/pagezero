package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The UI must not show the English text of an error inside a translated
// sentence. Three kinds of site are caught, per line of code (not per file, so
// swapping a checked use for a new one in the same file is seen):
//
//   - err.Error() (any call of Error() with no arguments),
//   - fmt.Sprint/Sprintf/Sprintln with an error among the arguments,
//   - an entry of a message argument map ("Key": value) whose value is a bare
//     error-like name or field, or an fmt call, for an error-like key or an
//     error-like value (err, st.Err, e ...), whatever the key is called.
//
// rawErrorSites lists the sites that were checked: each shows the text of an
// external tool, of the operating system for a file the user wrote, a message
// key, or nothing at all. The key is "file: trimmed line". A new site must be
// checked the same way (translate it with a message key, as osErrText does)
// and then added here with the reason.
var rawErrorSites = map[string]rawSite{
	"explorer.go: args := map[string]any{\"Name\": label, \"Failed\": note.failed, \"First\": note.first, \"Err\": note.err, \"NoUndo\": note.noUndo}": {1, "note.err is made by fileErrText, which translates it"},
	"assist.go: b.WriteString(\"\\n\\n\" + s.tr.TF(\"assist_help_why\", map[string]any{\"Why\": why}))":                                                {1, "a reason made by the assistant tables"},
	"commands.go: l := err.Error()": {1, "the message of a project load error (Problems row), shown with its line and column"},
	"commands.go: return []problems.Problem{{File: project.FileName, Severity: toolchain.Error, Message: err.Error(), Tool: \"pagezero\"}}": {1, "the message of a project load error (Problems row), shown with its line and column"},
	"csupport.go: s.status = s.tr.TF(\"c_check_unavailable\", map[string]any{\"Err\": why})":                                                {1, "the string was made by a tool or a checker, not by the OS"},
	"debug_editor.go: t := strings.TrimPrefix(err.Error(), binmon.ErrCondition.Error()+\": \")":                                             {1, "checkText: the condition and log template checkers name the wrong character or field in English"},
	"dbgerr.go: return s.tr.TF(\"dbgerr_detail\", map[string]any{\"Detail\": ds.Err})":                                                      {1, "debugger texts, quoted in the tooltip of the translated sentence"},
	"dbgerr.go: return s.tr.TF(\"dbgerr_other\", map[string]any{\"Detail\": ds.Err})":                                                       {1, "debugger texts, quoted and capped inside a translated sentence"},
	"dbgerr.go: return s.tr.TF(\"dbgerr_detail\", map[string]any{\"Detail\": raw})":                                                         {1, "the tool's own text in the tooltip of a translated sentence (audit 48)"},
	"dbgerr.go: return s.tr.TF(\"toolerr_other\", map[string]any{\"Detail\": raw})":                                                         {1, "tool texts without a sentence, quoted and capped inside a translated sentence with a next step"},
	"dbgerr.go: return s.tr.TF(\"status_vice_start_exited\", map[string]any{\"Detail\": se.Detail}), true":                                  {1, "the last line VICE printed, cleaned and capped, inside a translated sentence (audit 52)"},
	"preloadmsg.go: return s.tr.TF(\"status_run_error\", map[string]any{\"Err\": m}), true":                                                 {1, "m is the translated preload message (preloadMessage)"},
	"palmodes.go: return s.tr.TF(\"cmd_disabled\", map[string]any{\"Title\": s.cmdTitle(c), \"Reason\": r})":                                {1, "r is a reason from cmdDisabledReason: always a translated message key, never an error text"},
	"palette.go: s.status = s.tr.TF(\"cmd_disabled\", map[string]any{\"Title\": it.title, \"Reason\": it.reason})":                          {1, "it.reason is set from cmdDisabledReason: a translated message key, never an error text"},
	"vice.go: return s.tr.TF(\"status_apply_failed\", map[string]any{\"Err\": detail})":                                                     {1, "detail is a translated sentence (viceErrText) or a MsgError translation (errText)"},
	"diagmsg.go: return err.Error()": {1, "the text of a build tool diagnostic"},
	"diskcmd.go: return err.Error()": {1, "the last resort of diskErr, after every known disk error has its own message"},
	"dock_history.go: pp.text(0, 0, r.Dx(), s.tr.TF(\"dbg_history_error\", map[string]any{\"Err\": msg}), tok().Error)": {1, "debugger texts"},
	"dock_variables.go: head(s.tr.TF(\"dbg_vars_section_error\", map[string]any{\"Name\": text, \"Err\": msg}))":        {1, "debugger texts"},
	"errtext.go: return err.Error()": {1, "osErrText: an error that is not about files keeps its own text"},
	"find.go: t := err.Error()":      {1, "the message of a bad search pattern"},
	"gitpanel.go: gp.state, gp.errText = gpsError, gitrepo.Clean(err.Error())":                                   {1, "the text of git itself, or of the system when git cannot start"},
	"gitpanel.go: return gitrepo.Clean(err.Error())":                                                             {1, "the text of git itself, or of the system when git cannot start"},
	"gitpanel.go: return s.tr.TF(\"git_err_auth\", map[string]any{\"Msg\": ge.Msg})":                             {1, "the text of git itself, or of the system when git cannot start"},
	"gitpanel.go: return s.tr.TF(\"git_err_apply\", map[string]any{\"Detail\": ge.Msg})":                         {1, "git's own text, quoted inside a translated sentence (audit 54)"},
	"gitpanel.go: return s.tr.TF(\"git_err_failed_detail\", map[string]any{\"Op\": ge.Op, \"Detail\": ge.Msg})":  {1, "git's or a hook's own text, quoted inside a translated sentence (audit 54)"},
	"gitpanel.go: return s.tr.TF(\"git_err_hostkey\", map[string]any{\"Msg\": ge.Msg})":                          {1, "the text of git itself, or of the system when git cannot start"},
	"measure.go: return s.tr.TF(\"status_measure_failed\", map[string]any{\"Name\": name, \"Err\": m.Err})":      {1, "the string was made by a tool or a checker, not by the OS"},
	"mega65_debug.go: case xmega65.ErrManyAddrs.Error():":                                                        {1, "keys of the translation table of the MEGA65 breakpoint refusals, never shown"},
	"mega65_debug.go: case xmega65.ErrNoConditions.Error():":                                                     {1, "keys of the translation table of the MEGA65 breakpoint refusals, never shown"},
	"mega65_debug.go: case xmega65.ErrNoLogpoints.Error():":                                                      {1, "keys of the translation table of the MEGA65 breakpoint refusals, never shown"},
	"mega65_debug.go: case xmega65.ErrOneBreakpoint.Error():":                                                    {1, "keys of the translation table of the MEGA65 breakpoint refusals, never shown"},
	"memdoc.go: d := map[string]any{\"Name\": name, \"Detail\": r.Detail}":                                       {1, "the text of the memory document parser"},
	"memmap.go: return err.Error()":                                                                              {1, "the text of the memory map parser"},
	"music.go: m.note = s.tr.TF(\"music_export_failed\", map[string]any{\"Err\": reason})":                       {1, "the reason is worded by exportReason, osErrText or a message key; only the tool output is quoted"},
	"music_sfx.go: return s.tr.TF(\"sfx_file_problem\", map[string]any{\"File\": sfxFileRel, \"Problem\": msg})": {1, "the text of the sound effect checker"},
	"preview.go: return err.Error()":                                                                             {1, "the text of the build tool"},
	"preview.go: return s.tr.TF(\"preview_error\", map[string]any{\"Err\": pvLine(p.cmpOut.Err.Error())}), errc": {1, "the text of the build tool"},
	"preview.go: return s.tr.TF(\"preview_error\", map[string]any{\"Err\": pvLine(p.out.Err.Error())}), errc":    {1, "the text of the build tool"},
	"prgproject.go: return err.Error()":                                                                          {1, "the text of the OS or of the build tool"},
	"scripts.go: msg = s.tr.TF(\"script_read_error\", map[string]any{\"Err\": e.Msg})":                           {1, "the message of a Lua script error"},
	"scripts.go: s.status = s.tr.TF(\"scripts_errors\", map[string]any{\"N\": nerr})":                            {1, "the message of a Lua script error"},
	"shell.go: s.status = s.tr.TF(\"error_open\", map[string]any{\"Name\": abs, \"Err\": text})":                 {1, "text is already a translated message"},
	"shell.go: s.status = s.tr.TF(\"keymap_warning\", map[string]any{\"Msg\": warn[0], \"N\": len(warn)})":       {1, "text is already a translated message"},
	"sid_hvsc.go: p.at(0, 0, 0, s.tr.TF(\"sid_hv_failed\", map[string]any{\"Err\": h.err}), tok().Error)":        {1, "the string was made by a tool or a checker, not by the OS"},
	"sid_panel.go: return strings.TrimPrefix(err.Error(), sentinel.Error()+\": \")":                              {1, "sentinel text of the SID loader, trimmed"},
	"ui.go: s.status = s.tr.TF(\"keymap_warning\", map[string]any{\"Msg\": warn[0], \"N\": len(warn)})":          {1, "the keymap warning, made by the keymap checker"},
	"vim.go: return s.tr.TF(\"vim_problem_toml\", map[string]any{\"Key\": p.Key, \"Msg\": what})":                {1, "the text of the vimrc parser, translated before"},
	"vim.go: return s.tr.TF(\"vim_problem_vimrc\", map[string]any{\"Line\": p.Line, \"Msg\": what})":             {1, "the text of the vimrc parser, translated before"},
	"xtools.go: d := map[string]any{\"Detail\": st.Detail, \"Marker\": t.Probe.Marker}":                          {1, "the program's own first line, quoted and capped"},
	"xtools.go: return s.tr.TF(\"dbgerr_detail\", map[string]any{\"Detail\": st.Detail})":                        {1, "the tooltip of the Problem line holds the raw text, capped"},
}

type rawSite struct {
	n   int
	why string
}

// rawErrorSiteKeys lists the flagged sites of src as "file: line".
func rawErrorSiteKeys(file, src string) []string {
	lines := strings.Split(src, "\n")
	flagged := map[int]bool{}
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "//") {
			continue
		}
		if strings.Contains(t, ".Error()") {
			flagged[i] = true
		}
		if j := strings.Index(t, "fmt.Sprint"); j >= 0 && hasErrWord(callArgs(t[j:])) {
			flagged[i] = true
		}
	}
	for _, at := range rawMapEntries(src) {
		line := strings.Count(src[:at], "\n")
		flagged[line] = true
	}
	var out []string
	for i := range flagged {
		out = append(out, file+": "+strings.TrimSpace(lines[i]))
	}
	sort.Strings(out)
	return out
}

// callArgs returns the text of the parentheses that follow the first "(" of s.
func callArgs(s string) string {
	i := strings.IndexByte(s, '(')
	if i < 0 {
		return ""
	}
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[i+1 : j]
			}
		}
	}
	return s[i+1:]
}

// hasErrWord reports whether s names an error value: err, e, or a field or
// variable ending in Err/err/Error.
func hasErrWord(s string) bool {
	for _, w := range splitWords(s) {
		if isErrName(w) {
			return true
		}
	}
	return false
}

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !(r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	})
}

func isErrName(w string) bool {
	l := strings.ToLower(w)
	return l == "err" || l == "error" || strings.HasSuffix(l, "err") || strings.HasSuffix(l, "error")
}

var errLikeKeys = map[string]bool{"err": true, "error": true, "reason": true, "msg": true, "message": true,
	"detail": true, "details": true, "why": true, "problem": true}

// rawMapEntries returns the offsets of the entries of map[string]any literals
// in src that pass a raw error-like value.
func rawMapEntries(src string) []int {
	var out []int
	const open = "map[string]any{"
	for i := 0; ; {
		j := strings.Index(src[i:], open)
		if j < 0 {
			return out
		}
		p := i + j + len(open)
		i = p
		for p < len(src) {
			for p < len(src) && strings.ContainsRune(" \t\r\n,", rune(src[p])) {
				p++
			}
			if p >= len(src) || src[p] != '"' {
				break
			}
			ke := strings.IndexByte(src[p+1:], '"')
			if ke < 0 {
				break
			}
			key := src[p+1 : p+1+ke]
			p += ke + 2
			if p >= len(src) || src[p] != ':' {
				break
			}
			p++
			start, depth := p, 0
			inStr := false
			for p < len(src) {
				c := src[p]
				if inStr {
					if c == '\\' {
						p++
					} else if c == '"' {
						inStr = false
					}
				} else if c == '"' {
					inStr = true
				} else if c == '(' || c == '[' || c == '{' {
					depth++
				} else if c == ')' || c == ']' {
					depth--
				} else if c == '}' {
					if depth == 0 {
						break
					}
					depth--
				} else if c == ',' && depth == 0 {
					break
				}
				p++
			}
			if rawEntry(key, strings.TrimSpace(src[start:p])) {
				out = append(out, start)
			}
		}
	}
}

// rawEntry tells whether the value of a message argument can be a raw error
// text.
func rawEntry(key, expr string) bool {
	if expr == "" || strings.Contains(expr, ".Error()") {
		return strings.Contains(expr, ".Error()")
	}
	if strings.HasPrefix(expr, "fmt.") {
		return errLikeKeys[strings.ToLower(key)] || hasErrWord(expr)
	}
	if strings.ContainsAny(expr, `("`) {
		return false // a call (s.osErrText, firstLine), a literal or a key
	}
	last := expr
	if k := strings.LastIndexByte(expr, '.'); k >= 0 {
		last = expr[k+1:]
	}
	return isErrName(last) || errLikeKeys[strings.ToLower(key)]
}

func TestNoNewRawErrorTextsInTheUI(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range rawErrorSiteKeys(f, string(b)) {
			got[k]++
		}
	}
	for k, n := range got {
		if rawErrorSites[k].n != n {
			t.Errorf("unchecked raw error site (%d, allowed %d): %s\n\tshow a translated message (s.osErrText, a message key), or check it and add it to rawErrorSites with the reason", n, rawErrorSites[k].n, k)
		}
	}
	for k := range rawErrorSites {
		if got[k] == 0 {
			t.Errorf("rawErrorSites has a stale entry (the code is gone or changed): %s", k)
		}
	}
}

func TestRawErrorScanner(t *testing.T) {
	cases := map[string]int{
		`m := map[string]any{"Err": err}`:                        1,
		`m := map[string]any{"Err": st.Err, "Name": n}`:          1,
		`m := map[string]any{"Name": n, "Err": fmt.Sprint(err)}`: 1,
		`m := map[string]any{"Reason": err}`:                     1,
		`m := map[string]any{"Detail": reason}`:                  1,
		`m := map[string]any{"Name": lastErr}`:                   1,
		`m := map[string]any{"Name": x.Err}`:                     1,
		`m := map[string]any{"Name": err.Error()}`:               1,
		`x := fmt.Sprintf("%v", err)`:                            1,
		`x := fmt.Sprint(s.lastErr)`:                             1,
		`x := err.Error()`:                                       1,
		`x := fmt.Sprintf("%d", n)`:                              0,
		`m := map[string]any{"Name": n, "Count": len(xs)}`:       0,
		`m := map[string]any{"Err": s.osErrText(err)}`:           0,
		`m := map[string]any{"Err": s.tr.T("k")}`:                0,
		`m := map[string]any{"Err": firstLine(err)}`:             0,
		`m := map[string]any{"Err": "literal, with comma"}`:      0,
		"m := map[string]any{\n\t\"A\": 1,\n\t\"Err\": err,\n}":  1,
		`// x := err.Error()`:                                    0,
	}
	for src, want := range cases {
		if got := len(rawErrorSiteKeys("f.go", src)); got != want {
			t.Errorf("%s: %d, want %d", src, got, want)
		}
	}
}
