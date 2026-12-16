package snippet

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustBody(t *testing.T, s string) *Template {
	t.Helper()
	tpl, err := ParseBody(s)
	if err != nil {
		t.Fatalf("ParseBody(%q): %v", s, err)
	}
	return tpl
}

func TestBodyPlain(t *testing.T) {
	tpl := mustBody(t, "lda #1\nsta $$d020")
	if tpl.Text != "lda #1\nsta $d020" {
		t.Fatalf("text %q", tpl.Text)
	}
	// Only the implicit final stop, at the end.
	if len(tpl.Stops) != 1 || tpl.Stops[0].N != 0 || tpl.Stops[0].Ranges[0] != (Range{len(tpl.Text), len(tpl.Text)}) {
		t.Fatalf("stops %+v", tpl.Stops)
	}
}

func TestBodyStops(t *testing.T) {
	tpl := mustBody(t, "a $1 b ${2:def} c ${3|x,y,z|} d $0 e")
	if tpl.Text != "a  b def c x d  e" {
		t.Fatalf("text %q", tpl.Text)
	}
	if len(tpl.Stops) != 4 {
		t.Fatalf("stops %+v", tpl.Stops)
	}
	for i, n := range []int{1, 2, 3, 0} {
		if tpl.Stops[i].N != n {
			t.Fatalf("stop %d is %d", i, tpl.Stops[i].N)
		}
	}
	r := tpl.Stops[1].Ranges[0]
	if tpl.Text[r.Start:r.End] != "def" {
		t.Fatalf("default range %q", tpl.Text[r.Start:r.End])
	}
	c := tpl.Stops[2]
	if len(c.Choices) != 3 || c.Choices[2] != "z" || tpl.Text[c.Ranges[0].Start:c.Ranges[0].End] != "x" {
		t.Fatalf("choices %+v", c)
	}
	if z := tpl.Stops[3].Ranges[0]; z.Start != z.End || tpl.Text[:z.Start] != "a  b def c x d " {
		t.Fatalf("final %+v", z)
	}
}

func TestBodyHexIsText(t *testing.T) {
	for _, body := range []string{"lda $20", "sta $0400,x", "and #$1A", "sta $D020", "lda $02", "jmp $1000", "x $12"} {
		tpl := mustBody(t, body)
		if tpl.Text != body || len(tpl.Stops) != 1 {
			t.Errorf("%q became %q with %d stops", body, tpl.Text, len(tpl.Stops))
		}
	}
	for body, n := range map[string]int{"a $1 b": 2, "a $1,x": 2, "a $1": 2, "$1": 2, "$1\n": 2, "a $0 $1": 2, "${12} $1": 3} {
		if got := len(mustBody(t, body).Stops); got != n {
			t.Errorf("%q has %d stops, want %d", body, got, n)
		}
	}
	tpl := mustBody(t, "sta $0400,x\nlda #$1 $0")
	if tpl.Text != "sta $0400,x\nlda # " {
		t.Errorf("text %q", tpl.Text)
	}
	if got := mustBody(t, "${12:x}").Stops[0].N; got != 12 {
		t.Errorf("stop %d", got)
	}
}

func TestBodyMirrorsShareDefault(t *testing.T) {
	// The first default wins and every place gets it, also one before it.
	tpl := mustBody(t, "$1-${1:foo}-${1}")
	if tpl.Text != "foo-foo-foo" {
		t.Fatalf("text %q", tpl.Text)
	}
	if len(tpl.Stops) != 2 || len(tpl.Stops[0].Ranges) != 3 {
		t.Fatalf("stops %+v", tpl.Stops)
	}
	for _, r := range tpl.Stops[0].Ranges {
		if tpl.Text[r.Start:r.End] != "foo" {
			t.Fatalf("range %+v", r)
		}
	}
}

func TestBodyOrder(t *testing.T) {
	tpl := mustBody(t, "$3 $1 $0 $2")
	var ns []int
	for _, s := range tpl.Stops {
		ns = append(ns, s.N)
	}
	if len(ns) != 4 || ns[0] != 1 || ns[1] != 2 || ns[2] != 3 || ns[3] != 0 {
		t.Fatalf("order %v", ns)
	}
}

func TestBodyEscapes(t *testing.T) {
	tpl := mustBody(t, `a$$1 \$2 \\ ${1:x\}y} ${2|a\,b,c\|d|} $d020 $ $x`)
	want := `a$1 $2 \ x}y a,b $d020 $ $x`
	if tpl.Text != want {
		t.Fatalf("text %q want %q", tpl.Text, want)
	}
	if got := tpl.Stops[1].Choices; len(got) != 2 || got[0] != "a,b" || got[1] != "c|d" {
		t.Fatalf("choices %q", got)
	}
}

