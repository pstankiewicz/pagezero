// Package varalloc is the zero page and memory allocator. A project declares
// its variables in vars.toml (name, size or type, kind zp or ram, an optional
// fixed address and an optional group); the package assigns the addresses,
// reports clashes with each other and with the KERNAL and BASIC use of the
// zero page, and writes include files for every assembler dialect and for C.
//
// It has no UI code and starts no program: a vars file holds names, numbers
// and paths only.
//
//	keep_kernal = true            # default: cells the KERNAL uses are not given out
//	keep_basic  = false           # default: cells BASIC uses are given out
//	ram_start = 0xC000            # the range "ram" variables are placed in
//	ram_end   = 0xCFFF
//	out = "build/gen/vars"        # base name of the include files (default shown)
//	dialects = ["acme", "c"]      # default: the dialects of the project's targets
//	exclusive = ["menu", "game"]  # groups that never run together may share addresses
//
//	[[vars]]
//	name = "src"
//	type = "ptr"                  # byte, word, ptr or "array 16"; or size = 2
//	kind = "zp"                   # zp or ram
//	address = 0xFB                # optional: a fixed address
//	group = "game"                # optional
package varalloc

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"pagezero/internal/toolchain"
)

// FileName is the vars file in the project folder.
const FileName = "vars.toml"

// DefaultOut is the base name of the include files when the file sets none.
const DefaultOut = "build/gen/vars"

// Limits that keep a bad file harmless.
const (
	MaxFile  = 256 << 10
	MaxVars  = 2000
	MaxName  = 64
	MaxGroup = 32
	MaxSize  = 0x10000
)

// Tool is the Tool field of the problems this package makes.
const Tool = "vars"

// Kind says where a variable lives.
type Kind string

// The kinds.
const (
	ZP  Kind = "zp"
	RAM Kind = "ram"
)

// Var is one declared variable; after Allocate Addr is where it lives.
type Var struct {
	Name  string
	Type  string // "byte", "word", "ptr", "array" or "bytes"
	Size  int
	Kind  Kind
	Fixed bool // Addr was declared
	Addr  int
	Group string
	Line  int // 1-based line of its [[vars]] table
	// Placed is set by Allocate when the variable has an address.
	Placed bool
}

// Spec is a parsed vars file.
type Spec struct {
	KeepKernal, KeepBasic bool
	ZPStart, ZPEnd        int // the zero page range that may be used
	HasRAM                bool
	RAMStart, RAMEnd      int
	Out                   string
	Dialects              []string // nil: take them from the targets
	Exclusive             []string
	Vars                  []Var
	// Lines are the lines of the top level keys ("keep_kernal" ...).
	Lines map[string]int
}

// Issue keys. The UI words them in the user's language.
const (
	KeyToml        = "var_toml"
	KeyTooBig      = "var_too_big"
	KeyTooMany     = "var_too_many"
	KeyUnknownKey  = "var_unknown_key"
	KeyForbidden   = "var_forbidden_key"
	KeyBadValue    = "var_bad_value"
	KeyMissing     = "var_missing"
	KeyBadName     = "var_bad_name"
	KeyDupName     = "var_dup_name"
	KeyBadType     = "var_bad_type"
	KeySizeClash   = "var_size_conflict"
	KeyBadKind     = "var_bad_kind"
	KeyZPRange     = "var_zp_range"
	KeyRAMInZP     = "var_ram_in_zp"
	KeyRAMNoRange  = "var_ram_no_range"
	KeyRAMOutside  = "var_ram_outside"
	KeyAddrEnd     = "var_addr_end"
	KeyOverlap     = "var_overlap"
	KeyClash       = "var_clash"
	KeyCPUPort     = "var_cpu_port"
	KeyZPFull      = "var_zp_full"
	KeyRAMFull     = "var_ram_full"
	KeyMachine     = "var_machine"
	KeyGroupUnused = "var_group_unused"
	KeyNoDialect   = "var_no_dialect"
	KeyPath        = "var_path"
	KeyForeign     = "var_foreign"
	KeyWrite       = "var_write"
	KeyRead        = "var_read"
)

func diag(line int, sev toolchain.Severity, key, msg string, args ...string) toolchain.Diagnostic {
	return toolchain.Diagnostic{File: FileName, Line: max(line, 1), Col: 1, Severity: sev, Tool: Tool,
		Key: key, Arg: toolchain.PackArgs(args), Message: msg}
}

