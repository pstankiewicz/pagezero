// Package templates holds the project templates of the "New project" dialog
// and makes a new project folder from one.
//
// A template is a small folder embedded in the binary: a pagezero.toml and
// its sources. Two placeholders are replaced when a project is made: @NAME@
// (the project name) and, in the C templates, @COMPILER@ (the compiler ID).
// Every project also gets a .gitignore (see GitIgnore).
//
// Templates never name a program to run; the project file validator (package
// project) is the judge of that, and the tests load every template through
// it.
//
// Creating a project never overwrites anything: the target folder must not
// exist, or be an empty folder, and every file is created exclusively.
// What was created is removed again when a step fails.
package templates

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/machine"
	"pagezero/internal/project"
)

//go:embed files
var files embed.FS

// MaxNameLen bounds a project name, which is also its folder name.
const MaxNameLen = 64

// Errors about the project name and the place it goes to. Callers pick the
// message to show with errors.Is.
var (
	ErrNameEmpty    = errors.New("the project name is empty")
	ErrNameLong     = errors.New("the project name is too long")
	ErrNameChars    = errors.New("the project name has a character that is not allowed")
	ErrNameEdge     = errors.New("the project name starts or ends with a space, dot or dash")
	ErrNameReserved = errors.New("the project name is a reserved device name")
	ErrNoParent     = errors.New("the parent folder does not exist")
	ErrExists       = errors.New("a file or folder with this name already exists")
	ErrNoTemplate   = errors.New("unknown template")
)

// Template is one starting point for a project.
type Template struct {
	ID string // stable identifier, also used for the message IDs of the dialog
	// Needs is the program a build needs besides PageZero, "" when the
	// built-in tools are enough.
	Needs string
	// Machine is the machine of the project, "" for the C64. A machine with
	// RAM expansions makes the template take Options.Expansion.
	Machine string

	dir  string            // folder inside files/
	vars map[string]string // placeholders other than @NAME@
}

var all = []Template{
	{ID: "basic-game", dir: "basic-game"},
	{ID: "sbasic-asm", dir: "sbasic-asm"},
	{ID: "asm-irq", dir: "asm-irq"},
	{ID: "simons-basic", dir: "simons-basic"},
	{ID: "tsb", dir: "tsb"},
	{ID: "c-cc65", dir: "c", Needs: "cc65", vars: map[string]string{"@COMPILER@": "cc65"}},
	{ID: "c-oscar64", dir: "c", Needs: "oscar64", vars: map[string]string{"@COMPILER@": "oscar64"}},
	{ID: "c-llvm-mos", dir: "c", Needs: "llvm-mos", vars: map[string]string{"@COMPILER@": "llvm-mos"}},
	{ID: "prog8", dir: "prog8", Needs: "prog8c"},
	{ID: "durexforth", dir: "durexforth", Needs: "the durexForth cartridge"},
	{ID: "logo", dir: "logo", Needs: "the C64 Logo Language Disk"},
	{ID: "comal-hello", dir: "comal-hello", Needs: "the COMAL 80 cartridge"},
	{ID: "pascal-hello", dir: "pascal-hello", Needs: "the Oxford Pascal disk"},
	{ID: "rascal", dir: "rascal", Needs: "trse"},
	{ID: "intro", dir: "intro"},
	{ID: "trackmo", dir: "trackmo", Needs: "Spindle (spin)"},
	{ID: "cart-8k", dir: "cart-8k"},
	{ID: "cart-easyflash", dir: "cart-easyflash"},
	{ID: "vic20-asm", dir: "vic20-asm", Machine: machine.VIC20ID},
	{ID: "plus4-basic", dir: "plus4-basic", Machine: machine.Plus4ID},
	{ID: "plus4-asm", dir: "plus4-asm", Machine: machine.Plus4ID},
	{ID: "c128-basic", dir: "c128-basic", Machine: machine.C128ID},
	{ID: "c128-asm", dir: "c128-asm", Machine: machine.C128ID},
	{ID: "x16-basic", dir: "x16-basic", Machine: machine.X16ID},
	{ID: "x16-asm", dir: "x16-asm", Machine: machine.X16ID},
	{ID: "mega65-basic", dir: "mega65-basic", Machine: machine.MEGA65ID},
	{ID: "mega65-asm", dir: "mega65-asm", Machine: machine.MEGA65ID},
}

// All lists the templates in the order the dialog shows them.
func All() []Template { return append([]Template(nil), all...) }

