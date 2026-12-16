// Package macro holds keyboard macros: what a step is, how steps are written
// to and read from the user's macros.toml, and the limits that keep a bad
// file harmless. It has no UI code.
//
// A macro is a list of editor steps: keys, typed text, pasted text, a snippet
// or a completion that was inserted, and a few editor commands by id. A step
// never names a program or a script: the commands allowed in a file are the
// editor commands of Commands, and nothing else loads.
//
//	[[macro]]
//	name = "Comment the line"
//
//	[[macro.step]]
//	kind = "key"
//	key = "Home"
//
//	[[macro.step]]
//	kind = "text"
//	text = "; "
package macro

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"

	"github.com/BurntSushi/toml"
)

// Limits. A file, a macro or a step over them is refused with a message.
const (
	MaxFile  = 1 << 20 // bytes of macros.toml
	MaxMacro = 200     // saved macros
	MaxSteps = 5000    // steps of one macro (a recording stops there)
	MaxText  = 64 << 10
	MaxName  = 80  // bytes of a macro's name
	MaxKey   = 64  // bytes of a key's text
	MaxOpts  = 32  // bytes of the options of a find step
	MaxBack  = 256 // bytes a completion or snippet step replaces before the cursor
)

// FileName is the user's file of saved macros, next to settings.toml.
const FileName = "macros.toml"

// Kinds of steps.
const (
	KindKey     = "key"     // a key the editor handles (Key)
	KindText    = "text"    // typed text or an IME commit (Text)
	KindPaste   = "paste"   // text from the clipboard (Text)
	KindInsert  = "insert"  // a completion: Text replaces Back bytes before the cursor
	KindSnippet = "snippet" // a snippet: Text is its body, Back as for KindInsert
	KindCmd     = "cmd"     // an editor command (Cmd, and for find Text and Opts)
	// KindSkip is not a step of a macro: it tells the recorder that
	// something was not recorded (Text says what). It never reaches a file.
	KindSkip = "skip"
)

// Step is one recorded action.
type Step struct {
	Kind string
	Key  string // KindKey: "Shift+Mod+Left", see FormatKey
	Text string
	Back int
	Cmd  string // KindCmd: the command's ID
	Opts string // KindCmd find: "case", "word", "regex" joined with commas
}

// Macro is a named list of steps.
type Macro struct {
	Name  string
	Steps []Step
}

// Commands are the editor commands a step may name, by ID. They act on the
// text and the cursors of the shown editor only.
var Commands = map[string]bool{
	"edit.cut": true, "edit.copy": true, "edit.selectAll": true,
	"edit.addNextOccurrence": true, "edit.selectAllOccurrences": true,
	"edit.addCaretAbove": true, "edit.addCaretBelow": true, "edit.collapseCarets": true,
	"edit.findNext": true, "edit.findPrev": true, "edit.findSelectAll": true,
	"view.fold": true, "view.unfold": true, "view.foldAll": true, "view.unfoldAll": true, "view.foldComments": true,
	"edit.toggleBookmark": true,
}

// FindCommand tells the commands that carry the search text of a step.
func FindCommand(c string) bool {
	return c == "edit.findNext" || c == "edit.findPrev" || c == "edit.findSelectAll"
}

// ---- keys ----

var keyLabel = map[key.Name]string{
	key.NameReturn: "Enter", key.NameEnter: "Enter", key.NameTab: "Tab", key.NameEscape: "Esc",
	key.NameSpace: "Space", key.NameUpArrow: "Up", key.NameDownArrow: "Down", key.NameLeftArrow: "Left",
	key.NameRightArrow: "Right", key.NameHome: "Home", key.NameEnd: "End", key.NamePageUp: "PageUp",
	key.NamePageDown: "PageDown", key.NameDeleteForward: "Delete", key.NameDeleteBackward: "Backspace",
}

var keyByLabel = func() map[string]key.Name {
	m := map[string]key.Name{}
	for n, l := range keyLabel {
		if n != key.NameEnter {
			m[strings.ToLower(l)] = n
		}
	}
	return m
}()

// FormatKey writes a key as a step keeps it: modifiers first ("Mod" is the
// platform's shortcut key, so a macro works on every system), then the key.
// mac says whether the shortcut key is Cmd.
func FormatKey(name key.Name, mods key.Modifiers, mac bool) string {
	var b strings.Builder
	short := key.ModCtrl
	if mac {
		short = key.ModCommand
	}
	if mods&short != 0 {
		b.WriteString("Mod+")
		mods &^= short
	}
	if mods&key.ModCtrl != 0 {
		b.WriteString("Ctrl+")
	}
	if mods&key.ModAlt != 0 {
		b.WriteString("Alt+")
	}
	if mods&key.ModShift != 0 {
		b.WriteString("Shift+")
	}
	if mods&key.ModSuper != 0 {
		b.WriteString("Super+")
	}
	if mods&key.ModCommand != 0 {
		b.WriteString("Cmd+")
	}
	if l, ok := keyLabel[name]; ok {
		b.WriteString(l)
	} else if name == "+" {
		b.WriteString("Plus")
	} else {
		b.WriteString(string(name))
	}
	return b.String()
}

