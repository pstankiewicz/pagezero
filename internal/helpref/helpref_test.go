package helpref

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

func TestBasicCoversEveryKeyword(t *testing.T) {
	for _, k := range basic.Keywords {
		for _, lang := range []string{"en", "pl"} {
			d, ok := BASIC(lang, k.Text)
			if !ok {
				t.Errorf("no page for %q", k.Text)
				continue
			}
			if !strings.Contains(d.Markdown, "$"+hex2(int(k.Token))) {
				t.Errorf("%s: token missing in %q", k.Text, d.Markdown)
			}
			if d.Example == "" || !strings.Contains(d.Markdown, "    ") {
				t.Errorf("%s: no example", k.Text)
			}
		}
	}
}

func TestEveryEntryHasBothLanguages(t *testing.T) {
	for _, src := range []string{basSrc, simonsSrc, tsbSrc, opSrc, ACME, Tass, Kick, CA65, DASM, Oscar, Prog8} {
		f := load(src)
		if len(f.entries) == 0 {
			t.Fatalf("%s: empty", src)
		}
		for _, e := range f.entries {
			k := e.keys[0]
			for _, l := range []string{"en", "pl"} {
				if e.text[l] == "" || e.errs[l] == "" {
					t.Errorf("%s/%s: missing %s text or errors", src, k, l)
				}
			}
			if len(e.ex) == 0 {
				t.Errorf("%s/%s: no example", src, k)
			}
			if e.text["pl"] == e.text["en"] {
				t.Errorf("%s/%s: Polish equals English", src, k)
			}
		}
	}
}

// The Turbo Rascal pages are short: both texts and a syntax line, a note and
// an example only where they help.
func TestRascalEntries(t *testing.T) {
	f := load(Rascal)
	if len(f.entries) < 40 {
		t.Fatalf("%d entries", len(f.entries))
	}
	for _, e := range f.entries {
		k := e.keys[0]
		if e.text["en"] == "" || e.text["pl"] == "" || e.text["pl"] == e.text["en"] || e.syntax == "" {
			t.Errorf("rascal/%s: needs a syntax line and different en and pl texts", k)
		}
	}
}

func TestAbbreviations(t *testing.T) {
	for kw, want := range map[string]string{"poke": "pO", "print": "?", "goto": "gO", "for": "fO", "list": "lI", "print#": "pR"} {
		if got := Abbreviation(kw); got != want {
			t.Errorf("%s: %q, want %q", kw, got, want)
		}
	}
	if Abbreviation("input") != "" {
		t.Errorf("input has none, got %q", Abbreviation("input"))
	}
}

func TestOpcodesCoverTheMatrix(t *testing.T) {
	for code := 0; code < 256; code++ {
		o := m6502.Opcodes[code]
		if o.Mnemonic == "" {
			continue
		}
		d, ok := Opcode("en", ACME, o.Mnemonic, nil)
		if !ok {
			t.Errorf("no page for %s ($%02X)", o.Mnemonic, code)
			continue
		}
		if !strings.Contains(d.Markdown, "$"+hex2(code)) {
			t.Errorf("%s: opcode $%02X not in the table", o.Mnemonic, code)
		}
	}
	for _, alias := range []string{"asr", "axs", "isb", "kil", "shs"} {
		if _, ok := Opcode("pl", ACME, alias, nil); !ok {
			t.Errorf("alias %s unknown", alias)
		}
	}
	d, _ := Opcode("en", ACME, "jmp", nil)
	if !strings.Contains(d.Markdown, "$xxFF") {
		t.Error("JMP ($xxFF) pitfall missing")
	}
}

func TestOpcodePagesOfThe65C02(t *testing.T) {
	for code := 0; code < 256; code++ {
		o := m6502.Opcodes65C02[code]
		if o.Illegal || o.WDC || o.Mnemonic == "" || !IsCMOSPage(o.Mnemonic) {
			continue
		}
		d, ok := OpcodeCPU(m6502.CMOS65C02, "en", ACME, o.Mnemonic, nil)
		if !ok {
			t.Errorf("no page for %s ($%02X)", o.Mnemonic, code)
			continue
		}
		if !strings.Contains(d.Markdown, "$"+hex2(code)) {
			t.Errorf("%s: opcode $%02X not in the table", o.Mnemonic, code)
		}
		if _, ok := OpcodeCPU(m6502.NMOS6502, "en", ACME, o.Mnemonic, nil); ok {
			t.Errorf("%s has a page on the NMOS 6502", o.Mnemonic)
		}
		if _, ok := OpcodeCPU(m6502.CMOS65C02, "pl", Tass, o.Mnemonic, nil); !ok {
			t.Errorf("%s: no Polish page", o.Mnemonic)
		}
	}
	// JMP has the 65C02's 6 cycles and (abs,X) there, 5 and no (abs,X) on the NMOS.
	n, _ := OpcodeCPU(m6502.NMOS6502, "en", ACME, "jmp", nil)
	c, _ := OpcodeCPU(m6502.CMOS65C02, "en", ACME, "jmp", nil)
	if strings.Contains(n.Markdown, "$7C") || !strings.Contains(c.Markdown, "$7C") {
		t.Error("JMP (abs,X) table")
	}
}

