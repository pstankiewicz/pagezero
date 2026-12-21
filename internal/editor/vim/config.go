package vim

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/fsutil"
)

// The configuration of the Vim mode: vim.toml next to settings.toml, and
// optionally a .vimrc it names, of which only options, mappings and the
// leader are read (no Vimscript runs).
//
//	leader = ","
//	set = ["ignorecase", "smartcase", "shiftwidth=4", "relativenumber"]
//	nnoremap = ["<Leader>b :build<CR>", "Y y$"]
//	inoremap = ["jk <Esc>"]
//	vimrc = "~/.vimrc"
//	ide_keys = ["ctrl+p", "ctrl+f"]

// ConfigProblem is something wrong in vim.toml or the .vimrc it names. The
// window shows it translated: Msg says what (MsgUnknownOption with the
// option, MsgUnknownKey with the key ...), Key is the vim.toml key or the
// command ("set", "nnoremap") and Line the line of the .vimrc.
type ConfigProblem struct {
	Vimrc bool
	Line  int
	Key   string
	Msg   Msg
}

func problem(vimrc bool, line int, key string, id MsgID, s string) ConfigProblem {
	return ConfigProblem{Vimrc: vimrc, Line: line, Key: clip(key, 40), Msg: Msg{ID: id, S: clip(s, 80)}}
}

// Config is vim.toml.
type Config struct {
	Leader string   `toml:"leader"`
	Set    []string `toml:"set"`
	// The mappings, one "lhs rhs" per entry, by the command that makes them.
	Map      []string `toml:"map"`
	Noremap  []string `toml:"noremap"`
	Nmap     []string `toml:"nmap"`
	Nnoremap []string `toml:"nnoremap"`
	Vmap     []string `toml:"vmap"`
	Vnoremap []string `toml:"vnoremap"`
	Xmap     []string `toml:"xmap"`
	Xnoremap []string `toml:"xnoremap"`
	Omap     []string `toml:"omap"`
	Onoremap []string `toml:"onoremap"`
	Imap     []string `toml:"imap"`
	Inoremap []string `toml:"inoremap"`
	Cmap     []string `toml:"cmap"`
	Cnoremap []string `toml:"cnoremap"`
	// Vimrc is a .vimrc to read options and mappings from ("~/" is the home
	// directory). It is read before the rest of this file, which wins.
	Vimrc string `toml:"vimrc"`
	// IDEKeys are the Ctrl keys ("ctrl+p") Vim hands to the IDE, in every
	// mode: the IDE's command runs instead of Vim's key.
	IDEKeys []string `toml:"ide_keys"`
}

// maxIDEKeys bounds the entries of ide_keys read (there are 26 letters).
const maxIDEKeys = 64

// ParseIDEKey reads "ctrl+p" (also "ctrl-p", any case, spaces around) and
// returns the letter, 'A' to 'Z'.
func ParseIDEKey(s string) (byte, bool) {
	s = strings.ToLower(strings.TrimSpace(clip(s, 32)))
	if len(s) != 6 || !strings.HasPrefix(s, "ctrl") || (s[4] != '+' && s[4] != '-') {
		return 0, false
	}
	if c := s[5]; c >= 'a' && c <= 'z' {
		return c - 'a' + 'A', true
	}
	return 0, false
}

// PassesToIDE reports whether Ctrl with the letter (a key name, "P") is one
// ide_keys hands to the IDE.
func (sh *Shared) PassesToIDE(name string) bool {
	return sh != nil && len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z' && sh.ideKeys[name[0]-'A']
}

const (
	configName = "vim.toml"
	// MaxConfigSize bounds vim.toml and the .vimrc read.
	MaxConfigSize = 1 << 20
	// maxConfigLines bounds the lines of a .vimrc and the entries of vim.toml.
	maxConfigLines = 20000
	// maxConfigLine bounds one line.
	maxConfigLine = 8192
)

// ConfigPaths returns where vim.toml is looked for, in this order: dir (the
// PageZero config folder, next to settings.toml; "" for none), then
// ~/.config/pagezero/vim.toml, the path the spec names, on every OS.
func ConfigPaths(dir string) []string {
	var paths []string
	if dir != "" {
		paths = append(paths, filepath.Join(dir, configName))
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".config", "pagezero", configName)
		if len(paths) == 0 || paths[0] != p {
			paths = append(paths, p)
		}
	}
	return paths
}

