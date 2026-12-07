package ide

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/project"
)

// Workspace is what the command-line argument of pagezero opens.
type Workspace struct {
	// Project is the project to build; nil when the argument is a plain file
	// that no project owns (or the project file is broken, see Err).
	Project *project.Project
	// Implicit is true when Project was made up for one .bas, .sbas, .asm or .c
	// file because no pagezero.toml was found.
	Implicit bool
	// File is the absolute path of the file to show; for a project folder it
	// is the first source of the first target.
	File string
	// Root is the folder holding pagezero.toml (or the file, when Implicit).
	Root string
	// Err is set when pagezero.toml exists but cannot be loaded.
	Err error
}

// maxClimb bounds how many folders above a file are searched for pagezero.toml.
const maxClimb = 64

// Discover decides what arg opens. It does file system work (a few stats and,
// for a project, reading pagezero.toml), so call it off the UI goroutine.
//
//   - A folder holding pagezero.toml opens that project.
//   - A file opens the project of the nearest folder above it with a
//     pagezero.toml.
//   - A .bas, .sbas, .asm or .c file with no project becomes an implicit
//     one-target project, output in build/ next to the file.
//   - Anything else yields a zero Workspace apart from File: a plain file.
func Discover(arg string) Workspace {
	abs, err := filepath.Abs(arg)
	if err != nil {
		return Workspace{}
	}
	st, err := os.Stat(abs)
	if err != nil {
		return Workspace{File: abs}
	}
	if st.IsDir() {
		if !hasProjectFile(abs) {
			return Workspace{}
		}
		return load(abs, "")
	}
	dir := filepath.Dir(abs)
	for range maxClimb {
		if hasProjectFile(dir) {
			return load(dir, abs)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	p, err := ImplicitProject(abs)
	if err != nil {
		return Workspace{File: abs}
	}
	return Workspace{Project: p, Implicit: true, File: abs, Root: p.Root}
}

func hasProjectFile(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, project.FileName))
	return err == nil && st.Mode().IsRegular()
}

func load(root, file string) Workspace {
	p, err := project.Load(root)
	if err != nil {
		return Workspace{Root: root, File: file, Err: err}
	}
	if file == "" {
		// The first source of the first target that has one (a disk or
		// cartridge target has none of its own).
		for _, t := range p.Targets {
			if len(t.Sources) == 0 {
				continue
			}
			if abs, err := p.Resolve(t.Sources[0]); err == nil {
				file = abs
			}
			break
		}
	}
	return Workspace{Project: p, Root: root, File: file}
}

type implicitTarget struct {
	Name    string   `toml:"name"`
	Output  string   `toml:"output"`
	Sources []string `toml:"sources"`
}

type implicitFile struct {
	Name    string           `toml:"name"`
	Targets []implicitTarget `toml:"targets"`
}

// implicitExts are the files that build on their own.
var implicitExts = map[string]bool{".bas": true, ".sbs": true, ".tsb": true, ".sbas": true, ".asm": true, ".c": true, ".p8": true}

// ImplicitProject makes a one-target project for a single source file: the
// folder of the file is the project folder and the output is
// build/<name>.prg. It returns an error for a file type that cannot build on
// its own or a name the project rules refuse.
func ImplicitProject(file string) (*project.Project, error) {
	file, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(file))
	if !implicitExts[ext] {
		return nil, fmt.Errorf("a %q file is not built on its own", ext)
	}
	base := filepath.Base(file)
	name := sanitize(strings.TrimSuffix(base, filepath.Ext(base)))
	raw := implicitFile{Name: name, Targets: []implicitTarget{{Name: name, Output: "build/" + name + ".prg", Sources: []string{base}}}}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(raw); err != nil {
		return nil, err
	}
	return project.Parse(buf.Bytes(), filepath.Dir(file))
}

// sanitize turns a file stem into a target name the project rules accept:
// letters, digits, '.', '_' and '-', not starting with '.' or '-'.
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		case r > 0x7f && r != 0xfffd && r != 0xa0:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" || out[0] == '.' || out[0] == '-' {
		out = "main" + out
	}
	if r := []rune(out); len(r) > 60 {
		out = strings.TrimRight(string(r[:60]), ". ")
	}
	return out
}

// PickTarget returns the target to build for the file being edited: the first
// one that lists the file as a source, else the first target.
func PickTarget(p *project.Project, file string) string {
	if rel, ok := p.Rel(file); ok {
		for _, t := range p.Targets {
			for _, s := range t.Sources {
				if samePath(s, rel) {
					return t.Name
				}
			}
		}
	}
	if len(p.Targets) > 0 {
		return p.Targets[0].Name
	}
	return ""
}

// PickBuildTarget is PickTarget for build and run: a program that goes into a
// cartridge target is built, and run, as that cartridge.
func PickBuildTarget(p *project.Project, file string) string {
	name := PickTarget(p, file)
	return cartOf(p, name)
}

// cartOf returns the first cartridge target that takes the target name as an
// input, else name itself.
func cartOf(p *project.Project, name string) string {
	for _, c := range p.Targets {
		if c.Language != project.LangCart {
			continue
		}
		for _, in := range c.Chips {
			if in.Target != "" && samePath(in.Target, name) {
				return c.Name
			}
		}
	}
	return name
}

func samePath(a, b string) bool {
	if project.FoldCase() {
		return strings.EqualFold(a, b)
	}
	return a == b
}
