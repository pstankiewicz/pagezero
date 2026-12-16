package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"pagezero/internal/extools"
	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// requiredTools lists the IDs (package extools) of the tools the targets of
// a project need: the emulator of its machine, the assembler or compiler of
// each target, the language tools and the packer, and what those need in
// turn (Java for Kick Assembler). The order is the one of the Tools window.
// "auto" choices name nothing: they take whatever is installed.
func requiredTools(p *project.Project) []string {
	if p == nil {
		return nil
	}
	need := map[string]bool{}
	add := func(ids ...string) {
		for _, id := range ids {
			need[id] = true
		}
	}
	switch p.Machine {
	case "vic20":
		add("vice_vic20")
	case "plus4":
		add("vice_plus4")
	case "c128":
		add("vice_c128")
	case machine.X16ID:
		add("x16emu")
	case "mega65":
		add("xmega65")
	default:
		add("vice_c64")
	}
	for _, t := range p.Targets {
		switch t.Language {
		case project.LangASM, project.LangAuto, "":
			switch t.Assembler {
			case "acme":
				add("acme")
			case "64tass":
				add("tass64")
			case "kickass":
				add("kickass")
			case "ca65":
				add("ca65", "ld65")
			case "dasm":
				add("dasm")
			}
		case project.LangC:
			switch t.Compiler {
			case "cc65":
				add("cc65", "ca65", "ld65")
			case "oscar64":
				add("oscar64")
			case "llvm-mos":
				add("llvm_mos")
			}
		case project.LangProg8:
			add("prog8c")
		case project.LangTrse:
			add("trse")
		case project.LangBASIC, project.LangSBASIC:
			if t.Compiler == project.CompilerMoSpeed {
				add("mospeed")
			}
			switch t.Dialect {
			case "simons", "tsb", "tsbneo":
				add(t.Dialect)
			}
		case project.LangForth:
			add("durexforth")
		case project.LangLogo:
			add("logo")
		case project.LangComal:
			add("comal80")
		case project.LangPascal:
			add("oxford_pascal")
		}
		if t.Loader == project.LoaderSpindle {
			add("spindle")
		}
		switch t.Pack {
		case "exomizer", "tscrunch", "dali":
			add(t.Pack)
		}
	}
	// What the chosen tools need themselves.
	for changed := true; changed; {
		changed = false
		for id := range need {
			tl, ok := extools.ByID(id)
			if !ok {
				continue
			}
			for _, n := range tl.Needs {
				if !need[n] {
					need[n], changed = true, true
				}
			}
		}
	}
	var out []string
	for _, tl := range extools.All() {
		if need[tl.ID] {
			out = append(out, tl.ID)
		}
	}
	return out
}

// maxToolPath bounds a typed path.
const maxToolPath = 4096

// xtCheckPath validates the path a user typed for a tool: it must exist and
// be of the kind the tool needs (an executable, a jar, a file, a folder).
// A bare program name is looked up in PATH. It returns the path to save, or
// the i18n key and data of the reason it was refused.
func xtCheckPath(t extools.Tool, raw string) (string, string, map[string]any) {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, `"'`)
	data := map[string]any{"Path": p}
	switch {
	case p == "":
		return "", "xt_path_empty", data
	case len(p) > maxToolPath || strings.ContainsAny(p, "\x00\r\n"):
		return "", "xt_path_invalid", data
	}
	if t.Kind == extools.KindProgram && !strings.ContainsAny(p, `/\`) {
		found, err := exec.LookPath(p)
		if err != nil {
			return "", "xt_path_missing", data
		}
		p = found
	}
	if !filepath.IsAbs(p) {
		return "", "xt_path_relative", data
	}
	p = filepath.Clean(p)
	data["Path"] = p
	st, err := os.Stat(p)
	if err != nil {
		return "", "xt_path_missing", data
	}
	switch t.Kind {
	case extools.KindFolder:
		if !st.IsDir() {
			return "", "xt_path_not_dir", data
		}
		return p, "", nil
	}
	if !st.Mode().IsRegular() {
		return "", "xt_path_not_file", data
	}
	switch t.Kind {
	case extools.KindJar:
		if !strings.EqualFold(filepath.Ext(p), ".jar") {
			return "", "xt_path_not_jar", data
		}
	case extools.KindProgram:
		if !executableFile(p, st) {
			return "", "xt_path_not_exec", data
		}
	}
	return p, "", nil
}

// executableFile says a regular file can be started: the executable bit on
// Unix, a known extension on Windows.
func executableFile(p string, st os.FileInfo) bool {
	if runtime.GOOS == "windows" {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".exe", ".com", ".bat", ".cmd":
			return true
		}
		return false
	}
	return st.Mode().Perm()&0o111 != 0
}

// xtDirectInstall returns the recipe that installs t with a package manager
// that is there (brew, winget), when there is one.
func (s *state) xtDirectInstall(t extools.Tool) (extools.Recipe, bool) {
	x := s.xtInit()
	for _, r := range t.RecipesFor(x.goos) {
		if r.Method != extools.Brew && r.Method != extools.Winget {
			continue
		}
		cmds := r.Commands()
		if len(cmds) == 0 || len(cmds[0]) == 0 {
			continue
		}
		resolve := x.runner.Resolve
		if resolve == nil {
			resolve = func(name string) (string, error) { return settings.Resolve("", name) }
		}
		if _, err := resolve(cmds[0][0]); err == nil {
			return r, true
		}
	}
	return extools.Recipe{}, false
}
