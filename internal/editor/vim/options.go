package vim

import (
	"strconv"
	"strings"
)

// Options are the Vim options the mode knows. Every Machine of a window
// shares them (see Shared).
type Options struct {
	IgnoreCase     bool
	SmartCase      bool
	WrapScan       bool
	IncSearch      bool
	HLSearch       bool
	ShiftWidth     int
	TabStop        int
	SoftTabStop    int
	ExpandTab      bool
	ShiftRound     bool
	AutoIndent     bool
	Number         bool
	RelativeNumber bool
	JoinSpaces     bool
	// TextWidth is 'textwidth': where gq and gw break lines (0 is 79).
	TextWidth   int
	GDefault    bool
	TildeOp     bool
	StartOfLine bool
	Timeout     bool
	TimeoutLen  int // milliseconds
	// Clipboard is "", "unnamed" or "unnamedplus": the unnamed register is
	// the system clipboard as well.
	Clipboard string
	// IsKeyword is the 'iskeyword' option as typed; keyword is its table.
	IsKeyword string
	keyword   [256]bool
	// GfxHJKL moves with h, j, k and l in the graphics editors and the memory
	// view (PageZero's own option).
	GfxHJKL bool
	// Leader is the key that "<Leader>" stands for.
	Leader string
}

// DefaultOptions returns Vim's defaults, with the few that modern setups
// change anyway (incsearch, hlsearch, autoindent) turned on, as Neovim does.
func DefaultOptions() Options {
	o := Options{
		WrapScan: true, IncSearch: true, HLSearch: true,
		ShiftWidth: 8, TabStop: 8, AutoIndent: true, Number: true,
		StartOfLine: true, Timeout: true, TimeoutLen: 1000,
		IsKeyword: "@,48-57,_,192-255", GfxHJKL: true, Leader: `\`,
	}
	o.keyword = parseIsKeyword(o.IsKeyword)
	return o
}

// SW returns the effective 'shiftwidth' (the tab stop when it is 0).
func (o *Options) SW() int {
	if o.ShiftWidth > 0 {
		return o.ShiftWidth
	}
	return max(o.TabStop, 1)
}

// isKeyword reports whether a byte is a keyword character. Bytes of
// multi-byte characters count as keyword characters, as in Vim.
func (o *Options) isKeyword(c byte) bool { return o.keyword[c] }

// parseIsKeyword reads an 'iskeyword' value: comma-separated characters,
// decimal codes, ranges "a-b" and "@" for the letters; "^x" excludes.
func parseIsKeyword(s string) [256]bool {
	var t [256]bool
	for i := 0x80; i < 256; i++ {
		t[i] = true // UTF-8 continuation and lead bytes: part of words
	}
	parts := strings.Split(s, ",")
	if len(parts) > 64 {
		parts = parts[:64]
	}
	for _, p := range parts {
		val := true
		if len(p) > 1 && p[0] == '^' {
			val, p = false, p[1:]
		}
		if p == "@" {
			for c := 'a'; c <= 'z'; c++ {
				t[c], t[c-32] = val, val
			}
			continue
		}
		lo, hi, ok := isKeywordRange(p)
		if !ok {
			continue
		}
		for c := lo; c <= hi && c < 256; c++ {
			t[c] = val
		}
	}
	return t
}

func isKeywordRange(p string) (lo, hi int, ok bool) {
	one := func(s string) (int, bool) {
		if s == "" {
			return 0, false
		}
		if n, err := strconv.Atoi(s); err == nil && len(s) <= 3 {
			return n, n >= 0 && n < 256
		}
		if len(s) == 1 {
			return int(s[0]), true
		}
		return 0, false
	}
	if p == "-" {
		return '-', '-', true
	}
	if i := strings.IndexByte(p[1:], '-'); i >= 0 {
		a, ok1 := one(p[:i+1])
		b, ok2 := one(p[i+2:])
		return a, b, ok1 && ok2 && a <= b
	}
	a, ok1 := one(p)
	return a, a, ok1
}

type optKind uint8

const (
	optBool optKind = iota
	optInt
	optString
)

type optDef struct {
	name, short string
	kind        optKind
	b           func(o *Options) *bool
	n           func(o *Options) *int
	s           func(o *Options) *string
	valid       func(v string) bool
}

var optDefs = []optDef{
	{name: "ignorecase", short: "ic", b: func(o *Options) *bool { return &o.IgnoreCase }},
	{name: "smartcase", short: "scs", b: func(o *Options) *bool { return &o.SmartCase }},
	{name: "wrapscan", short: "ws", b: func(o *Options) *bool { return &o.WrapScan }},
	{name: "incsearch", short: "is", b: func(o *Options) *bool { return &o.IncSearch }},
	{name: "hlsearch", short: "hls", b: func(o *Options) *bool { return &o.HLSearch }},
	{name: "expandtab", short: "et", b: func(o *Options) *bool { return &o.ExpandTab }},
	{name: "shiftround", short: "sr", b: func(o *Options) *bool { return &o.ShiftRound }},
	{name: "autoindent", short: "ai", b: func(o *Options) *bool { return &o.AutoIndent }},
	{name: "number", short: "nu", b: func(o *Options) *bool { return &o.Number }},
	{name: "relativenumber", short: "rnu", b: func(o *Options) *bool { return &o.RelativeNumber }},
	{name: "joinspaces", short: "js", b: func(o *Options) *bool { return &o.JoinSpaces }},
	{name: "gdefault", short: "gd", b: func(o *Options) *bool { return &o.GDefault }},
	{name: "tildeop", short: "top", b: func(o *Options) *bool { return &o.TildeOp }},
	{name: "startofline", short: "sol", b: func(o *Options) *bool { return &o.StartOfLine }},
	{name: "timeout", short: "to", b: func(o *Options) *bool { return &o.Timeout }},
	{name: "gfxhjkl", short: "gfxhjkl", b: func(o *Options) *bool { return &o.GfxHJKL }},
	{name: "shiftwidth", short: "sw", kind: optInt, n: func(o *Options) *int { return &o.ShiftWidth }, valid: intIn(0, 64)},
	{name: "tabstop", short: "ts", kind: optInt, n: func(o *Options) *int { return &o.TabStop }, valid: intIn(1, 64)},
	{name: "softtabstop", short: "sts", kind: optInt, n: func(o *Options) *int { return &o.SoftTabStop }, valid: intIn(-1, 64)},
	{name: "textwidth", short: "tw", kind: optInt, n: func(o *Options) *int { return &o.TextWidth }, valid: intIn(0, 1000)},
	{name: "timeoutlen", short: "tm", kind: optInt, n: func(o *Options) *int { return &o.TimeoutLen }, valid: intIn(0, 10000)},
	{name: "clipboard", short: "cb", kind: optString, s: func(o *Options) *string { return &o.Clipboard }, valid: func(v string) bool {
		for _, p := range strings.Split(v, ",") {
			if p != "" && p != "unnamed" && p != "unnamedplus" {
				return false
			}
		}
		return true
	}},
	{name: "iskeyword", short: "isk", kind: optString, s: func(o *Options) *string { return &o.IsKeyword }, valid: func(v string) bool { return len(v) <= 256 }},
}

// Options that Vim has but that mean nothing here; setting them is not an
// error (a .vimrc is full of them).
var ignoredOptions = map[string]bool{
	"nocompatible": true, "compatible": true, "cp": true, "nocp": true,
	"encoding": true, "enc": true, "fileencoding": true, "fenc": true,
	"backspace": true, "bs": true, "ruler": true, "ru": true, "showcmd": true, "sc": true,
	"showmode": true, "smd": true, "laststatus": true, "ls": true, "background": true, "bg": true,
	"syntax": true, "syn": true, "hidden": true, "hid": true, "wildmenu": true, "wmnu": true,
	"mouse": true, "scrolloff": true, "so": true, "sidescrolloff": true, "siso": true,
	"cursorline": true, "cul": true, "wrap": true, "list": true, "termguicolors": true, "tgc": true,
	"history": true, "hi": true, "undolevels": true, "ul": true, "belloff": true, "bo": true,
	"visualbell": true, "vb": true, "errorbells": true, "eb": true, "smartindent": true, "si": true,
	"cindent": true, "cin": true, "smarttab": true, "sta": true,
	"fileformat": true, "ff": true, "fileformats": true, "ffs": true, "lazyredraw": true, "lz": true,
	"updatetime": true, "ut": true, "signcolumn": true, "scl": true, "splitright": true, "spr": true,
	"splitbelow": true, "sb": true, "ttimeout": true, "ttimeoutlen": true, "ttm": true,
	"swapfile": true, "swf": true, "backup": true, "bk": true, "writebackup": true, "wb": true,
	"undofile": true, "udf": true, "magic": true, "showmatch": true, "sm": true, "autoread": true, "ar": true,
	"modeline": true, "ml": true, "foldmethod": true, "fdm": true, "foldenable": true, "fen": true,
	"colorcolumn": true, "cc": true, "listchars": true, "lcs": true, "shortmess": true, "shm": true,
	"completeopt": true, "cot": true, "wildmode": true, "wim": true, "nrformats": true, "nf": true,
	"whichwrap": true, "ww": true, "virtualedit": true, "ve": true, "formatoptions": true, "fo": true,
}

func intIn(lo, hi int) func(string) bool {
	return func(v string) bool {
		n, err := strconv.Atoi(v)
		return err == nil && n >= lo && n <= hi
	}
}

func findOpt(name string) (*optDef, bool) {
	for i := range optDefs {
		if optDefs[i].name == name || optDefs[i].short == name {
			return &optDefs[i], true
		}
	}
	return nil, false
}

// setError says why a ":set" argument failed.
type setError struct {
	id  MsgID
	arg string
}

// setArgs splits the arguments of ":set" at blanks; a backslash keeps a
// blank in a value.
func setArgs(s string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
		case c == ' ' || c == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// set applies one ":set" argument. It returns the text to show for "opt?"
// queries ("" otherwise), and an error.
func (o *Options) set(arg string) (show string, err *setError) {
	if arg == "all" || arg == "all&" {
		if arg == "all&" {
			leader := o.Leader
			*o = DefaultOptions()
			o.Leader = leader
		}
		return "", nil
	}
	name, op, val := arg, "", ""
	for i := 0; i < len(arg); i++ {
		c := arg[i]
		if c == '=' || c == ':' {
			name, op, val = arg[:i], "=", arg[i+1:]
			break
		}
		if (c == '+' || c == '-' || c == '^') && i+1 < len(arg) && arg[i+1] == '=' {
			name, op, val = arg[:i], string(c)+"=", arg[i+2:]
			break
		}
		if c == '?' || c == '!' || c == '&' {
			if i != len(arg)-1 {
				return "", &setError{MsgTrailing, arg}
			}
			name, op = arg[:i], string(c)
			break
		}
	}
	neg, inv := false, false
	def, ok := findOpt(name)
	if !ok && op == "" {
		switch {
		case strings.HasPrefix(name, "no"):
			def, ok = findOpt(name[2:])
			neg = true
		case strings.HasPrefix(name, "inv"):
			def, ok = findOpt(name[3:])
			inv = true
		}
	}
	if !ok {
		base := strings.TrimPrefix(strings.TrimPrefix(name, "no"), "inv")
		if ignoredOptions[name] || ignoredOptions[base] {
			return "", nil
		}
		return "", &setError{MsgUnknownOption, name}
	}
	if (neg || inv) && def.kind != optBool {
		return "", &setError{MsgInvalidArgument, arg}
	}
	switch op {
	case "?":
		return o.show(def), nil
	case "&":
		d := DefaultOptions()
		switch def.kind {
		case optBool:
			*def.b(o) = *def.b(&d)
		case optInt:
			*def.n(o) = *def.n(&d)
		default:
			*def.s(o) = *def.s(&d)
		}
		o.keyword = parseIsKeyword(o.IsKeyword)
		return "", nil
	case "!":
		if def.kind != optBool {
			return "", &setError{MsgInvalidArgument, arg}
		}
		inv = true
	}
	switch def.kind {
	case optBool:
		if op != "" && op != "!" {
			return "", &setError{MsgInvalidArgument, arg}
		}
		p := def.b(o)
		switch {
		case inv:
			*p = !*p
		default:
			*p = !neg
		}
	case optInt:
		if op == "" {
			return o.show(def), nil // ":set ts" shows the value, as in Vim
		}
		cur := *def.n(o)
		n, e := strconv.Atoi(val)
		if e != nil {
			return "", &setError{MsgInvalidArgument, arg}
		}
		switch op {
		case "+=":
			n = cur + n
		case "-=":
			n = cur - n
		case "^=":
			n = cur * n
		}
		if !def.valid(strconv.Itoa(n)) {
			return "", &setError{MsgInvalidArgument, arg}
		}
		*def.n(o) = n
	case optString:
		if op == "" {
			return o.show(def), nil
		}
		p := def.s(o)
		nv := val
		switch op {
		case "+=":
			nv = joinComma(*p, val)
		case "^=":
			nv = joinComma(val, *p)
		case "-=":
			nv = removeComma(*p, val)
		}
		if !def.valid(nv) {
			return "", &setError{MsgInvalidArgument, arg}
		}
		*p = nv
		o.keyword = parseIsKeyword(o.IsKeyword)
	}
	return "", nil
}

func joinComma(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "," + b
}

func removeComma(s, part string) string {
	var keep []string
	for _, p := range strings.Split(s, ",") {
		if p != part {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, ",")
}

func (o *Options) show(def *optDef) string {
	switch def.kind {
	case optBool:
		if *def.b(o) {
			return "  " + def.name
		}
		return "no" + def.name
	case optInt:
		return "  " + def.name + "=" + strconv.Itoa(*def.n(o))
	}
	return "  " + def.name + "=" + *def.s(o)
}

// OptionNames lists the option names, for completion on the command line.
func OptionNames() []string {
	out := make([]string, len(optDefs))
	for i, d := range optDefs {
		out[i] = d.name
	}
	return out
}
