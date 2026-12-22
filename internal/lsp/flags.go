package lsp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Compiler names understood by Toolchain.Kind; they are the IDs of the C
// compilers the build supports.
const (
	CC65    = "cc65"
	LLVMMOS = "llvm-mos"
	Oscar64 = "oscar64"
)

// Toolchain is what clangd needs to know to find the headers of the C
// compiler a file is built with. Everything comes from the user's settings
// and from the project's validated include folders; nothing is run.
type Toolchain struct {
	Kind string
	// Program is the compiler driver (cc65, mos-c64-clang, oscar64).
	Program string
	// CC65Home is cc65's data directory (it holds include/).
	CC65Home string
	// CC65Version is cc65's __CC65__ number (see CC65VersionNumber); 0 means
	// not known, and 0x320 (cc65 2.19) is assumed.
	CC65Version int
	// IncludeDirs are absolute header folders of the project, in order.
	IncludeDirs []string
	// Defines are numeric symbols of the build (-D name=value).
	Defines map[string]int64
}

// Flags returns the compiler arguments, without the program name and the
// file: header folders first, then the target's own headers and defines.
func (t Toolchain) Flags() []string {
	fl := []string{"-ffreestanding", "-Wno-unknown-pragmas"}
	for _, d := range t.IncludeDirs {
		fl = append(fl, "-I"+d)
	}
	names := make([]string, 0, len(t.Defines))
	for k := range t.Defines {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fl = append(fl, fmt.Sprintf("-D%s=%d", k, t.Defines[k]))
	}
	switch t.Kind {
	case CC65:
		fl = append(fl, "-std=gnu99", "-nostdinc")
		if t.CC65Home != "" {
			fl = append(fl, "-isystem", filepath.Join(t.CC65Home, "include"))
		}
		// cc65's predefined macros, and its keywords (__fastcall__, asm) defined
		// away so that clangd does not flag them.
		ver := t.CC65Version
		if ver <= 0 {
			ver = 0x320
		}
		fl = append(fl, fmt.Sprintf("-D__CC65__=0x%X", ver), "-D__C64__=1", "-D__CBM__=1", "-D__6502__=1",
			"-D__CC65_STD_C89__=1", "-D__CC65_STD_C99__=2", "-D__CC65_STD_CC65__=3", "-D__CC65_STD__=3",
			"-D__fastcall__=", "-D__cdecl__=", "-D__near__=", "-D__far__=", "-D__huge__=",
			"-D__asm__(...)=", "-Dasm(...)=", "-D__A__=0", "-D__AX__=0", "-D__EAX__=0",
			"-Wno-main-return-type",
			"-ferror-limit=0") // the errors that are hidden would otherwise stop clangd early
	case Oscar64:
		// oscar64's headers use a type name without its enum or struct tag
		// (VicMode in c64/vic.h, div_t in stdlib.h), which only C++ allows.
		fl = append(fl, "-x", "c++", "-std=gnu++17", "-nostdinc")
		if inc := oscar64Include(t.Program); inc != "" {
			fl = append(fl, "-isystem", inc)
		}
		fl = append(fl, "-D__OSCAR64__=1", "-D__C64__=1",
			"-D__native=", "-D__interrupt=", "-D__hwinterrupt=", "-D__striped=")
	case LLVMMOS:
		// The driver itself tells clangd its header folders (see Manager's
		// query-driver argument) but not its macros: the SDK's headers refuse
		// to compile without __C64__.
		fl = append(fl, "-std=gnu11", "-D__C64__=1", "-D__mos6502__=1", "-D__mos__=1")
	}
	return fl
}

// SystemDirs are the header folders of the toolchain itself (not the
// project's), where errors are known and not the user's to fix.
func (t Toolchain) SystemDirs() []string {
	switch t.Kind {
	case CC65:
		if t.CC65Home != "" {
			return []string{filepath.Join(t.CC65Home, "include")}
		}
	case Oscar64:
		if inc := oscar64Include(t.Program); inc != "" {
			return []string{inc}
		}
	}
	return nil
}

// Driver is the program name put in front of the arguments. For llvm-mos it
// is the real driver, so clangd can ask it for the target and its headers
// (when the manager allows that driver); the others use a plain "clang".
func (t Toolchain) Driver() string {
	if t.Kind == LLVMMOS && t.Program != "" {
		return t.Program
	}
	return "clang"
}

// oscar64Include finds the include folder of an oscar64 installation: next
// to the program or one level above it.
func oscar64Include(program string) string {
	if program == "" {
		return ""
	}
	dir := filepath.Dir(program)
	if real, err := filepath.EvalSymlinks(program); err == nil {
		dir = filepath.Dir(real)
	}
	for _, c := range []string{filepath.Join(dir, "include"), filepath.Join(filepath.Dir(dir), "include")} {
		if st, err := os.Stat(filepath.Join(c, "stdio.h")); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// Command is the compile command of one file, as clangd takes it.
type Command struct {
	Directory string   `json:"directory"`
	File      string   `json:"file"`
	Arguments []string `json:"arguments"`
}

// CommandFor builds the compile command of a file.
func (t Toolchain) CommandFor(file string) Command {
	args := append([]string{t.Driver()}, t.Flags()...)
	if strings.EqualFold(filepath.Ext(file), ".h") {
		if t.Kind == Oscar64 {
			args = append(args, "-x", "c++-header")
		} else {
			args = append(args, "-x", "c-header")
		}
	}
	args = append(args, file)
	return Command{Directory: filepath.Dir(file), File: file, Arguments: args}
}

// CacheDir returns the folder of PageZero's clangd files in the user's cache,
// so nothing is written into a project.
func CacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "pagezero", "clangd"), nil
}

