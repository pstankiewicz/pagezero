package hvsc

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The layout of the STIL.txt of HVSC 85, written out with invented data: CRLF
// line ends, Latin-1 text with a few Windows-1252 characters, keywords
// right-aligned to eight columns (so NAME has three spaces before it),
// "(#n)" lines at the start of a line and directory entries.
func TestParseSTILRealLayout(t *testing.T) {
	text := "####\r\n" +
		"#  STIL v85 - SID Tune Information List (June 28, 2026)\r\n" +
		"####\r\n" +
		"\r\n" +
		"### /DEMOS/ ####\r\n" +
		"\r\n" +
		"/DEMOS/A-F/\r\n" +
		"COMMENT: A comment of the directory.\r\n" +
		"\r\n" +
		"/DEMOS/A-F/Name_Only.sid\r\n" +
		"   NAME: A name with three spaces before it\r\n" +
		"\r\n" +
		"/DEMOS/A-F/Latin.sid\r\n" +
		"  TITLE: Galop [from Orph\xe9e aux enfers] (0:25)\r\n" +
		" ARTIST: Drajt\xe8ponarji\r\n" +
		"COMMENT: Hru\x9ake and \xfcber\r\n" +
		"         on a second line.\r\n" +
		"(#1)\r\n" +
		"  TITLE: One\r\n" +
		"(#2)\r\n" +
		"  AUTHOR: Two\r\n"
	st, err := ParseSTIL(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if st.Len() != 3 {
		t.Fatalf("%d entries", st.Len())
	}
	if e := st.Lookup("/DEMOS/A-F/"); e == nil || len(e.Sections) != 1 || e.Sections[0].Items[0].Text != "A comment of the directory." {
		t.Errorf("directory entry: %+v", e)
	}
	e := st.Lookup("DEMOS/A-F/Name_Only.sid")
	if e == nil || len(e.Sections) != 1 || e.Sections[0].Items[0].Field != FieldName ||
		e.Sections[0].Items[0].Text != "A name with three spaces before it" {
		t.Errorf("name entry: %+v", e)
	}
	e = st.Lookup("/demos/a-f/latin.sid")
	if e == nil || len(e.Sections) != 3 {
		t.Fatalf("latin entry: %+v", e)
	}
	got := e.Sections[0].Items
	want := []string{"Galop [from Orphée aux enfers] (0:25)", "Drajtèponarji", "Hruške and über on a second line."}
	for i, w := range want {
		if got[i].Text != w {
			t.Errorf("item %d: %q, want %q", i, got[i].Text, w)
		}
		if !utf8.ValidString(got[i].Text) {
			t.Errorf("item %d is not UTF-8", i)
		}
	}
}

// Control characters and bytes that mean nothing do not get into the text.
func TestSTILTextCleans(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain", "plain"},
		{"caf\xe9", "café"},
		{"café", "café"},
		{"a\x01b\x7fc", "a b c"},
		{"\x81\x8d", "��"},
		{"\x80", "€"},
		{"valid š and \x01", "valid š and  "},
	} {
		if got := stilText(c.in); got != c.want {
			t.Errorf("stilText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
