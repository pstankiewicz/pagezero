// Package vim is the Vim mode of the PageZero editor: an own implementation
// of Vim's modes, motions, operators, text objects, registers, marks, macros,
// search and substitute and ex commands, on top of the editor's buffer. It
// runs no Neovim process and keeps no timers of its own.
//
// A Machine is the Vim state of one editor view. It takes keys (Feed) and
// works on its Host, the editor view, through a small interface, so the whole
// engine is tested headlessly: a key → buffer state suite checks it against
// Vim's behaviour. State that Vim keeps for the whole program (registers,
// options, mappings, the last search, the last change for ".") lives in a
// Shared value that every Machine of a window uses.
//
// Everything is linear: patterns go through the RE2 engine of package
// search, and the configuration and ex command parsers are hand-written
// scanners with bounded inputs.
package vim

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mod is a set of modifier keys.
type Mod uint8

const (
	ModCtrl Mod = 1 << iota
	ModShift
	ModAlt
	ModMeta
)

// Key is one key press: a character or a special key (see KeyEsc ...) with
// modifiers. A Ctrl+letter key has the small letter and ModCtrl; a shifted
// character is the character itself, without ModShift.
type Key struct {
	R   rune
	Mod Mod
}

// Special keys live in a private use area of Unicode, which no keyboard
// types.
const (
	keyBase rune = 0xE000 + iota
	KeyEsc
	KeyEnter
	KeyBS
	KeyTab
	KeyDel
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyNop
	KeyF1
	// KeyF12 is the last function key (KeyF1 + 11).
	KeyF12 = KeyF1 + 11
	keyLast
)

// modPrefix marks a special key with modifiers in register text.
const modPrefix rune = 0xE0F0

func (k Key) special() bool { return k.R > keyBase && k.R < keyLast }

// IsChar reports whether k types a character (no Ctrl, Alt or Meta, not a
// special key).
func (k Key) IsChar() bool {
	return k.Mod&^ModShift == 0 && !k.special() && k.R >= 0x20 && k.R != 0x7f
}

// Is reports whether k is the given key without modifiers.
func (k Key) Is(r rune) bool { return k.R == r && k.Mod == 0 }

// Ctrl reports whether k is Ctrl and the given small letter or symbol.
func (k Key) Ctrl(r rune) bool { return k.R == r && k.Mod == ModCtrl }

// Normal folds keys that Vim does not tell apart: Ctrl-[ is Esc, Ctrl-M and
// Ctrl-J are Enter, Ctrl-H is Backspace and Ctrl-I is Tab.
func (k Key) Normal() Key {
	if k.Mod == ModCtrl {
		switch k.R {
		case '[':
			return Key{R: KeyEsc}
		case 'm', 'j':
			return Key{R: KeyEnter}
		case 'h':
			return Key{R: KeyBS}
		case 'i':
			return Key{R: KeyTab}
		}
	}
	return k
}

var specialNames = map[string]rune{
	"esc": KeyEsc, "cr": KeyEnter, "enter": KeyEnter, "return": KeyEnter, "nl": KeyEnter,
	"bs": KeyBS, "backspace": KeyBS, "tab": KeyTab, "del": KeyDel, "delete": KeyDel,
	"up": KeyUp, "down": KeyDown, "left": KeyLeft, "right": KeyRight,
	"home": KeyHome, "end": KeyEnd, "pageup": KeyPageUp, "pagedown": KeyPageDown,
	"insert": KeyInsert, "nop": KeyNop,
	"space": ' ', "lt": '<', "bar": '|', "bslash": '\\', "gt": '>',
}

var specialNotation = map[rune]string{
	KeyEsc: "Esc", KeyEnter: "CR", KeyBS: "BS", KeyTab: "Tab", KeyDel: "Del",
	KeyUp: "Up", KeyDown: "Down", KeyLeft: "Left", KeyRight: "Right",
	KeyHome: "Home", KeyEnd: "End", KeyPageUp: "PageUp", KeyPageDown: "PageDown",
	KeyInsert: "Insert", KeyNop: "Nop",
}

// maxKeyName bounds the text between "<" and ">" that is read as a key name.
const maxKeyName = 32