// ParseKey reads what FormatKey wrote. Mod is the shortcut key of this
// system.
func ParseKey(s string) (key.Name, key.Modifiers, error) {
	if s == "" || len(s) > MaxKey {
		return "", 0, errors.New("no key")
	}
	parts := strings.Split(s, "+")
	var mods key.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(p) {
		case "mod":
			mods |= key.ModShortcut
		case "ctrl":
			mods |= key.ModCtrl
		case "alt":
			mods |= key.ModAlt
		case "shift":
			mods |= key.ModShift
		case "super":
			mods |= key.ModSuper
		case "cmd":
			mods |= key.ModCommand
		default:
			return "", 0, fmt.Errorf("unknown modifier %q", p)
		}
	}
	last := parts[len(parts)-1]
	switch {
	case last == "":
		return "", 0, errors.New("no key")
	case strings.EqualFold(last, "plus"):
		return "+", mods, nil
	}
	if n, ok := keyByLabel[strings.ToLower(last)]; ok {
		return n, mods, nil
	}
	if len(last) > 1 && (last[0] == 'F' || last[0] == 'f') {
		if n, err := strconv.Atoi(last[1:]); err == nil && n >= 1 && n <= 12 {
			return key.Name("F" + strconv.Itoa(n)), mods, nil
		}
	}
	if r := []rune(last); len(r) == 1 {
		return key.Name(strings.ToUpper(last)), mods, nil
	}
	return "", 0, fmt.Errorf("unknown key %q", last)
}

// ---- checking ----

// ErrStep says why a step cannot be used; Key is the message ID of the UI.
type ErrStep struct {
	Key string
	Arg string
	Msg string
}

func (e *ErrStep) Error() string { return e.Msg }

// Check tells whether a step may be kept and replayed.
func (s Step) Check() error {
	bad := func(k, arg, msg string) error { return &ErrStep{Key: k, Arg: arg, Msg: msg} }
	if len(s.Text) > MaxText {
		return bad("macro_step_long", "", "text too long")
	}
	switch s.Kind {
	case KindKey:
		if _, _, err := ParseKey(s.Key); err != nil {
			return bad("macro_step_key", clip(s.Key, 30), err.Error())
		}
	case KindText, KindPaste:
		if s.Text == "" {
			return bad("macro_step_empty", s.Kind, "no text")
		}
	case KindInsert, KindSnippet:
		if s.Text == "" || s.Back < 0 || s.Back > MaxBack {
			return bad("macro_step_empty", s.Kind, "no text or a bad length")
		}
	case KindCmd:
		if !Commands[s.Cmd] {
			return bad("macro_step_cmd", clip(s.Cmd, 40), "not an editor command")
		}
		if len(s.Opts) > MaxOpts {
			return bad("macro_step_long", "", "options too long")
		}
	default:
		return bad("macro_step_kind", clip(s.Kind, 20), "unknown kind")
	}
	return nil
}

// Opts are the options of a find step.
func Opts(caseS, word, regex bool) string {
	var o []string
	if caseS {
		o = append(o, "case")
	}
	if word {
		o = append(o, "word")
	}
	if regex {
		o = append(o, "regex")
	}
	return strings.Join(o, ",")
}

// ParseOpts reads what Opts wrote.
func ParseOpts(s string) (caseS, word, regex bool) {
	for _, o := range strings.Split(s, ",") {
		switch strings.TrimSpace(o) {
		case "case":
			caseS = true
		case "word":
			word = true
		case "regex":
			regex = true
		}
	}
	return
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xc0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}

// ---- the file ----

// Issue is a mistake in the file. Key is the message ID and Arg its value
// (the UI translates; Msg is the English text).
type Issue struct {
	Line int
	Key  string
	Arg  string
	Msg  string
}

type fileStep struct {
	Kind string `toml:"kind"`
	Key  string `toml:"key,omitempty"`
	Text string `toml:"text,omitempty"`
	Back int    `toml:"back,omitempty"`
	Cmd  string `toml:"cmd,omitempty"`
	Opts string `toml:"opts,omitempty"`
}

type fileMacro struct {
	Name string     `toml:"name"`
	Step []fileStep `toml:"step"`
}

