package vim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	dir := t.TempDir()
	rc := filepath.Join(dir, "vimrc")
	if err := os.WriteFile(rc, []byte(strings.Join([]string{
		`" A comment`,
		`set nocompatible`,
		`set ts=4 sw=4 | set expandtab`,
		`syntax on`,
		`let mapleader = ","`,
		`nnoremap <Leader>x dd`,
		`if has("gui_running")`,
		`  set sw=2`,
		`  nnoremap Q x`,
		`endif`,
		`function! Foo()`,
		`  set sw=3`,
		`endfunction`,
		`augroup foo`,
		`  autocmd!`,
		`augroup END`,
		`inoremap jk <Esc>`,
		`nnoremap <silent> <expr> Z x`,
		`call plug#begin()`,
		`set scrolloff=3`,
		`nmap Y`,
		`set sw=abc`,
		"nnoremap W w\r",
		`nnoremap L`,
		`    \ $`,
	}, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "vim.toml")
	toml := `
leader = ";"
set = ["ignorecase", "smartcase", "tabstop=8", "nosuch"]
nnoremap = ["<Leader>w :w<CR>", "H ^"]
inoremap = ["kj <Esc>"]
vimrc = '` + rc + `'
bogus = 1
`
	if err := os.WriteFile(path, []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	sh := NewShared()
	problems, err := sh.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	o := sh.Opt
	if o.TabStop != 8 || o.ShiftWidth != 4 || !o.ExpandTab || !o.IgnoreCase || !o.SmartCase || o.Leader != ";" {
		t.Fatalf("options %+v", o)
	}
	want := []ConfigProblem{
		{Vimrc: true, Line: 22, Key: "set", Msg: Msg{ID: MsgInvalidArgument, S: "sw=abc"}},
		{Key: "bogus", Msg: Msg{ID: MsgUnknownKey, S: "bogus"}},
		{Key: "set", Msg: Msg{ID: MsgUnknownOption, S: "nosuch"}},
	}
	if len(problems) != len(want) {
		t.Fatalf("problems %+v", problems)
	}
	for _, w := range want {
		found := false
		for _, p := range problems {
			found = found || p == w
		}
		if !found {
			t.Errorf("problems %+v lack %+v", problems, w)
		}
	}
	maps := sh.listMaps(mapNVO|mapIC, nil)
	for _, w := range []string{",x", ";w", "H", "jk", "kj", "W", "L"} {
		if !strings.Contains(maps, w) {
			t.Errorf("mappings %q lack %q", maps, w)
		}
	}
	if strings.Contains(maps, "Q") || strings.Contains(maps, "Z ") {
		t.Errorf("a mapping from a skipped block: %q", maps)
	}
	if !strings.Contains(maps, "L            * $") {
		t.Errorf("continuation line: %q", maps)
	}
}

func TestConfigMissing(t *testing.T) {
	sh := NewShared()
	problems, err := sh.LoadConfig(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil || len(problems) != 0 {
		t.Fatal(problems, err)
	}
}

// vim.toml is looked for in the config folder, then in ~/.config/pagezero.
func TestConfigPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfg := filepath.Join(t.TempDir(), "cfg")
	paths := ConfigPaths(cfg)
	fallback := filepath.Join(home, ".config", "pagezero", "vim.toml")
	if len(paths) != 2 || paths[0] != filepath.Join(cfg, "vim.toml") || paths[1] != fallback {
		t.Fatalf("paths %q", paths)
	}
	if got := FindConfig(paths); got != "" {
		t.Fatalf("found %q in empty folders", got)
	}
	if err := os.MkdirAll(filepath.Dir(fallback), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(fallback, []byte("leader = \",\"\n"), 0o644)
	if got := FindConfig(paths); got != fallback {
		t.Fatalf("found %q, want the fallback", got)
	}
	os.MkdirAll(cfg, 0o755)
	os.WriteFile(paths[0], nil, 0o644)
	if got := FindConfig(paths); got != paths[0] {
		t.Fatalf("found %q, want the config folder first", got)
	}
	if p := ConfigPaths(""); len(p) != 1 || p[0] != fallback {
		t.Fatalf("without a config folder: %q", p)
	}
}

func TestConfigBad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vim.toml")
	if err := os.WriteFile(path, []byte("set = [\"a\""), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewShared().LoadConfig(path); err == nil {
		t.Fatal("bad TOML accepted")
	}
	if err := os.WriteFile(path, []byte(`vimrc = "/no/such/vimrc"`), 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err := NewShared().LoadConfig(path)
	if err != nil || len(problems) != 1 || problems[0].Msg.ID != MsgVimrcUnreadable || !problems[0].Vimrc {
		t.Fatal(problems, err)
	}
}

func TestConfigMappingsWork(t *testing.T) {
	m, _ := newMachine(t, "|a\nb")
	m.sh.ApplyConfig(Config{Leader: ",", Nnoremap: []string{"<Leader>d dd"}})
	for _, k := range ParseKeys(",d", "") {
		m.Feed(k)
	}
	if got := marked(m); got != "|b" {
		t.Fatalf("%q", got)
	}
}

func TestSourceVimrcLinear(t *testing.T) {
	var b strings.Builder
	for b.Len() < MaxConfigSize-64 {
		b.WriteString("nnoremap x y | set ts=4 | if 1\n\\ endif\n")
	}
	sh := NewShared()
	start := time.Now()
	sh.SourceVimrc([]byte(b.String()))
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
	if len(sh.maps) != 1 {
		t.Fatalf("maps %d", len(sh.maps))
	}
}

func FuzzSourceVimrc(f *testing.F) {
	f.Add("set ts=4\nnnoremap x y\nlet mapleader=','\nif 1\nset sw=2\nendif\n")
	f.Add("map! a b|imap c d\n\\ e\naugroup x\naugroup END\n")
	f.Fuzz(func(t *testing.T, s string) {
		sh := NewShared()
		sh.SourceVimrc([]byte(s))
		if len(sh.maps) > maxMaps {
			t.Fatal("too many maps")
		}
	})
}