// ParseKeys reads keys in Vim's notation: characters stand for themselves and
// "<Esc>", "<CR>", "<C-o>", "<S-Tab>", "<A-x>", "<lt>" and the like name
// special keys. "<Leader>" stands for leader (a backslash when it is empty).
// What is not a key name is read literally, as Vim does, so ParseKeys never
// fails. It is linear in the text.
func ParseKeys(s, leader string) []Key {
	var out []Key
	for i := 0; i < len(s); {
		if s[i] == '<' {
			end := strings.IndexByte(s[i+1:min(len(s), i+1+maxKeyName)], '>')
			if end > 0 {
				name := s[i+1 : i+1+end]
				if strings.EqualFold(name, "leader") || strings.EqualFold(name, "localleader") {
					if leader == "" {
						leader = `\`
					}
					out = append(out, ParseKeys(leader, `\`)...)
					i += end + 2
					continue
				}
				if k, ok := keyName(name); ok {
					out = append(out, k)
					i += end + 2
					continue
				}
			}
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		out = append(out, charKey(r))
		i += max(n, 1)
	}
	return out
}

// charKey is the key of a character as it appears in text: control bytes
// become their Ctrl keys.
func charKey(r rune) Key {
	switch {
	case r == 0x1b:
		return Key{R: KeyEsc}
	case r == '\r' || r == '\n':
		return Key{R: KeyEnter}
	case r == '\t':
		return Key{R: KeyTab}
	case r == 0x08 || r == 0x7f:
		return Key{R: KeyBS}
	case r >= 1 && r <= 26:
		return Key{R: 'a' + r - 1, Mod: ModCtrl}
	}
	return Key{R: r}
}

// keyName reads the inside of "<...>".
func keyName(name string) (Key, bool) {
	var mod Mod
	for len(name) > 2 && name[1] == '-' {
		switch unicode.ToUpper(rune(name[0])) {
		case 'C':
			mod |= ModCtrl
		case 'S':
			mod |= ModShift
		case 'A', 'M':
			mod |= ModAlt
		case 'D':
			mod |= ModMeta
		default:
			return Key{}, false
		}
		name = name[2:]
	}
	if r, n := utf8.DecodeRuneInString(name); n == len(name) && r != utf8.RuneError {
		if mod == 0 {
			return Key{}, false // "<x>" is five characters, not a key
		}
		return withMod(r, mod), true
	}
	lower := strings.ToLower(name)
	if r, ok := specialNames[lower]; ok {
		if r < keyBase && mod != 0 {
			return withMod(r, mod), true
		}
		return Key{R: r, Mod: mod}.Normal(), true
	}
	if len(lower) >= 2 && lower[0] == 'f' {
		if n, err := strconv.Atoi(lower[1:]); err == nil && n >= 1 && n <= 12 {
			return Key{R: KeyF1 + rune(n-1), Mod: mod}, true
		}
	}
	return Key{}, false
}

// withMod builds a character key with modifiers the way a keyboard reports
// it: Shift makes a capital, Ctrl takes a small letter.
func withMod(r rune, mod Mod) Key {
	if mod&ModShift != 0 && r < keyBase {
		r = unicode.ToUpper(r)
		mod &^= ModShift
	}
	if mod&ModCtrl != 0 && r < 0x80 {
		r = unicode.ToLower(r)
	}
	if mod == 0 {
		return charKey(r)
	}
	return Key{R: r, Mod: mod}.Normal()
}

// String returns the key in Vim's notation.
func (k Key) String() string {
	var b strings.Builder
	writeKey(&b, k)
	return b.String()
}

func writeKey(b *strings.Builder, k Key) {
	name, ok := specialNotation[k.R]
	if !ok && k.R >= KeyF1 && k.R <= KeyF12 {
		name, ok = "F"+strconv.Itoa(int(k.R-KeyF1)+1), true
	}
	if !ok && k.Mod == 0 {
		switch k.R {
		case '<':
			b.WriteString("<lt>")
		case ' ':
			b.WriteByte(' ')
		default:
			b.WriteRune(k.R)
		}
		return
	}
	if !ok {
		name = string(k.R)
	}
	b.WriteByte('<')
	if k.Mod&ModCtrl != 0 {
		b.WriteString("C-")
	}
	if k.Mod&ModShift != 0 {
		b.WriteString("S-")
	}
	if k.Mod&ModAlt != 0 {
		b.WriteString("A-")
	}
	if k.Mod&ModMeta != 0 {
		b.WriteString("D-")
	}
	b.WriteString(name)
	b.WriteByte('>')
}

// KeysString returns keys in Vim's notation.
func KeysString(ks []Key) string {
	var b strings.Builder
	for _, k := range ks {
		writeKey(&b, k)
	}
	return b.String()
}

// EncodeKeys turns keys into register text, as "q" records them: characters
// as themselves, Esc, Enter, Tab, Backspace and Ctrl+letters as their control
// bytes, and other special keys as private use characters.
func EncodeKeys(ks []Key) string {
	var b strings.Builder
	for _, k := range ks {
		switch {
		case k.Mod == 0 && k.R == KeyEsc:
			b.WriteByte(0x1b)
		case k.Mod == 0 && k.R == KeyEnter:
			b.WriteByte('\r')
		case k.Mod == 0 && k.R == KeyTab:
			b.WriteByte('\t')
		case k.Mod == 0 && k.R == KeyBS:
			b.WriteByte(0x08)
		case k.Mod == ModCtrl && k.R >= 'a' && k.R <= 'z':
			b.WriteByte(byte(k.R - 'a' + 1))
		case k.Mod == 0:
			b.WriteRune(k.R)
		default:
			b.WriteRune(modPrefix + rune(k.Mod))
			b.WriteRune(k.R)
		}
	}
	return b.String()
}

// DecodeKeys reads register text as keys (the inverse of EncodeKeys).
func DecodeKeys(s string) []Key {
	var out []Key
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += max(n, 1)
		if r > modPrefix && r <= modPrefix+0x0f && i < len(s) {
			r2, n2 := utf8.DecodeRuneInString(s[i:])
			i += max(n2, 1)
			out = append(out, Key{R: r2, Mod: Mod(r - modPrefix)})
			continue
		}
		if r > keyBase && r < keyLast {
			out = append(out, Key{R: r})
			continue
		}
		out = append(out, charKey(r))
	}
	return out
}