// FindConfig returns the first of paths that exists, "" when none does.
func FindConfig(paths []string) string {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// readCapped reads a file of at most MaxConfigSize bytes.
func readCapped(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxConfigSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxConfigSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, MaxConfigSize)
	}
	return data, nil
}

// ParseConfig decodes vim.toml. Unknown keys are problems, not errors.
func ParseConfig(data []byte) (Config, []ConfigProblem, error) {
	var c Config
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&c)
	if err != nil {
		return Config{}, nil, fmt.Errorf("vim.toml: %w", err)
	}
	var problems []ConfigProblem
	for _, k := range md.Undecoded() {
		problems = append(problems, problem(false, 0, k.String(), MsgUnknownKey, k.String()))
	}
	return c, problems, nil
}

// LoadConfig reads vim.toml at path (none: the defaults) and applies it,
// with the .vimrc it names, to sh. It returns the problems found; an error
// means the file could not be read or parsed at all.
func (sh *Shared) LoadConfig(path string) ([]ConfigProblem, error) {
	data, err := readCapped(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("vim: %w", err)
	}
	c, problems, err := ParseConfig(data)
	if err != nil {
		return nil, err
	}
	if c.Vimrc != "" {
		p := expandHome(c.Vimrc)
		rc, err := readCapped(p)
		if err != nil {
			problems = append(problems, problem(true, 0, "vimrc", MsgVimrcUnreadable, c.Vimrc))
		} else {
			problems = append(problems, sh.SourceVimrc(rc)...)
		}
	}
	return append(problems, sh.ApplyConfig(c)...), nil
}

// expandHome turns a leading "~/" (or "~\") into the home directory.
func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[min(len(p), 2):])
		}
	}
	return p
}

// ApplyConfig applies the settings of vim.toml (not the .vimrc it names).
func (sh *Shared) ApplyConfig(c Config) []ConfigProblem {
	var problems []ConfigProblem
	add := func(key, item string, id MsgID, arg string) {
		if len(problems) < maxConfigLines {
			if arg == "" {
				arg = item
			}
			problems = append(problems, problem(false, 0, key, id, arg))
		}
	}
	if c.Leader != "" {
		if len(c.Leader) > 16 {
			add("leader", c.Leader, MsgInvalidArgument, "")
		} else {
			sh.Opt.Leader = c.Leader
		}
	}
	if c.IDEKeys != nil {
		sh.ideKeys = [26]bool{}
	}
	for i, s := range c.IDEKeys {
		if i >= maxIDEKeys {
			add("ide_keys", s, MsgTooManyLines, "")
			break
		}
		if l, ok := ParseIDEKey(s); ok {
			sh.ideKeys[l-'A'] = true
		} else {
			add("ide_keys", s, MsgInvalidArgument, "")
		}
	}
	n := 0
	for _, s := range c.Set {
		if n++; n > maxConfigLines {
			break
		}
		for _, a := range setArgs(clip(s, maxConfigLine)) {
			if _, err := sh.Opt.set(a); err != nil {
				add("set", s, err.id, err.arg)
			}
		}
	}
	for _, mc := range []struct {
		name string
		list []string
	}{
		{"map", c.Map}, {"noremap", c.Noremap}, {"nmap", c.Nmap}, {"nnoremap", c.Nnoremap},
		{"vmap", c.Vmap}, {"vnoremap", c.Vnoremap}, {"xmap", c.Xmap}, {"xnoremap", c.Xnoremap},
		{"omap", c.Omap}, {"onoremap", c.Onoremap}, {"imap", c.Imap}, {"inoremap", c.Inoremap},
		{"cmap", c.Cmap}, {"cnoremap", c.Cnoremap},
	} {
		for _, s := range mc.list {
			if n++; n > maxConfigLines {
				break
			}
			s = strings.TrimSpace(clip(s, maxConfigLine))
			if lhs, rhs := splitMapArg(s); lhs == "" || rhs == "" {
				add(mc.name, s, MsgArgRequired, "")
				continue
			}
			if _, _, err := sh.mapCmd(mc.name, false, s); err != nil {
				add(mc.name, s, err.id, err.arg)
			}
		}
	}
	return problems
}

