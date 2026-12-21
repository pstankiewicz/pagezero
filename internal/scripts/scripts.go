// Package scripts runs the user's Lua scripts (gopher-lua, Lua 5.1) in a
// sandbox. A script registers commands with pz.command; the window lists them
// in the command palette and runs one when it is chosen.
//
// The sandbox has the base library without file or module loading, and the
// string, table and math libraries; there is no os, io, debug, package or
// coroutine library, so a script can neither start a program nor touch a
// file other than through the read-only helpers of the pz table, which stay
// inside the project folder. Each load and each run gets a fresh Lua state
// with a time limit (the context of the state), a memory limit (a watch on
// the heap), a bounded call stack and value stack, and caps on the strings
// the library makes and on what the script prints.
//
// A run never touches the editor: it works on a copy of the text and the
// selection and returns the result, which the window applies on its own
// goroutine. The package has no UI code and is tested on its own.
package scripts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"

	"pagezero/internal/fsutil"
)

// Limits of the sandbox.
const (
	// MaxString is the largest string a library function makes, and the
	// largest text a script may give the editor.
	MaxString = 16 << 20
	// MaxSource is the largest script file, and the largest chunk load and
	// loadstring compile.
	MaxSource = 256 << 10
	// MaxScripts is how many scripts are read from one folder.
	MaxScripts = 64
	// MaxCommands is how many commands one script may register.
	MaxCommands = 32
	// MaxTitle is the longest command title in bytes.
	MaxTitle = 100
	// MaxOutputLines and MaxOutputBytes bound what print collects in one
	// run; MaxLineBytes bounds one printed line.
	MaxOutputLines = 200
	MaxOutputBytes = 64 << 10
	MaxLineBytes   = 1000
	// MaxStatus is the longest status message in bytes.
	MaxStatus = 300
	// MaxReadFile is the largest file pz.read_file reads.
	MaxReadFile = 4 << 20
	// MaxListFiles is how many names pz.list_files returns.
	MaxListFiles = 1000
	// callStack and the registry sizes bound the Lua call depth and the
	// value stack.
	callStack       = 200
	registrySize    = 1024
	registryMaxSize = 256 * 1024
)

// Limits is the time and memory a load or a run may use.
type Limits struct {
	Time   time.Duration
	Memory uint64 // bytes the heap may grow by while the script runs
}

// The default limits: a command may run for 3 seconds, the top level of a
// script while it is loaded for 1 second.
var (
	RunLimits  = Limits{Time: 3 * time.Second, Memory: 128 << 20}
	LoadLimits = Limits{Time: 1 * time.Second, Memory: 128 << 20}
)

// Origin says where a script comes from.
type Origin uint8

const (
	// User scripts live in the scripts folder of the user's config folder.
	User Origin = iota
	// Project scripts live in the scripts folder of the project; they run
	// only when the user trusts the project folder.
	Project
)

// DirName is the name of the scripts folder, in the project and in the
// user's config folder.
const DirName = "scripts"

// UserPrefix starts the name of a user script, so its errors are not taken
// for a file of the project.
const UserPrefix = "user scripts/"

// Script is one compiled script file.
type Script struct {
	Path   string // the file
	Name   string // the chunk name in messages: "scripts/x.lua", or UserPrefix+"x.lua"
	Origin Origin
	proto  *lua.FunctionProto
}

// Command is what pz.command registered.
type Command struct {
	ID    string
	Title string
}

// ErrKind says what stopped a script.
type ErrKind uint8

const (
	ErrRuntime ErrKind = iota // an error raised by the script or the library
	ErrSyntax                 // the file does not compile
	ErrTime                   // the time limit
	ErrMemory                 // the memory limit
	ErrRead                   // the file cannot be read
)

// Error is a failed load or run, with the place it happened.
type Error struct {
	Kind ErrKind
	Name string // the script's chunk name
	Line int    // 1-based; 0 when unknown
	Msg  string // the message without the "name:line:" prefix
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.Name, e.Line, e.Msg)
	}
	return e.Name + ": " + e.Msg
}