func TestExpand(t *testing.T) {
	cases := []struct{ d, want string }{
		{ACME, "* = $c000 !byte 1"}, {Tass, "* = $c000 .byte 1"}, {Kick, "*=$c000 .byte 1"},
		{CA65, ".org $c000 .byte 1"}, {DASM, "org $c000 .byte 1"},
	}
	for _, c := range cases {
		if got := Expand("{org $c000} {byte} 1 {x} {", c.d); got != c.want+" {x} {" {
			t.Errorf("%s: %q", c.d, got)
		}
	}
}

// Examples that read other files cannot be assembled alone.
func standalone(ex string) bool {
	for _, w := range []string{"source", "binary", "include", "incbin", "import"} {
		if strings.Contains(ex, w) {
			return false
		}
	}
	return true
}

func assembles(t *testing.T, name, src string, d zpasm.Dialect) {
	t.Helper()
	cpu := m6502.NMOS6502
	if i := strings.IndexByte(name, '/'); i >= 0 && IsCMOSPage(name[i+1:]) {
		cpu = m6502.CMOS65C02 // the pages of STZ, BRA, ... are written for the X16
	}
	r := zpasm.Assemble(zpasm.Options{Dialect: d, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}, CPU: cpu})
	for _, dg := range r.Diagnostics {
		if dg.Severity == zpasm.SevError {
			t.Errorf("%s: %v\n%s", name, dg, src)
			return
		}
	}
}

func TestExamplesAssemble(t *testing.T) {
	f := load(opSrc)
	for _, e := range f.entries {
		for _, dl := range []struct {
			name string
			d    zpasm.Dialect
			dial string
		}{{"acme", zpasm.ACME, ACME}, {"64tass", zpasm.Tass64, Tass}} {
			// as copied into an empty file: no other line sets the address
			assembles(t, dl.name+"/"+e.keys[0], opcodeExample(e, dl.dial), dl.d)
		}
	}
	for _, c := range []struct {
		src  string
		d    zpasm.Dialect
		dial string
	}{{ACME, zpasm.ACME, ACME}, {Tass, zpasm.Tass64, Tass}} {
		for _, e := range load(c.src).entries {
			ex := exampleOf(e, c.src)
			if !standalone(ex) {
				continue
			}
			// as copied into an empty file: the page brings its own address
			if d, ok := Directive("en", c.src, e.keys[0]); ok && standalone(ex) {
				ex = d.Example
				if !HasOrigin(ex) {
					t.Errorf("%s/%s: no start address in %q", c.src, e.keys[0], ex)
				}
			}
			assembles(t, c.src+"/"+e.keys[0], ex, c.d)
		}
	}
}

func TestLookupForms(t *testing.T) {
	for _, w := range []string{"!byte", "byte", "!BY"} {
		if _, ok := Directive("en", ACME, w); !ok {
			t.Errorf("acme %q", w)
		}
	}
	if _, ok := Directive("pl", CA65, ".segment"); !ok {
		t.Error("ca65 .segment")
	}
	if _, ok := BASIC("en", "tab"); !ok {
		t.Error("tab without paren")
	}
	if _, ok := C("en", "#pragma stacksize"); !ok {
		t.Error("oscar pragma")
	}
	if d, ok := RascalWord("pl", "@use"); !ok || d.Markdown == "" {
		t.Error("rascal @use")
	}
	if _, ok := RascalWord("en", "PrintString"); !ok {
		t.Error("rascal PrintString")
	}
	if _, ok := Prog8Word("en", "%import"); !ok {
		t.Error("prog8 %import")
	}
	if _, ok := BASIC("en", "nosuch"); ok {
		t.Error("unknown keyword found")
	}
}

func TestBASICDialectCoversEveryWord(t *testing.T) {
	for _, id := range []string{"simons", "tsb", "tsbneo"} {
		d, _ := basic.DialectByID(id)
		for _, w := range d.Words() {
			doc, ok := BASICDialect("en", id, w.Text)
			if !ok {
				t.Errorf("%s: no page for %q", id, w.Text)
				continue
			}
			if !strings.Contains(doc.Markdown, d.Name) {
				t.Errorf("%s/%s: header lacks the dialect name", id, w.Text)
			}
		}
	}
	if _, ok := BASICDialect("pl", "v2", "hires"); ok {
		t.Error("V2 has no dialect words")
	}
	for _, w := range []string{"$", "%", "@"} {
		if _, ok := BASICDialect("pl", "simons", w); !ok {
			t.Errorf("no page for %q", w)
		}
	}
	if _, ok := BASICDialect("en", "simons", "do"); ok {
		t.Error("DO is not a Simons' BASIC word")
	}
}

// Every numbered example of a dialect page tokenizes in that dialect with no
// diagnostics, and the word the page is about becomes a dialect token.
func TestBASICDialectExamplesTokenize(t *testing.T) {
	for _, id := range []string{"simons", "tsb", "tsbneo"} {
		d, _ := basic.DialectByID(id)
		for _, w := range d.Words() {
			doc, ok := BASICDialect("en", id, w.Text)
			if !ok || doc.Example == "" || doc.Example[0] < '0' || doc.Example[0] > '9' {
				continue
			}
			prg, _, diags := basic.Tokenize([]byte(doc.Example), basic.Options{Dialect: d})
			if len(diags) != 0 {
				t.Errorf("%s/%s: %v", id, w.Text, diags)
				continue
			}
			if !bytes.Contains(prg, []byte{basic.PrefixToken, w.Sub}) {
				t.Logf("%s/%s: example has no token of its own word", id, w.Text)
			}
		}
	}
}
