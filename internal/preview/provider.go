package preview

import (
	"context"
	"errors"
	"strconv"

	"pagezero/internal/asmshare"
	"pagezero/internal/lang"
	"pagezero/internal/machine"
	"pagezero/internal/zpasm"
)

// Source gives a provider the files of a project: the open buffers first,
// then the disk. Names are project-relative and slash separated. It is
// called from the build goroutine, so it must not touch UI state.
type Source interface {
	ReadFile(name string) ([]byte, error)
}

// Request is one build of a listing.
type Request struct {
	// Entry is the project-relative slash path of the file to preview.
	Entry string
	Files Source
	// Machine gives load addresses and the like; the zero value means the
	// default machine.
	Machine machine.Profile
	// Dialect is the assembler syntax for the assembler provider.
	Dialect zpasm.Dialect
	// Defines are the numeric symbols of the project's default profile for
	// the assembler provider, as the gutter and the build pass them.
	Defines map[string]int64
	// Options is for providers that run an external tool: the compiler and
	// its flags from the project (never taken from project files as a program
	// name; see the spec). Unused by the built-in providers.
	Options map[string]string
}

func (r *Request) machine() machine.Profile {
	if r.Machine.ID == "" {
		return machine.Default()
	}
	return r.Machine
}

// Provider makes the listing of one kind of source file.
//
// The providers planned next plug in here without a change to the model or
// the service, each one reading what its compiler writes:
//
//   - C with cc65: `cc65 -S` assembly and the dbg file (line to code);
//   - C with llvm-mos: `-S` assembly and the DWARF line table;
//   - C with oscar64: the listing written with `-g`;
//   - Prog8: the 64tass code prog8c generates, with its `.p8` line comments.
//
// They set External, so the service builds them only on demand or in a
// trusted folder, and they must honour ctx (kill the process when it is
// done). Their rows use Row.File and Row.Line of the high-level source and
// Row.Also for instructions shared by several lines.
type Provider interface {
	// ID is stable and not translated: "asm", "sbasic", "basic", "c-cc65".
	ID() string
	// Handles reports whether the provider can preview the file.
	Handles(path string) bool
	// External is true for providers that start another program. The
	// built-in providers run in the process and are safe to run on every
	// edit.
	External() bool
	// Build makes the listing. It returns an error only when no listing
	// can be made at all; errors in the source go to Listing.Diags. It
	// returns early with ctx.Err() when ctx is done.
	Build(ctx context.Context, req Request) (*Listing, error)
}

// Errors of Build.
var (
	// ErrTooLarge: the entry file is over MaxSource, or the sources of an
	// assembly are over MaxAsmSource.
	ErrTooLarge = errors.New("preview: source is too large")
	// ErrNoProvider: no provider handles the file.
	ErrNoProvider = errors.New("preview: no preview for this kind of file")
)

// Chooser is implemented by a provider that handles files another provider
// handles as well, and takes them only when the request asks for it: the
// MOSpeed provider takes a .bas file when the target names MOSpeed. The
// Service asks the choosers first and falls back to the first provider whose
// Handles is true.
type Chooser interface {
	Chooses(path string, opts map[string]string) bool
}

// Builtin returns the providers that run inside PageZero.
func Builtin() []Provider { return BuiltinShared(nil) }

// BuiltinShared is Builtin with an assembler provider that shares its
// assemblies through sh (see asmshare).
func BuiltinShared(sh *asmshare.Shared) []Provider {
	return []Provider{Asm{Shared: sh}, SBasic{}, Basic{}}
}

// readEntry reads the entry file and enforces MaxSource.
func readEntry(req Request) ([]byte, error) {
	if req.Files == nil {
		return nil, errors.New("preview: no files")
	}
	data, err := req.Files.ReadFile(req.Entry)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSource {
		return nil, ErrTooLarge
	}
	return data, nil
}

func langIs(id string, path string) bool { return lang.ForPath(path).ID == id }

func hex4(v int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{'$', digits[v>>12&15], digits[v>>8&15], digits[v>>4&15], digits[v&15]})
}

func diagText(file string, line int, msg string) string {
	if file == "" {
		return msg
	}
	if line <= 0 {
		return file + ": " + msg
	}
	return file + ":" + strconv.Itoa(line) + ": " + msg
}

func capBytes(b []byte) []byte {
	if len(b) > MaxRowBytes {
		return b[:MaxRowBytes]
	}
	return b
}