var topKeys = map[string]bool{
	"keep_kernal": true, "keep_basic": true, "zp_start": true, "zp_end": true,
	"ram_start": true, "ram_end": true, "out": true, "dialects": true, "exclusive": true, "vars": true,
}

var varKeys = map[string]bool{"name": true, "type": true, "size": true, "kind": true, "address": true, "group": true}

// forbidden are keys that would name a program; they are refused by name.
var forbidden = map[string]bool{
	"program": true, "exe": true, "executable": true, "command": true, "cmd": true,
	"args": true, "arguments": true, "flags": true, "tool": true, "compiler": true,
	"script": true, "shell": true, "env": true, "emulator": true, "vice": true,
}

// mnemonics are names a variable may not have: an assembler would read them
// as instructions.
var mnemonics = map[string]bool{}

func init() {
	for _, m := range strings.Fields(`adc and asl bcc bcs beq bit bmi bne bpl brk bvc bvs clc cld cli clv cmp cpx cpy
dec dex dey eor inc inx iny jmp jsr lda ldx ldy lsr nop ora pha php pla plp rol ror rti rts sbc sec sed sei sta stx sty
tax tay tsx txa txs tya a x y`) {
		mnemonics[m] = true
	}
}

// scan is what a line reading of the text finds: the place of every table and
// key, for the diagnostics.
type scan struct {
	varLine []int          // line of each [[vars]] header
	top     map[string]int // top level key -> line
	vkeys   []map[string]int
	other   []unknownAt // keys and tables the format does not have
}

type unknownAt struct {
	line int
	name string
}

// scanLines reads the text once, line by line. It knows tables, arrays of
// tables, keys, comments and values over several lines; it is only used to
// say where things are, the TOML decoder does the reading.
func scanLines(data []byte) scan {
	sc := scan{top: map[string]int{}}
	cur := -1 // index in vkeys; -1 top level; -2 in an unknown table
	depth := 0
	inMulti := false
	line := 0
	for len(data) > 0 {
		var l []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			l, data = data[:i], data[i+1:]
		} else {
			l, data = data, nil
		}
		line++
		t := strings.TrimSpace(string(l))
		if inMulti {
			if strings.Contains(t, `"""`) || strings.Contains(t, `'''`) {
				inMulti = false
			}
			continue
		}
		if depth > 0 {
			depth += bracketDelta(t)
			continue
		}
		if t == "" || t[0] == '#' {
			continue
		}
		if t[0] == '[' {
			name := strings.Trim(t, "[] \t")
			if i := strings.IndexByte(name, '#'); i >= 0 {
				name = strings.TrimSpace(strings.Trim(name[:i], "[] \t"))
			}
			if strings.HasPrefix(t, "[[") && name == "vars" {
				sc.varLine = append(sc.varLine, line)
				sc.vkeys = append(sc.vkeys, map[string]int{})
				cur = len(sc.vkeys) - 1
			} else {
				sc.other = append(sc.other, unknownAt{line, name})
				cur = -2
			}
			continue
		}
		eq := strings.IndexByte(t, '=')
		if eq <= 0 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(t[:eq]), `"'`)
		val := strings.TrimSpace(t[eq+1:])
		switch {
		case cur >= 0:
			if _, ok := sc.vkeys[cur][key]; !ok {
				sc.vkeys[cur][key] = line
			}
		case cur == -1:
			if _, ok := sc.top[key]; !ok {
				sc.top[key] = line
			}
		}
		if strings.HasPrefix(val, `"""`) && !strings.Contains(val[3:], `"""`) ||
			strings.HasPrefix(val, `'''`) && !strings.Contains(val[3:], `'''`) {
			inMulti = true
		} else if strings.HasPrefix(val, "[") || strings.HasPrefix(val, "{") {
			depth = max(bracketDelta(val), 0)
		}
	}
	return sc
}

// bracketDelta counts the brackets opened minus closed outside strings.
func bracketDelta(s string) int {
	d := 0
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '#':
			return d
		case c == '[' || c == '{':
			d++
		case c == ']' || c == '}':
			d--
		}
	}
	return d
}