func TestBodyCRLF(t *testing.T) {
	tpl := mustBody(t, "a\r\nb\rc")
	if tpl.Text != "a\nb\nc" {
		t.Fatalf("text %q", tpl.Text)
	}
}

func TestBodyErrors(t *testing.T) {
	cases := map[string]string{
		"${x}":            "expect_number",
		"a ${1":           "missing_brace",
		"a ${1:abc":       "missing_brace",
		"${1|a|b|}":       "choice_end",
		"${1|a,b}":        "missing_choice_end",
		"${1|a,b":         "missing_choice_end",
		"${1:a$2}":        "nested",
		"${1;}":           "after_number",
		"${1000}":         "number",
		"line\nline ${1x": "after_number",
	}
	for body, code := range cases {
		_, err := ParseBody(body)
		var eb *ErrBody
		if !errors.As(err, &eb) {
			t.Errorf("%q: error %v", body, err)
			continue
		}
		if eb.Code != code {
			t.Errorf("%q: code %q want %q", body, eb.Code, code)
		}
	}
	_, err := ParseBody("ab\ncd ${1x")
	var eb *ErrBody
	if !errors.As(err, &eb) || eb.Line != 2 || eb.Col != 7 {
		t.Errorf("position %+v", eb)
	}
}

func TestBodyCaps(t *testing.T) {
	if _, err := ParseBody(strings.Repeat("a", MaxBody+1)); err == nil {
		t.Error("a long body was accepted")
	}
	if _, err := ParseBody(strings.Repeat("$1", MaxPlaceRefs+1)); err == nil {
		t.Error("too many tab stops were accepted")
	}
	if _, err := ParseBody(strings.Repeat("$1", MaxPlaceRefs)); err != nil {
		t.Error(err)
	}
	// Linear: a long body of dollar signs and braces is quick.
	if _, err := ParseBody(strings.Repeat("${", 4000)); err == nil {
		t.Error("expected an error")
	}
}

func TestParseFile(t *testing.T) {
	src := `# comment
[[snippet]]
prefix = "a"
name = "Alpha"
body = "x $1"

[[snippet]]
prefix = "bad word"
body = "x"

[[snippet]]   # trailing comment
prefix = "c"
body = ["l1", "l2 ${1:d}"]
extra = 1

[[snippet]]
prefix = "d"
body = "${1"
`
	sn, issues := ParseFile("f.toml", []byte(src), User)
	if len(sn) != 2 || sn[0].Prefix != "a" || sn[1].Prefix != "c" {
		t.Fatalf("snippets %+v", sn)
	}
	if sn[1].Tpl.Text != "l1\nl2 d" || sn[0].Line != 2 || sn[1].Line != 11 || sn[0].Source != User {
		t.Fatalf("snippet %+v", sn[1])
	}
	want := map[string]int{"snip_bad_prefix": 7, "snip_unknown_key": 11, "snip_body_missing_brace": 16}
	got := map[string]int{}
	for _, is := range issues {
		got[is.Key] = is.Line
	}
	for k, l := range want {
		if got[k] != l {
			t.Errorf("issue %s at %d, want %d (all %+v)", k, got[k], l, issues)
		}
	}
}

func TestParseFileCRLFAndBOM(t *testing.T) {
	src := "\xef\xbb\xbf[[snippet]]\r\nprefix = \"m\"\r\nbody = \"\"\"\r\na\r\nb\r\n\"\"\"\r\n"
	sn, issues := ParseFile("f.toml", []byte(src), User)
	if len(issues) != 0 || len(sn) != 1 {
		t.Fatalf("%+v %+v", sn, issues)
	}
	if sn[0].Tpl.Text != "a\nb" {
		t.Fatalf("text %q", sn[0].Tpl.Text)
	}
}

