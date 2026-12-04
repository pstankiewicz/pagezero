package ide

import (
	"errors"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/lsp"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// ErrLSPDisabled is returned by NewClangd when the user turned the language
// server off ([lsp] disabled = true).
var ErrLSPDisabled = errors.New("ide: the language server is disabled in the settings")

// IsCFile reports whether clangd takes care of a file: C sources and headers.
func IsCFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".c", ".h":
		return true
	}
	return false
}

// NewClangd returns a manager for clangd, which starts it lazily on the first
// Open. The program comes from the user's settings (tools.clangd) or from
// PATH, never from a project file; the error wraps settings.ErrNotFound when
// there is none. The compile flags are kept in the user's cache folder; with
// lsp.flags_in_project the user also gets a compile_flags.txt in the
// project folder (see WriteProjectFlags).
func NewClangd(s settings.Settings, ws Workspace, wake func()) (*lsp.Manager, error) {
	if s.LSP.Disabled {
		return nil, ErrLSPDisabled
	}
	prog, err := settings.Resolve(s.Tools.Clangd, "clangd")
	if err != nil {
		return nil, err
	}
	programs := build.ResolvePrograms(s)
	cache, _ := lsp.CacheDir() // "" when there is none: the flags then go only to the server
	cfg := lsp.Config{
		Program:   prog,
		Dir:       cache,
		Root:      ws.Root,
		Idle:      s.LSP.Idle(),
		Toolchain: ClangdToolchain(s, programs, ws),
		Wake:      wake,
	}
	// llvm-mos's driver knows its target and headers: let clangd ask it.
	if programs.LLVMMOS != "" {
		cfg.Args = append(cfg.Args, "--query-driver="+programs.LLVMMOS)
	}
	return lsp.NewManager(cfg), nil
}

// ClangdToolchain returns the function that tells clangd how a file is
// compiled: with the compiler of the target that owns the file (as a build
// would choose it), that target's include folders and the defines of the
// default profile. A file outside any project gets the user's default
// compiler.
func ClangdToolchain(s settings.Settings, programs toolchain.Programs, ws Workspace) func(string) (lsp.Toolchain, bool) {
	return func(path string) (lsp.Toolchain, bool) {
		var t *project.Target
		p := ws.Project
		if p != nil {
			if _, inside := p.Rel(path); inside {
				t, _ = p.Target(PickTarget(p, path))
			} else {
				p = nil
			}
		}
		kind := pickCompiler(t, s, programs)
		tc := lsp.Toolchain{Kind: string(kind)}
		switch kind {
		case toolchain.CC65:
			tc.Program, tc.CC65Home = programs.CC65, programs.CC65Home
		case toolchain.LLVMMOS:
			tc.Program = programs.LLVMMOS
		case toolchain.Oscar64:
			tc.Program = programs.Oscar64
		}
		if p != nil && t != nil {
			for _, d := range t.IncludeDirs {
				if abs, err := p.Resolve(d); err == nil {
					tc.IncludeDirs = append(tc.IncludeDirs, abs)
				}
			}
			if prof, ok := p.Profiles[p.DefaultProfile]; ok && len(prof.Defines) > 0 {
				tc.Defines = prof.Defines
			}
		}
		return tc, true
	}
}

// pickCompiler mirrors the build: the target's compiler, else the user's
// default, else the first installed one; "" when there is none.
func pickCompiler(t *project.Target, s settings.Settings, p toolchain.Programs) toolchain.Kind {
	if t != nil && t.Compiler != "" && t.Compiler != "auto" {
		if k, ok := toolchain.ParseCompiler(t.Compiler); ok {
			return k
		}
	}
	if d := s.Tools.DefaultCompiler; d != "" && d != "auto" {
		if k, ok := toolchain.ParseCompiler(d); ok {
			return k
		}
	}
	if av := toolchain.AvailableCompilers(p); len(av) > 0 {
		return av[0]
	}
	return ""
}

// WriteProjectFlags writes compile_flags.txt into the project folder for the
// toolchain of file, unless the folder already has one. It is only for users
// who asked for it (lsp.flags_in_project); it reports whether it wrote the
// file.
func WriteProjectFlags(s settings.Settings, ws Workspace, file string) (bool, error) {
	if !s.LSP.FlagsInProject || ws.Project == nil {
		return false, nil
	}
	tc, _ := ClangdToolchain(s, build.ResolvePrograms(s), ws)(file)
	return lsp.WriteCompileFlags(ws.Project.Root, tc.Flags())
}
