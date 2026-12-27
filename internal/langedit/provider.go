// Package langedit gives the editor the language features of the C64 Studio
// plugin: hover, completion, go to definition and references for BASIC V2,
// structured BASIC and 6502 assembly. It has no UI code; the window asks a
// Provider and shows what it answers.
//
// A Provider is made for one document and keeps what it worked out for the
// last version of the text, so a hover costs one analysis per edit at most.
// Every provider reads only the line at the caret on the calling goroutine,
// except for the whole-file analysis it caches; a file over MaxLiveChars is
// not analysed at all, and a line over MaxLineChars is never read.
//
// The interface is small on purpose: the language server of C (internal/lsp)
// is another implementation of the same questions and can be put behind it.
package langedit

import (
	"pagezero/internal/i18n"
	"pagezero/internal/machine"
)

const (
	// MaxLiveChars is the largest document the providers analyse.
	MaxLiveChars = 400_000
	// MaxLineChars is the longest line they read.
	MaxLineChars = 4000
)

// Text is the document a Provider reads. *buffer.Buffer is one.
type Text interface {
	Len() int
	Lines() int
	LineOf(offset int) (line, col int)
	LineStart(line int) int
	// Slice appends the bytes in [start, end).
	Slice(start, end int, dst []byte) []byte
	// Line appends the bytes of a 0-based line, without its line break.
	Line(line int, dst []byte) []byte
	// Bytes returns a copy of the whole text.
	Bytes() []byte
	// Version changes with every edit.
	Version() uint64
}

// Hover is the help to show over the bytes [Start, End) of the text.
// Markdown is a small subset: **bold**, `code`, blank line separated
// paragraphs and | tables |; use Lines to show it.
type Hover struct {
	Start, End int
	Markdown   string
}

// Item is a candidate of the completion popup.
type Item struct {
	Label  string
	Detail string
	Insert string // put in place of the word before the caret
}

// Completion is a list of candidates for the word [Anchor, caret).
type Completion struct {
	Anchor int
	Items  []Item
	// Keep lists the characters, besides letters and digits, that may be part
	// of the word being completed ("!.@" in assembly).
	Keep string
}

// Location is a place in the document, 0-based.
type Location struct{ Line, Col int }

// Ref is one use of a name.
type Ref struct {
	Line, Col int
	Text      string // the source line, trimmed
}

// Reason says why a provider gave no answer. The window turns it into a
// message.
type Reason string

// Reasons.
const (
	ReasonNone     Reason = ""
	ReasonTooBig   Reason = "too-big"   // over MaxLiveChars
	ReasonLongLine Reason = "long-line" // the caret's line is over MaxLineChars
	ReasonNoTarget Reason = "no-target" // nothing to look up at the caret
	ReasonNoUses   Reason = "no-uses"   // the name is not used
	ReasonOff      Reason = "off"       // the file is not this language's (a GNU .s file)
)

// Provider answers the editor's language questions for one document. All
// offsets are byte offsets into the text.
type Provider interface {
	// Hover describes what is under offset.
	Hover(t Text, offset int) (Hover, bool)
	// Complete lists candidates for the word that ends at offset.
	Complete(t Text, offset int) (Completion, bool)
	// Definition finds where the name at offset is defined.
	Definition(t Text, offset int) (Location, Reason)
	// References lists the uses of the line number, label or name at offset;
	// what names it ("line 10", "main").
	References(t Text, offset int) (refs []Ref, what string, why Reason)
}

// Env is what a Provider needs from the window.
type Env struct {
	// Suffix is the file extension in lower case (".s"), for assembly.
	Suffix string
	// Assembler is the project's assembler setting ("auto", "ca65", ...).
	Assembler func() string
	// CFolder says the folder of the file has C sources.
	CFolder func() bool
	// Labels names the assembly labels at an address (from the last build),
	// for the hover of a SYS address.
	Labels func(addr int) []string
	// Extra lists the symbols of the rest of the project (the files this one
	// includes, the other files of its program) for completion; it may be nil
	// or give nothing while the project index is being built.
	Extra func() []Item
	// Lang is the language of the window ("en" or "pl"); nil gives English.
	Lang func() string
	// Tr translates a message with {{.Name}} placeholders; nil gives English.
	Tr func(id string, data map[string]any) string
	// Machine is the project's machine: its memory map names the addresses
	// of a hover and its I/O registers are completed by name. nil gives the
	// default machine.
	Machine func() machine.Profile
	// Defines are the numeric defines of the default profile, as the build
	// uses them (structured BASIC makes consts of them); nil gives none.
	Defines func() map[string]int64
}

// defines are the defines of the default profile.
func (e Env) defines() map[string]int64 {
	if e.Defines != nil {
		return e.Defines()
	}
	return nil
}

// machine is the project's machine profile.
func (e Env) machine() machine.Profile {
	if e.Machine != nil {
		return e.Machine()
	}
	return machine.Default()
}

// For returns the provider of a language ("basic", "sbasic", "asm"), or nil
// when the language has none.
func For(lang string, env Env) Provider {
	switch lang {
	case "basic":
		return newBasic(env, false)
	case "sbasic":
		return newBasic(env, true)
	case "asm":
		return newAsm(env)
	case "forth":
		return newForth(env)
	case "logo":
		return newLogo(env)
	case "comal":
		return newComal(env)
	case "pascal":
		return newPascal(env)
	case "rascal":
		return newRascal(env)
	}
	return nil
}

var english *i18n.Localizer

// TF translates a message through Env.Tr, or into English.
func (e Env) TF(id string, data map[string]any) string {
	if e.Tr != nil {
		return e.Tr(id, data)
	}
	if english == nil {
		l, err := i18n.New("en")
		if err != nil {
			return id
		}
		english = l
	}
	return english.TF(id, data)
}

// appendExtra adds the project's symbols (Env.Extra) that the file does not
// define itself (own).
func appendExtra(items []Item, env Env, own map[string]bool) []Item {
	if env.Extra == nil {
		return items
	}
	for _, it := range env.Extra() {
		if !own[it.Label] {
			items = append(items, it)
		}
	}
	return items
}

// lineAt reads the line that holds offset: its bytes (a trailing \r cut), its
// 0-based number, the column of offset and the offset of its start. ok is
// false for a line over MaxLineChars.
func lineAt(t Text, offset int) (text []byte, line, col, start int, ok bool) {
	line, col = t.LineOf(offset)
	start = t.LineStart(line)
	text = t.Line(line, nil)
	if len(text) > MaxLineChars {
		return nil, line, col, start, false
	}
	if n := len(text); n > 0 && text[n-1] == '\r' {
		text = text[:n-1]
	}
	return text, line, col, start, true
}

// lineText returns a source line trimmed and cut for a list.
func lineText(t Text, line int) string {
	b := t.Line(line, nil)
	if len(b) > 120+MaxLineChars {
		b = b[:120+MaxLineChars]
	}
	s := trimSpace(string(b))
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}

// lang is the language of the reference pages.
func (e Env) lang() string {
	if e.Lang != nil {
		return e.Lang()
	}
	return "en"
}