func TestParseFileErrors(t *testing.T) {
	_, issues := ParseFile("f.toml", []byte("[[snippet]]\nprefix = \"a\"\nbody = \n"), User)
	if len(issues) != 1 || issues[0].Key != "snip_toml" || issues[0].Line != 3 {
		t.Fatalf("%+v", issues)
	}
	_, issues = ParseFile("f.toml", []byte(strings.Repeat("#", MaxFile+1)), User)
	if len(issues) != 1 || issues[0].Key != "snip_too_big" {
		t.Fatalf("%+v", issues)
	}
	var sb strings.Builder
	for i := 0; i <= MaxSnippets; i++ {
		sb.WriteString("[[snippet]]\nprefix = \"p\"\nbody = \"x\"\n")
	}
	_, issues = ParseFile("f.toml", []byte(sb.String()), User)
	if len(issues) != 1 || issues[0].Key != "snip_too_many" {
		t.Fatalf("%+v", issues)
	}
	_, issues = ParseFile("f.toml", []byte("[[snippet]]\nbody = \"x\"\n"), User)
	if len(issues) != 1 || issues[0].Key != "snip_no_prefix" {
		t.Fatalf("%+v", issues)
	}
	_, issues = ParseFile("f.toml", []byte("[[snippet]]\nprefix = \"x\"\n"), User)
	if len(issues) != 1 || issues[0].Key != "snip_no_body" {
		t.Fatalf("%+v", issues)
	}
	_, issues = ParseFile("f.toml", []byte("[[snippet]]\nprefix = 5\nbody = \"x\"\n"), User)
	if len(issues) != 1 || issues[0].Key != "snip_not_text" {
		t.Fatalf("%+v", issues)
	}
}

func TestBuiltinParse(t *testing.T) {
	for name, data := range map[string]string{"asm": "builtin/asm.toml", "basic": "builtin/basic.toml"} {
		b, err := builtinFS.ReadFile(data)
		if err != nil {
			t.Fatal(err)
		}
		sn, issues := ParseFile(data, b, Builtin)
		if len(issues) != 0 || len(sn) == 0 {
			t.Errorf("%s: %+v %+v", name, sn, issues)
		}
	}
	f := BuiltinFiles()
	if len(f["asm"]) < 2 || len(f["basic"]) < 1 {
		t.Fatalf("%v", f)
	}
}

func TestSetOverrides(t *testing.T) {
	mk := func(src Source, prefix, name string) Snippet {
		return Snippet{Prefix: prefix, Name: name, Source: src, Tpl: &Template{}}
	}
	s := &Set{
		Builtin: Files{"asm": {mk(Builtin, "loop", "b"), mk(Builtin, "irq", "b")}},
		User:    Files{AllName: {mk(User, "loop", "ua")}, "asm": {mk(User, "irq", "u")}},
		Project: Files{"asm": {mk(Project, "loop", "p")}, "basic": {mk(Project, "zz", "p")}},
	}
	got := map[string]string{}
	for _, sn := range s.For("asm") {
		got[sn.Prefix] = sn.Name
	}
	if len(got) != 2 || got["loop"] != "p" || got["irq"] != "u" {
		t.Fatalf("%v", got)
	}
	if n := len(s.For("basic")); n != 2 { // loop of the user's all.toml and zz of the project
		t.Fatalf("basic has %d", n)
	}
	if s.Count("asm") != 2 || (*Set)(nil).For("asm") != nil {
		t.Fatal("count")
	}
}

func TestReadDir(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ASM.toml", "[[snippet]]\nprefix = \"a\"\nbody = \"x\"\n")
	write("all.toml", "[[snippet]]\nprefix = \"b\"\nbody = \"y\"\n")
	write("broken.toml", "[[snippet\n")
	write("notes.txt", "ignored")
	write("big.toml", strings.Repeat("#", MaxFile+1))
	files, issues := ReadDir(dir, User, "", func(b string) string { return "snippets/" + b })
	if len(files["asm"]) != 1 || len(files["all"]) != 1 {
		t.Fatalf("%v", files)
	}
	keys := map[string]string{}
	for _, is := range issues {
		keys[is.File] = is.Key
	}
	if keys["snippets/broken.toml"] != "snip_toml" || keys["snippets/big.toml"] != "snip_too_big" || len(issues) != 2 {
		t.Fatalf("%+v", issues)
	}
	if f, is := ReadDir(filepath.Join(dir, "missing"), User, "", nil); f != nil || is != nil {
		t.Fatal("a missing folder is not an error")
	}
}

func TestReadDirStaysInProject(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "a.toml"), []byte("[[snippet]]\nprefix = \"a\"\nbody = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".pagezero", "snippets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "a.toml"), filepath.Join(dir, "a.toml")); err != nil {
		t.Skip("no symbolic links")
	}
	files, _ := ReadDir(dir, Project, root, func(b string) string { return b })
	if len(files) != 0 {
		t.Fatalf("a link out of the project was read: %v", files)
	}
}