// Get finds a template by ID.
func Get(id string) (Template, bool) {
	for _, t := range all {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// GitIgnore is the .gitignore every new project gets (and what "Initialize
// repository" writes when a folder has none). It ignores what the build
// writes, the junk the operating systems leave in folders and the temporary
// files of editors, and nothing else: sources, graphics, music, disk images
// and every other asset of a project stay tracked. It is made here, not
// embedded as a file, because go:embed skips names that start with a dot.
const GitIgnore = `# Build output of PageZero
build/

# Files the operating systems leave in folders
.DS_Store
._*
Thumbs.db
ehthumbs.db
desktop.ini
$RECYCLE.BIN/
.Trash-*
.directory

# Temporary files of editors and of PageZero
*~
*.swp
*.swo
.#*
.pagezero-*
.*.pagezero-*
`

// File is one file of a template, with the placeholders replaced.
type File struct {
	Path string // project-relative, slash separated
	Data []byte
}

// Files returns the files of the template for a project called name, in a
// fixed order. Every path is checked with the rules of project files.
func (t Template) Files(name string) ([]File, error) { return t.FilesWith(name, Options{}) }

// FilesWith is Files with the options of a template that has them (the RAM
// expansion of a VIC-20 template). An option the template does not take is
// an error.
func (t Template) FilesWith(name string, o Options) ([]File, error) {
	vars, err := t.optionVars(o)
	if err != nil {
		return nil, err
	}
	root := path.Join("files", t.dir)
	out := []File{{Path: ".gitignore", Data: []byte(GitIgnore)}}
	err = fs.WalkDir(files, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, root+"/")
		if err := project.CheckRelPath(rel); err != nil {
			return fmt.Errorf("template %s: %q: %w", t.ID, rel, err)
		}
		data, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		s := strings.ReplaceAll(string(data), "@NAME@", name)
		for k, v := range t.vars {
			s = strings.ReplaceAll(s, k, v)
		}
		for k, v := range vars {
			s = strings.ReplaceAll(s, k, v)
		}
		out = append(out, File{Path: rel, Data: []byte(s)})
		return nil
	})
	return out, err
}

// ValidateName checks a project name, which becomes a folder name inside the
// parent folder the user picks: one path element, no separators, nothing
// Windows refuses. The returned error is one of the ErrName values.
func ValidateName(name string) error {
	switch {
	case name == "":
		return ErrNameEmpty
	case len(name) > MaxNameLen || utf8.RuneCountInString(name) > MaxNameLen:
		return ErrNameLong
	case !utf8.ValidString(name):
		return ErrNameChars
	}
	for _, r := range name {
		ok := r == '.' || r == '_' || r == '-' || r == ' ' || unicode.IsLetter(r) || unicode.IsDigit(r)
		if !ok {
			return ErrNameChars // also separators, drive colons and quotes
		}
	}
	if name[0] == '.' || name[0] == '-' || name[0] == ' ' ||
		name[len(name)-1] == '.' || name[len(name)-1] == ' ' {
		return ErrNameEdge
	}
	// Reserved device names such as "con" or "nul.txt", whatever the case,
	// even on systems where they are harmless: a project must open anywhere.
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if err := project.CheckRelPath(strings.TrimRight(base, " ")); err != nil {
		return ErrNameReserved
	}
	return nil
}

// Create makes the folder parent/name from the template and returns its
// absolute path. Nothing that exists is changed: the folder must be new, or
// empty.
func Create(id, name, parent string) (string, error) {
	return CreateWith(id, name, parent, Options{})
}

// CreateWith is Create with the template's options.
func CreateWith(id, name, parent string, o Options) (string, error) {
	t, ok := Get(id)
	if !ok {
		return "", fmt.Errorf("%w %q", ErrNoTemplate, id)
	}
	if err := ValidateName(name); err != nil {
		return "", err
	}
	if parent == "" {
		return "", ErrNoParent
	}
	parent, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return "", ErrNoParent
	}
	fl, err := t.FilesWith(name, o)
	if err != nil {
		return "", err
	}

	dir := filepath.Join(parent, name)
	var made []string // what this call created, removed again on failure
	undo := func() {
		for i := len(made) - 1; i >= 0; i-- {
			_ = os.Remove(made[i])
		}
	}
	switch st, err := os.Lstat(dir); {
	case err == nil:
		if !st.IsDir() { // a file, or a symbolic link, even one to a folder
			return "", ErrExists
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		if len(entries) > 0 {
			return "", ErrExists
		}
	case errors.Is(err, os.ErrNotExist):
		if err := os.Mkdir(dir, 0o755); err != nil {
			if errors.Is(err, os.ErrExist) {
				return "", ErrExists
			}
			return "", err
		}
		made = append(made, dir)
	default:
		return "", err
	}

	for _, f := range fl {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if !project.Inside(dir, p) {
			undo()
			return "", fmt.Errorf("template %s: %q leaves the project folder", t.ID, f.Path)
		}
		// Folders from the top down, remembering the ones that are new.
		var newDirs []string
		for d := filepath.Dir(p); d != dir; d = filepath.Dir(d) {
			if _, err := os.Lstat(d); err == nil {
				break
			}
			newDirs = append(newDirs, d)
		}
		for i := len(newDirs) - 1; i >= 0; i-- {
			if err := os.Mkdir(newDirs[i], 0o755); err != nil {
				undo()
				return "", err
			}
			made = append(made, newDirs[i])
		}
		w, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			undo()
			return "", err
		}
		made = append(made, p)
		_, err = w.Write(f.Data)
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			undo()
			return "", err
		}
	}
	return dir, nil
}