// SourceVimrc reads the options, mappings and leader of a .vimrc. Every
// other command (Vimscript, autocommands, plugins ...) is skipped, with the
// blocks of if, function, for, while, try and augroup. Options Vim has and
// PageZero does not are ignored. It is linear in the text.
func (sh *Shared) SourceVimrc(data []byte) []ConfigProblem {
	if len(data) > MaxConfigSize {
		data = data[:MaxConfigSize]
	}
	var problems []ConfigProblem
	depth := 0
	var lines []string
	for i, raw := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if i >= maxConfigLines {
			problems = append(problems, problem(true, i+1, "vimrc", MsgTooManyLines, ""))
			break
		}
		l := strings.TrimSpace(raw)
		// A line starting with a backslash continues the one before.
		if strings.HasPrefix(l, `\`) && len(lines) > 0 {
			if len(lines[len(lines)-1])+len(l) <= maxConfigLine {
				lines[len(lines)-1] += l[1:]
			}
			continue
		}
		lines = append(lines, clip(l, maxConfigLine))
	}
	for n, l := range lines {
		if l == "" || l[0] == '"' {
			continue
		}
		name := l
		if i := strings.IndexAny(l, " \t!|"); i >= 0 {
			name = l[:i]
		}
		name = strings.TrimLeft(name, ":")
		switch name {
		case "if", "fu", "fun", "func", "function", "for", "wh", "while", "try":
			depth++
			continue
		case "en", "endif", "endf", "endfu", "endfun", "endfunc", "endfunction", "endfo", "endfor",
			"endw", "endwhile", "endt", "endtry":
			depth = max(depth-1, 0)
			continue
		case "aug", "augroup":
			if strings.EqualFold(strings.TrimSpace(l[len(name):]), "END") {
				depth = max(depth-1, 0)
			} else {
				depth++
			}
			continue
		}
		if depth > 0 {
			continue
		}
		for _, p := range sh.sourceLine(l) {
			p.Vimrc, p.Line = true, n+1
			problems = append(problems, p)
		}
	}
	return problems
}

// sourceLine runs the commands of one .vimrc line that PageZero reads.
func (sh *Shared) sourceLine(l string) []ConfigProblem {
	var problems []ConfigProblem
	for l != "" {
		l = strings.TrimLeft(l, " \t:")
		if l == "" || l[0] == '"' {
			break
		}
		i := 0
		for i < len(l) && (l[i] >= 'a' && l[i] <= 'z' || l[i] >= 'A' && l[i] <= 'Z') {
			i++
		}
		typed := l[:i]
		rest := l[i:]
		bang := false
		if strings.HasPrefix(rest, "!") {
			bang, rest = true, rest[1:]
		}
		arg, next := splitBar(rest)
		l = next
		name, ok := lookupEx(typed)
		if !ok {
			continue
		}
		switch {
		case name == "set" || name == "setlocal" || name == "setglobal":
			for _, a := range setArgs(arg) {
				if _, err := sh.Opt.set(a); err != nil && err.id != MsgUnknownOption {
					problems = append(problems, problem(true, 0, "set", err.id, err.arg))
				}
			}
		case name == "let":
			k, v, found := strings.Cut(arg, "=")
			k = strings.TrimSpace(k)
			if !found || k != "mapleader" && k != "g:mapleader" {
				continue
			}
			if s, ok := vimString(strings.TrimSpace(v)); ok && s != "" && len(s) <= 16 {
				sh.Opt.Leader = s
			} else {
				problems = append(problems, problem(true, 0, "let", MsgInvalidArgument, k))
			}
		default:
			if _, ok := mapCmds[name]; !ok {
				continue
			}
			arg = strings.TrimSpace(arg)
			if lhs, rhs := splitMapArg(arg); lhs == "" || rhs == "" {
				continue // a listing
			}
			if _, _, err := sh.mapCmd(name, bang, arg); err != nil && err.id != MsgNotSupported {
				problems = append(problems, problem(true, 0, typed, err.id, arg))
			}
		}
	}
	return problems
}

// splitBar splits a command line at the first "|" that is not escaped.
func splitBar(s string) (arg, rest string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', 0x16:
			i++
		case '|':
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}