// Find lists the script files (*.lua) directly in dir, sorted by name, at
// most MaxScripts of them. A missing folder gives none and no error.
func Find(dir string) ([]string, error) {
	if dir == "" {
		return nil, nil
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !strings.EqualFold(filepath.Ext(e.Name()), ".lua") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.Type()&(os.ModeType&^os.ModeSymlink) != 0 {
			continue // a folder or a device; a link is checked when it is read
		}
		out = append(out, filepath.Join(dir, e.Name()))
		if len(out) == MaxScripts {
			break
		}
	}
	slices.Sort(out)
	return out, nil
}

// Read reads and compiles a script file. name is its chunk name. A file
// that is not a regular file, is larger than MaxSource or does not compile
// gives an *Error.
func Read(path, name string, origin Origin) (*Script, *Error) {
	sc := &Script{Path: path, Name: name, Origin: origin}
	src, err := readRegular(path, MaxSource)
	if err != nil {
		return sc, &Error{Kind: ErrRead, Name: name, Msg: err.Error()}
	}
	p, cerr := compile(string(src), name)
	if cerr != nil {
		return sc, cerr
	}
	sc.proto = p
	return sc, nil
}

// Compile compiles source text as a script (for tests and tools).
func Compile(src, name string, origin Origin) (*Script, *Error) {
	p, err := compile(src, name)
	return &Script{Name: name, Origin: origin, proto: p}, err
}

var errTooLarge = errors.New("file is too large")

// readRegular reads a regular file of at most max bytes. A FIFO or a device
// is refused before it is opened: opening a FIFO waits for a writer.
func readRegular(path string, max int64) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if st.Size() > max {
		return nil, errTooLarge
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, errTooLarge
	}
	return data, nil
}

// unixEOL turns CRLF and lone CR line ends into LF; line numbers stay.
func unixEOL(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	var b bytes.Buffer
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n':
		case s[i] == '\r':
			b.WriteByte('\n')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// compile parses and compiles Lua source. A leading "#!" line is skipped as
// Lua does; there is no binary chunk loader.
func compile(src, name string) (*lua.FunctionProto, *Error) {
	if len(src) > MaxSource {
		return nil, &Error{Kind: ErrSyntax, Name: name, Msg: "script is too large"}
	}
	src = unixEOL(src)
	if strings.HasPrefix(src, "#") {
		if i := strings.IndexByte(src, '\n'); i >= 0 {
			src = "--" + src[i:] // keep the line count
		} else {
			src = ""
		}
	}
	if strings.HasPrefix(src, "\x1b") {
		return nil, &Error{Kind: ErrSyntax, Name: name, Line: 1, Msg: "binary chunks are not loaded"}
	}
	chunk, err := parse.Parse(strings.NewReader(src), name)
	if err != nil {
		e := &Error{Kind: ErrSyntax, Name: name, Msg: err.Error()}
		var pe *parse.Error
		if errors.As(err, &pe) {
			e.Line, e.Msg = max(pe.Pos.Line, 0), pe.Message
			if pe.Token != "" {
				e.Msg += " near '" + clip(pe.Token, 40) + "'"
			}
		}
		return nil, e
	}
	p, err := lua.Compile(chunk, name)
	if err != nil {
		e := &Error{Kind: ErrSyntax, Name: name, Msg: err.Error()}
		var ce *lua.CompileError
		if errors.As(err, &ce) {
			e.Line, e.Msg = ce.Line, ce.Message
		}
		return nil, e
	}
	return p, nil
}

// clip cuts s to at most n bytes on a character boundary and makes control
// characters spaces, for text that ends up on one line of the window.
func clip(s string, n int) string {
	if len(s) > n {
		for n > 0 && s[n]&0xc0 == 0x80 {
			n-- // not inside a UTF-8 sequence
		}
		s = s[:n]
	}
	if strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) < 0 && utf8.ValidString(s) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
}
