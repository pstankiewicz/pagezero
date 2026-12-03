// Package basic supports Commodore BASIC V2 in the text format of petcat:
// lower-case keywords, line numbers, and control codes such as {clr} in
// strings.
package basic

// Keyword is a BASIC V2 token.
type Keyword struct {
	Text  string // lower case, as petcat writes it
	Token byte
}

// Keywords lists the BASIC V2 tokens in ROM table order. The ROM tokenizer
// takes the first entry that matches at a position, so the order decides
// for example that "input#" wins over "input".
var Keywords = []Keyword{
	{"end", 0x80}, {"for", 0x81}, {"next", 0x82}, {"data", 0x83},
	{"input#", 0x84}, {"input", 0x85}, {"dim", 0x86}, {"read", 0x87},
	{"let", 0x88}, {"goto", 0x89}, {"run", 0x8a}, {"if", 0x8b},
	{"restore", 0x8c}, {"gosub", 0x8d}, {"return", 0x8e}, {"rem", 0x8f},
	{"stop", 0x90}, {"on", 0x91}, {"wait", 0x92}, {"load", 0x93},
	{"save", 0x94}, {"verify", 0x95}, {"def", 0x96}, {"poke", 0x97},
	{"print#", 0x98}, {"print", 0x99}, {"cont", 0x9a}, {"list", 0x9b},
	{"clr", 0x9c}, {"cmd", 0x9d}, {"sys", 0x9e}, {"open", 0x9f},
	{"close", 0xa0}, {"get", 0xa1}, {"new", 0xa2}, {"tab(", 0xa3},
	{"to", 0xa4}, {"fn", 0xa5}, {"spc(", 0xa6}, {"then", 0xa7},
	{"not", 0xa8}, {"step", 0xa9}, {"+", 0xaa}, {"-", 0xab},
	{"*", 0xac}, {"/", 0xad}, {"^", 0xae}, {"and", 0xaf},
	{"or", 0xb0}, {">", 0xb1}, {"=", 0xb2}, {"<", 0xb3},
	{"sgn", 0xb4}, {"int", 0xb5}, {"abs", 0xb6}, {"usr", 0xb7},
	{"fre", 0xb8}, {"pos", 0xb9}, {"sqr", 0xba}, {"rnd", 0xbb},
	{"log", 0xbc}, {"exp", 0xbd}, {"cos", 0xbe}, {"sin", 0xbf},
	{"tan", 0xc0}, {"atn", 0xc1}, {"peek", 0xc2}, {"len", 0xc3},
	{"str$", 0xc4}, {"val", 0xc5}, {"asc", 0xc6}, {"chr$", 0xc7},
	{"left$", 0xc8}, {"right$", 0xc9}, {"mid$", 0xca}, {"go", 0xcb},
}

const (
	tokenData = 0x83
	tokenRem  = 0x8f
)

// MatchKeyword returns the keyword that the ROM tokenizer would take at
// the start of s (ASCII case ignored), or false.
func MatchKeyword(s []byte) (Keyword, bool) {
	if len(s) == 0 {
		return Keyword{}, false
	}
	c := lower(s[0])
	for _, k := range Keywords {
		if k.Text[0] != c || len(s) < len(k.Text) {
			continue
		}
		ok := true
		for i := 1; i < len(k.Text); i++ {
			if lower(s[i]) != k.Text[i] {
				ok = false
				break
			}
		}
		if ok {
			return k, true
		}
	}
	return Keyword{}, false
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
