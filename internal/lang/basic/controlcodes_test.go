package basic

import (
	"bytes"
	"testing"
)

func TestParseControlCode(t *testing.T) {
	cases := []struct {
		in     string
		want   []byte
		reason string
	}{
		{"clr", []byte{0x93}, ""},
		{"CLR", []byte{0x93}, ""},
		{"Clr", nil, "unknown control code"},
		{"RVS ON", []byte{0x12}, ""},
		{"rvs on", nil, "unknown control code"},
		{"up/lo lock on", []byte{0x08}, ""},
		{"CBM-POUND", []byte{0xa8}, ""},
		{"SHIFT-@", []byte{0xba}, ""},
		{"$93", []byte{0x93}, ""},
		{"$FF", nil, "unknown control code"},
		{"$9", nil, "unknown control code"},
		{"$093", nil, "unknown control code"},
		{"147", []byte{0x93}, ""},
		{"00147", []byte{0x93}, ""},
		{"256", []byte{0}, ""},
		{"4294967297", []byte{1}, ""},
		{"-3", []byte{0xfd}, ""},
		{" 9", []byte{9}, ""},
		{"3 clr", []byte{0x93, 0x93, 0x93}, ""},
		{"3clr", []byte{0x93, 0x93, 0x93}, ""},
		{"+3 clr", []byte{0x93, 0x93, 0x93}, ""},
		{" 3 clr", []byte{0x93, 0x93, 0x93}, ""},
		{"3 $93", []byte{0x93, 0x93, 0x93}, ""},
		{"0 clr", []byte{}, ""},
		{"3  clr", nil, "unknown control code"},
		{"3 147", nil, "unknown control code"},
		{"3 3 clr", nil, "unknown control code"},
		{"3 ", nil, "unknown control code"},
		{"12g", nil, "unknown control code"},
		{" clr", nil, "unknown control code"},
		{"clr ", nil, "unknown control code"},
		{"-3 clr", nil, "repeat count out of range"},
		{"256 clr", nil, "repeat count out of range"},
		{"", nil, "unknown control code"},
	}
	for _, c := range cases {
		got, why := ParseControlCode([]byte(c.in))
		if why != c.reason || !bytes.Equal(got, c.want) {
			t.Errorf("{%s}: got % x, %q; want % x, %q", c.in, got, why, c.want, c.reason)
		}
	}
}

func TestControlTable(t *testing.T) {
	seen := map[string]bool{}
	for i, c := range controlCodes {
		if seen[c.Name] {
			t.Errorf("duplicate name %q", c.Name)
		}
		seen[c.Name] = true
		if c.Name == "" || len(c.Name) > 24 {
			t.Errorf("bad name %q", c.Name)
		}
		if i > 0 && controlCodes[i-1].Code > c.Code {
			t.Errorf("table not sorted at %q", c.Name)
		}
		if got, ok := LookupControlCode(c.Name); !ok || got != c.Code {
			t.Errorf("Lookup(%q) = %x, %v", c.Name, got, ok)
		}
	}
	// What petcat -2 prints for a byte is something the tokenizer reads back.
	for b := 0; b < 256; b++ {
		name, ok := ControlName(byte(b))
		if !ok {
			continue
		}
		if got, found := LookupControlCode(name); !found || got != byte(b) {
			t.Errorf("listing name %q of $%02x does not read back (%x, %v)", name, b, got, found)
		}
	}
	if len(controlCodes) != 201 {
		t.Errorf("expected the 201 names of petcat 3.10, got %d", len(controlCodes))
	}
}

// TestControlTableMatchesPetcat runs every name through petcat.
func TestControlTableMatchesPetcat(t *testing.T) {
	petcat := petcatPath(t)
	for _, c := range controlCodes {
		src := []byte("10 \"{" + c.Name + "}\"\n")
		want, ok := runPetcat(t, petcat, src)
		if !ok {
			t.Errorf("petcat rejects {%s}", c.Name)
			continue
		}
		got, _, _ := Tokenize(src, Options{})
		if !bytes.Equal(got, want) || want[len(want)-5] != c.Code {
			t.Errorf("{%s}: got % x, petcat % x, table %02x", c.Name, got, want, c.Code)
		}
	}
	// And nothing petcat reads is missing: all $xx forms.
	for b := 1; b < 256; b++ {
		src := []byte("10 \"{$" + string("0123456789abcdef"[b>>4]) + string("0123456789abcdef"[b&15]) + "}\"\n")
		want, ok := runPetcat(t, petcat, src)
		got, _, _ := Tokenize(src, Options{})
		if !ok || !bytes.Equal(got, want) {
			t.Errorf("%s: got % x, petcat % x", src, got, want)
		}
	}
}