// ParseNum reads a number as the user writes it: decimal, $hex, 0xhex or
// %binary, with an optional minus sign. Text over 24 bytes is refused.
func ParseNum(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 24 {
		return 0, false
	}
	neg := false
	if s[0] == '-' {
		neg, s = true, s[1:]
	}
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		base, s = 16, s[1:]
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		base, s = 16, s[2:]
	case strings.HasPrefix(s, "%"):
		base, s = 2, s[1:]
	}
	v, err := strconv.ParseInt(s, base, 32)
	if err != nil {
		return 0, false
	}
	if neg {
		v = -v
	}
	return int(v), true
}

// number reads a TOML value as a number: an integer or a string such as
// "$C000".
func number(v any) (int, bool) {
	switch x := v.(type) {
	case int64:
		if x < -1<<31 || x > 1<<31 {
			return 0, false
		}
		return int(x), true
	case string:
		return ParseNum(x)
	}
	return 0, false
}

func validIdent(s string) bool {
	if s == "" || len(s) > MaxName {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return !mnemonics[strings.ToLower(s)]
}

func validGroup(s string) bool {
	if s == "" || len(s) > MaxGroup || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r < 0x21 || r == 0x7f || r == '"' || r == '\\' {
			return false
		}
	}
	return true
}

// Parse reads a vars file. The spec is usable when no diagnostic is an error;
// otherwise it holds what could be read. Every diagnostic has the line of the
// key (or table) it is about.
func Parse(data []byte) (*Spec, []toolchain.Diagnostic) {
	sp := &Spec{KeepKernal: true, ZPStart: 0x02, ZPEnd: 0xFF, Out: DefaultOut, Lines: map[string]int{}}
	var out []toolchain.Diagnostic
	if len(data) > MaxFile {
		return sp, []toolchain.Diagnostic{diag(1, toolchain.Error, KeyTooBig, fmt.Sprintf("%s is larger than %d bytes", FileName, MaxFile), strconv.Itoa(MaxFile))}
	}
	if !utf8.Valid(data) {
		return sp, []toolchain.Diagnostic{diag(1, toolchain.Error, KeyToml, "the file is not valid UTF-8", "not valid UTF-8")}
	}
	var raw map[string]any
	if _, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw); err != nil {
		line, msg := 1, err.Error()
		if pe, ok := err.(toml.ParseError); ok {
			line, msg = pe.Position.Line, pe.Message
		}
		return sp, []toolchain.Diagnostic{diag(line, toolchain.Error, KeyToml, "vars.toml: "+msg, msg)}
	}
	sc := scanLines(data)
	for k, l := range sc.top {
		sp.Lines[k] = l
	}
	topLine := func(k string) int {
		if l := sc.top[k]; l > 0 {
			return l
		}
		return 1
	}
	bad := func(line int, key string, v any) {
		out = append(out, diag(line, toolchain.Error, KeyBadValue,
			fmt.Sprintf("%s has a value that is not allowed", key), key, fmt.Sprint(v)))
	}
	unk := func(line int, name string) {
		leaf := name[strings.LastIndexByte(name, '.')+1:]
		if forbidden[strings.ToLower(leaf)] {
			out = append(out, diag(line, toolchain.Error, KeyForbidden,
				fmt.Sprintf("unknown key %q; a project cannot choose programs or command lines", name), name))
			return
		}
		out = append(out, diag(line, toolchain.Error, KeyUnknownKey, fmt.Sprintf("unknown key %q", name), name))
	}

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !topKeys[k] {
			unk(topLine(k), k)
		}
	}
	for _, u := range sc.other {
		unk(u.line, u.name)
	}
	boolKey := func(k string, dst *bool) {
		if v, ok := raw[k]; ok {
			if b, ok := v.(bool); ok {
				*dst = b
			} else {
				bad(topLine(k), k, v)
			}
		}
	}
	boolKey("keep_kernal", &sp.KeepKernal)
	boolKey("keep_basic", &sp.KeepBasic)
	numKey := func(k string, dst *int, lo, hi int) bool {
		v, ok := raw[k]
		if !ok {
			return false
		}
		n, ok := number(v)
		if !ok || n < lo || n > hi {
			bad(topLine(k), k, v)
			return false
		}
		*dst = n
		return true
	}
	numKey("zp_start", &sp.ZPStart, 2, 0xFF)
	numKey("zp_end", &sp.ZPEnd, 2, 0xFF)
	if sp.ZPEnd < sp.ZPStart {
		out = append(out, diag(topLine("zp_end"), toolchain.Error, KeyBadValue, "zp_end is below zp_start", "zp_end", fmt.Sprint(sp.ZPEnd)))
		sp.ZPStart, sp.ZPEnd = 2, 0xFF
	}
	hasS := numKey("ram_start", &sp.RAMStart, 0x100, 0xFFFF)
	hasE := numKey("ram_end", &sp.RAMEnd, 0x100, 0xFFFF)
	switch {
	case hasS && hasE:
		sp.HasRAM = true
		if sp.RAMEnd < sp.RAMStart {
			out = append(out, diag(topLine("ram_end"), toolchain.Error, KeyBadValue, "ram_end is below ram_start", "ram_end", fmt.Sprint(sp.RAMEnd)))
			sp.HasRAM = false
		}
	case hasS != hasE:
		k := "ram_end"
		if hasS {
			k = "ram_start"
		}
		out = append(out, diag(topLine(k), toolchain.Error, KeyMissing, "ram_start and ram_end go together", map[bool]string{true: "ram_end", false: "ram_start"}[hasS]))
	}
	if v, ok := raw["out"]; ok {
		if s, ok := v.(string); ok && s != "" {
			s = strings.TrimSuffix(strings.TrimSuffix(s, ".inc"), ".h")
			sp.Out = s
		} else {
			bad(topLine("out"), "out", v)
		}
	}
	strList := func(k string, dst *[]string, ok func(string) bool) {
		v, has := raw[k]
		if !has {
			return
		}
		l, isList := v.([]any)
		if !isList || len(l) > 64 {
			bad(topLine(k), k, v)
			return
		}
		res := []string{}
		for _, e := range l {
			s, isStr := e.(string)
			if !isStr || !ok(s) {
				bad(topLine(k), k, e)
				return
			}
			res = append(res, s)
		}
		*dst = res
	}
	strList("dialects", &sp.Dialects, func(s string) bool {
		for _, d := range Dialects {
			if d == s {
				return true
			}
		}
		return false
	})
	strList("exclusive", &sp.Exclusive, validGroup)

	var tables []map[string]any
	switch v := raw["vars"].(type) {
	case nil:
	case []map[string]any:
		tables = v
	case []any:
		for _, e := range v {
			m, ok := e.(map[string]any)
			if !ok {
				bad(topLine("vars"), "vars", e)
				continue
			}
			tables = append(tables, m)
		}
	default:
		bad(topLine("vars"), "vars", v)
	}
	if len(tables) > MaxVars {
		out = append(out, diag(1, toolchain.Error, KeyTooMany, fmt.Sprintf("too many variables (limit %d)", MaxVars), strconv.Itoa(MaxVars)))
		tables = tables[:MaxVars]
	}
	seen := map[string]int{}
	for i, t := range tables {
		hdr := topLine("vars")
		var keyLine map[string]int
		if i < len(sc.varLine) {
			hdr, keyLine = sc.varLine[i], sc.vkeys[i]
		}
		kl := func(k string) int {
			if l := keyLine[k]; l > 0 {
				return l
			}
			return hdr
		}
		v := Var{Line: hdr, Kind: ""}
		tk := make([]string, 0, len(t))
		for k := range t {
			tk = append(tk, k)
		}
		sort.Strings(tk)
		for _, k := range tk {
			if !varKeys[k] {
				unk(kl(k), "vars."+k)
			}
		}
		name, _ := t["name"].(string)
		switch {
		case t["name"] == nil:
			out = append(out, diag(hdr, toolchain.Error, KeyMissing, "a variable needs a name", "name"))
		case !validIdent(name):
			out = append(out, diag(kl("name"), toolchain.Error, KeyBadName,
				fmt.Sprintf("%q is not a usable name (letters, digits and _, not starting with a digit, not an instruction)", name), name))
			name = ""
		default:
			if first, dup := seen[name]; dup {
				out = append(out, diag(kl("name"), toolchain.Error, KeyDupName, fmt.Sprintf("the name %q is used twice (names are global over all groups, also exclusive ones: the include file has one symbol per name)", name), name, strconv.Itoa(first)))
				name = ""
			} else {
				seen[name] = kl("name")
			}
		}
		v.Name = name
		bad2 := false
		switch k, _ := t["kind"].(string); {
		case t["kind"] == nil:
			out = append(out, diag(hdr, toolchain.Error, KeyMissing, "a variable needs a kind (zp or ram)", "kind"))
			bad2 = true
		case k == "zp":
			v.Kind = ZP
		case k == "ram":
			v.Kind = RAM
		default:
			out = append(out, diag(kl("kind"), toolchain.Error, KeyBadKind, fmt.Sprintf("the kind must be zp or ram, not %q", k), k))
			bad2 = true
		}
		// Type and size.
		implied, typ := 0, "byte"
		if tv, has := t["type"]; has {
			ts, _ := tv.(string)
			ts = strings.ToLower(strings.TrimSpace(ts))
			word, rest, _ := strings.Cut(ts, " ")
			rest = strings.TrimSpace(rest)
			switch {
			case word == "byte" && rest == "":
				typ, implied = "byte", 1
			case word == "word" && rest == "":
				typ, implied = "word", 2
			case (word == "ptr" || word == "pointer") && rest == "":
				typ, implied = "ptr", 2
			case word == "array" || word == "bytes":
				typ = word
				if rest != "" {
					n, ok := ParseNum(rest)
					if !ok || n < 1 || n > MaxSize {
						out = append(out, diag(kl("type"), toolchain.Error, KeyBadType, fmt.Sprintf("%q is not a usable type", ts), ts))
						bad2 = true
					}
					implied = n
				}
			default:
				out = append(out, diag(kl("type"), toolchain.Error, KeyBadType,
					fmt.Sprintf("%q is not a type (byte, word, ptr, array N)", ts), ts))
				bad2 = true
			}
		}
		size := implied
		if sv, has := t["size"]; has {
			n, ok := number(sv)
			switch {
			case !ok || n < 1 || n > MaxSize:
				bad(kl("size"), "size", sv)
				bad2 = true
			case implied != 0 && n != implied:
				out = append(out, diag(kl("size"), toolchain.Error, KeySizeClash,
					fmt.Sprintf("size %d does not fit the type %s (%d bytes)", n, typ, implied), strconv.Itoa(n), typ, strconv.Itoa(implied)))
				bad2 = true
			default:
				size = n
			}
		}
		if size == 0 {
			switch {
			case typ == "array" || typ == "bytes":
				out = append(out, diag(hdr, toolchain.Error, KeyMissing, "an array needs a size", "size"))
				bad2 = true
			default:
				size = 1
			}
		}
		if _, has := t["type"]; !has {
			if _, hasSize := t["size"]; hasSize {
				typ = "bytes"
			}
		}
		v.Type, v.Size = typ, size
		if av, has := t["address"]; has {
			n, ok := number(av)
			if !ok || n < 0 || n > 0xFFFF {
				bad(kl("address"), "address", av)
				bad2 = true
			} else {
				v.Fixed, v.Addr = true, n
			}
		}
		if gv, has := t["group"]; has {
			g, ok := gv.(string)
			if !ok || !validGroup(g) {
				bad(kl("group"), "group", gv)
				bad2 = true
			}
			v.Group = g
		}
		if v.Name == "" || bad2 {
			v.Name = "" // not placed; the problem is reported already
			if name != "" {
				v.Name = name
			}
			v.Kind = ""
		}
		sp.Vars = append(sp.Vars, v)
	}
	// Variables that failed keep their slot (Kind "") so the line numbers of
	// the others stay right; Allocate skips them.
	return sp, out
}

// HasErrors reports whether a diagnostic is an error.
func HasErrors(ds []toolchain.Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == toolchain.Error {
			return true
		}
	}
	return false
}

// Dialects are the include file formats, in the order they are written.
//
// "c" is the header for oscar64 and llvm-mos (#define forms that reach the
// variables through their addresses: neither compiler documents a way to
// declare a zero page symbol from a header, so no zero page mode is promised).
// "cc65" is a header with extern declarations and #pragma zpsym, plus a ca65
// file that defines the symbols, so cc65 uses zero page addressing.
var Dialects = []string{"acme", "64tass", "kickass", "ca65", "dasm", "c", "cc65"}