type fileDoc struct {
	Macro []fileMacro `toml:"macro"`
}

// header is the comment that starts a file PageZero writes.
const header = `# Keyboard macros of PageZero. Edit > Macros records, plays and saves them.
# A macro is a list of editor steps: key, text, paste, insert, snippet and cmd
# (an editor command such as edit.findNext). Steps never run programs. Mod is
# Cmd on macOS and Ctrl elsewhere. A step or macro with a mistake is left out
# and shown in the Problems panel.

`

// Encode writes macros as the text of macros.toml.
func Encode(ms []Macro) ([]byte, error) {
	var doc fileDoc
	for _, m := range ms {
		fm := fileMacro{Name: m.Name}
		for _, s := range m.Steps {
			fm.Step = append(fm.Step, fileStep{Kind: s.Kind, Key: s.Key, Text: s.Text, Back: s.Back, Cmd: s.Cmd, Opts: s.Opts})
		}
		doc.Macro = append(doc.Macro, fm)
	}
	var buf bytes.Buffer
	buf.WriteString(header)
	if len(doc.Macro) > 0 {
		if err := toml.NewEncoder(&buf).Encode(doc); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// Parse reads macros.toml. A macro or a step with a mistake is left out (a
// macro with a bad step is left out whole, so it never plays half) and
// described in the issues; the other macros still load.
func Parse(data []byte) ([]Macro, []Issue) {
	issue := func(line int, key, arg, msg string) Issue {
		return Issue{Line: max(line, 1), Key: key, Arg: arg, Msg: msg}
	}
	if len(data) > MaxFile {
		return nil, []Issue{issue(1, "macro_too_big", "", "the file is too big")}
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var doc fileDoc
	if _, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		line := 1
		var pe toml.ParseError
		msg := err.Error()
		if errors.As(err, &pe) {
			line, msg = pe.Position.Line, pe.Message
		}
		return nil, []Issue{issue(line, "macro_toml", clip(msg, 100), err.Error())}
	}
	if len(doc.Macro) > MaxMacro {
		return nil, []Issue{issue(1, "macro_too_many", strconv.Itoa(MaxMacro), "too many macros")}
	}
	heads := headerLines(data)
	var out []Macro
	var issues []Issue
	seen := map[string]bool{}
	for i, fm := range doc.Macro {
		line := 1
		if i < len(heads) {
			line = heads[i]
		}
		name := strings.TrimSpace(fm.Name)
		switch {
		case name == "" || len(name) > MaxName || strings.ContainsAny(name, "\r\n"):
			issues = append(issues, issue(line, "macro_bad_name", clip(name, 40), "a name is one line of at most 80 bytes"))
			continue
		case seen[strings.ToLower(name)]:
			issues = append(issues, issue(line, "macro_dup_name", clip(name, 40), "two macros have this name"))
			continue
		case len(fm.Step) == 0:
			issues = append(issues, issue(line, "macro_no_steps", clip(name, 40), "no steps"))
			continue
		case len(fm.Step) > MaxSteps:
			issues = append(issues, issue(line, "macro_many_steps", clip(name, 40)+"\x1f"+strconv.Itoa(MaxSteps), "too many steps"))
			continue
		}
		m := Macro{Name: name}
		ok := true
		for j, fs := range fm.Step {
			st := Step{Kind: fs.Kind, Key: fs.Key, Text: fs.Text, Back: fs.Back, Cmd: fs.Cmd, Opts: fs.Opts}
			if err := st.Check(); err != nil {
				var es *ErrStep
				if errors.As(err, &es) {
					issues = append(issues, issue(line, es.Key, clip(name, 40)+"\x1f"+strconv.Itoa(j+1)+"\x1f"+es.Arg, es.Msg))
				}
				ok = false
				break
			}
			m.Steps = append(m.Steps, st)
		}
		if !ok {
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, m)
	}
	return out, issues
}

// headerLines finds the 1-based lines of the [[macro]] headers, in order.
func headerLines(data []byte) []int {
	var out []int
	line := 1
	for len(data) > 0 {
		var l []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			l, data = data[:i], data[i+1:]
		} else {
			l, data = data, nil
		}
		l = bytes.TrimSpace(l)
		if rest, ok := bytes.CutPrefix(l, []byte("[[macro]]")); ok {
			rest = bytes.TrimSpace(rest)
			if len(rest) == 0 || rest[0] == '#' {
				out = append(out, line)
			}
		}
		line++
	}
	return out
}

// Find returns the index of the macro with a name (case does not matter),
// or -1.
func Find(ms []Macro, name string) int {
	return slices.IndexFunc(ms, func(m Macro) bool { return strings.EqualFold(m.Name, name) })
}