// ProjectCacheDir returns the folder for the compile database of the project
// at root, inside CacheDir and keyed by a hash of the root: two IDE windows on
// two projects must not overwrite each other's compile_commands.json. Without
// a root (no project) the folder is keyed by the process.
func ProjectCacheDir(root string) (string, error) {
	base, err := CacheDir()
	if err != nil {
		return "", err
	}
	key := "pid-" + strconv.Itoa(os.Getpid())
	if root != "" {
		sum := sha256.Sum256([]byte(filepath.Clean(root)))
		key = "p-" + hex.EncodeToString(sum[:8])
	}
	return filepath.Join(base, key), nil
}

// maxPruneEntries bounds how many entries PruneCacheDirs looks at.
const maxPruneEntries = 500

// PruneCacheDirs removes the project folders of CacheDir (the ones
// ProjectCacheDir makes) that nothing has written to for maxAge, except keep,
// and the compile_commands.json an older version left in CacheDir itself. At
// most maxPruneEntries entries are looked at.
func PruneCacheDirs(keep string, maxAge time.Duration) {
	base, err := CacheDir()
	if err != nil {
		return
	}
	pruneDirs(base, keep, maxAge)
}

func pruneDirs(base, keep string, maxAge time.Duration) {
	_ = os.Remove(filepath.Join(base, "compile_commands.json"))
	f, err := os.Open(base)
	if err != nil {
		return
	}
	defer f.Close()
	ents, _ := f.ReadDir(maxPruneEntries)
	for _, e := range ents {
		name := e.Name()
		if !e.IsDir() || !(strings.HasPrefix(name, "p-") || strings.HasPrefix(name, "pid-")) {
			continue
		}
		path := filepath.Join(base, name)
		if path == keep {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > maxAge {
			_ = os.RemoveAll(path)
		}
	}
}

// WriteCompileCommands writes compile_commands.json for cmds into dir
// (created when needed) atomically.
func WriteCompileCommands(dir string, cmds []Command) error {
	if cmds == nil {
		cmds = []Command{}
	}
	data, err := json.MarshalIndent(cmds, "", " ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "compile_commands.json"), data)
}

// WriteCompileFlags writes compile_flags.txt (one argument per line) into dir
// unless a file of that name is already there; it reports whether it wrote
// it. The user asks for this explicitly: it puts a file in the project.
func WriteCompileFlags(dir string, flags []string) (bool, error) {
	p := filepath.Join(dir, "compile_flags.txt")
	if _, err := os.Lstat(p); err == nil {
		return false, nil
	}
	data := []byte(strings.Join(flags, "\n") + "\n")
	return true, writeAtomic(p, data)
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pz-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// PathToURI turns an absolute file path into a file URI. A Windows drive path
// becomes file:///C:/dir/name and a UNC path file://host/share/name.
func PathToURI(p string) string {
	s := filepath.ToSlash(p)
	host := ""
	switch {
	case strings.HasPrefix(s, "//"):
		rest := s[2:]
		i := strings.IndexByte(rest, '/')
		if i < 0 {
			i = len(rest)
		}
		host, s = rest[:i], rest[i:]
	case !strings.HasPrefix(s, "/"):
		s = "/" + s // C:/dir
	}
	var b strings.Builder
	b.WriteString("file://")
	b.WriteString(host)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '/', c == '-', c == '.', c == '_', c == '~', c == ':':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ErrNotFileURI is returned by URIToPath for anything but a usable file URI.
var ErrNotFileURI = errors.New("lsp: not a local file URI")

// URIToPath turns a file URI into a path of this OS.
func URIToPath(u string) (string, error) {
	if len(u) > 4096 || !strings.HasPrefix(u, "file://") {
		return "", ErrNotFileURI
	}
	rest := u[len("file://"):]
	i := strings.IndexByte(rest, '/')
	if i < 0 {
		return "", ErrNotFileURI
	}
	host, esc := rest[:i], rest[i:]
	p, err := url.PathUnescape(esc)
	if err != nil || strings.ContainsRune(p, 0) {
		return "", ErrNotFileURI
	}
	if runtime.GOOS == "windows" {
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		if host != "" && host != "localhost" {
			p = "//" + host + p
		}
		return filepath.Clean(filepath.FromSlash(p)), nil
	}
	if host != "" && host != "localhost" {
		return "", ErrNotFileURI
	}
	return filepath.Clean(p), nil
}

// PathKey is the form of a path under which documents are compared: cleaned,
// and without case on Windows.
func PathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// CC65VersionNumber reads the output of "cc65 --version" ("cc65 V2.19 - Git
// ...") into the __CC65__ number: major*0x100 + minor*0x10, as cc65 defines
// it. It reports false when there is no version in the text.
func CC65VersionNumber(text string) (int, bool) {
	i := strings.Index(text, "V")
	for i >= 0 {
		j := i + 1
		a := j
		for j < len(text) && j-a < 3 && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j > a && j < len(text) && text[j] == '.' {
			major := atoiSmall(text[a:j])
			k := j + 1
			b := k
			for k < len(text) && k-b < 3 && text[k] >= '0' && text[k] <= '9' {
				k++
			}
			if k > b {
				return major*0x100 + atoiSmall(text[b:k])*0x10, true
			}
		}
		next := strings.Index(text[i+1:], "V")
		if next < 0 {
			break
		}
		i += 1 + next
	}
	return 0, false
}

func atoiSmall(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}
