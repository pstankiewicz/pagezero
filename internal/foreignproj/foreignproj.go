// Package foreignproj imports projects of other C64 IDEs into PageZero
// projects: C64 Studio (.s64 solution, .c64 project; MIT licence, see
// THIRD_PARTY_NOTICES.md) and CBM prg Studio (.cbmprj, an XML file).
//
// The converters only read: the originals stay untouched. Everything is
// written below the target folder; names from the foreign file never escape
// the project folder they came from or the target folder. A foreign project
// can set no program or command in the result: pagezero.toml gets targets,
// sources, defines and an assembler ID only. Parsers are linear and every
// size is capped.
package foreignproj

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pagezero/internal/project"
)

// Limits of the import.
const (
	MaxProjectFile = 4 << 20  // bytes of a project or solution file
	MaxSourceFile  = 16 << 20 // bytes of one copied file
	MaxFiles       = 5000     // files of one import
	MaxProjects    = 64       // projects of a solution
	maxName        = 120
)

// Errors of the import.
var (
	ErrFormat      = errors.New("foreignproj: not a project file of a known format")
	ErrTooBig      = errors.New("foreignproj: file too big")
	ErrUnsafePath  = errors.New("foreignproj: path leaves the project folder")
	ErrLinkOutside = errors.New("foreignproj: a link leads outside the project folder")
	ErrNoSources   = errors.New("foreignproj: the project lists no files")
	ErrTargetInSrc = errors.New("foreignproj: target folder is inside the source folder")
)

// File is one file to bring over.
type File struct {
	Src     string // absolute path of the original
	Dst     string // slash separated path below the target folder
	Kind    string // asm, basic, text, binary, or an editor kind
	Convert bool   // BASIC macros are converted
	Data    []byte // when set, written instead of the original
	Note    string // why it is not converted, when it is not
}

// Target is a [[targets]] entry of the result.
type Target struct {
	Name      string
	Language  string // "asm", "basic"
	Assembler string // an ID of project.Assemblers, "" for none
	Sources   []string
	Output    string
}

// Profile is a build configuration of the foreign project.
type Profile struct {
	Name    string
	Defines map[string]int64
}

// Result is what a converter found; Write turns it into a folder.
type Result struct {
	Format         string // "C64 Studio" or "CBM prg Studio"
	Name           string
	Machine        string
	Targets        []Target
	Profiles       []Profile
	DefaultProfile string
	Files          []File
	Mapped         []string
	Converted      []string
	Skipped        []string
	Warnings       []string
	// msgs finds the translatable form of a note by its English text.
	msgs map[string]Msg
}

func (r *Result) warn(m Msg)   { r.Warnings = append(r.Warnings, r.say(m)) }
func (r *Result) skip(m Msg)   { r.Skipped = append(r.Skipped, r.say(m)) }
func (r *Result) mapped(m Msg) { r.Mapped = append(r.Mapped, r.say(m)) }

// FirstWarning is the first warning in the language of tr, or "".
func (r *Result) FirstWarning(tr Translator) string {
	if len(r.Warnings) == 0 {
		return ""
	}
	return r.line(r.Warnings[0], tr)
}

// Convert reads the foreign project file and returns what it describes. The
// format follows the extension: .s64 and .c64 are C64 Studio, .cbmprj is
// CBM prg Studio.
func Convert(file string) (*Result, error) {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".s64":
		return convertC64Studio(file, true)
	case ".c64":
		return convertC64Studio(file, false)
	case ".cbmprj":
		return convertCBMPrg(file)
	}
	return nil, ErrFormat
}

// readCapped reads a whole file of at most max bytes.
func readCapped(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, ErrTooBig
	}
	return b, nil
}

// SafeRel cleans a path of a foreign project: backslashes become slashes,
// "." parts go, and absolute paths, drive letters, ".." and control
// characters are refused. The result is a slash separated relative path.
func SafeRel(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || len(p) > 400 || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return "", ErrUnsafePath
	}
	var parts []string
	for _, s := range strings.Split(p, "/") {
		switch {
		case s == "" || s == ".":
		case s == "..":
			return "", ErrUnsafePath
		default:
			for i := 0; i < len(s); i++ {
				if s[i] < 0x20 || s[i] == 0x7f {
					return "", ErrUnsafePath
				}
			}
			s = strings.TrimRight(s, " .")
			if project.ReservedName(s) {
				return "", ErrUnsafePath
			}
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return "", ErrUnsafePath
	}
	return strings.Join(parts, "/"), nil
}

// relUnder makes a path of a foreign project relative: an absolute path
// (the project was made on another machine) is shortened when it lies below
// home, the folder the project file recorded for itself.
func relUnder(p, home string) (string, error) {
	q := strings.ReplaceAll(p, "\\", "/")
	if h := strings.TrimRight(strings.ReplaceAll(home, "\\", "/"), "/"); h != "" &&
		len(q) > len(h)+1 && strings.EqualFold(q[:len(h)], h) && q[len(h)] == '/' {
		q = q[len(h)+1:]
	}
	return SafeRel(q)
}

// resolve joins a safe relative path to root and checks that the file is a
// regular file below root: a link in any element of the path that leads out
// of root is refused.
func resolve(root, rel string) (string, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if r, err := filepath.Rel(root, abs); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", ErrUnsafePath
	}
	fi, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s: not a regular file", rel)
	}
	if !project.Inside(root, abs) {
		return "", ErrLinkOutside
	}
	return abs, nil
}

// kindOf classifies a file by its extension.
func kindOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".asm", ".a", ".s", ".inc", ".i", ".src", ".acme", ".tas", ".ass":
		return "asm"
	case ".bas", ".basic":
		return "basic"
	case ".txt", ".md", ".log":
		return "text"
	case ".spriteproject", ".charsetproject", ".mapproject", ".charscreen", ".graphicscreen",
		".valuetable", ".pathproject", ".spt", ".cst", ".scr", ".sfx", ".spr":
		return "editor"
	}
	return "binary"
}

// sanitizeName makes a folder or target name from a project name.
func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ' || r == '.':
			b.WriteByte('_')
		}
	}
	n := strings.Trim(b.String(), "_.")
	if len(n) > maxName {
		n = n[:maxName]
	}
	if n == "" {
		n = "imported"
	}
	return n
}

// ResolveDest picks the folder the project goes into: dir itself when it is
// new or empty, else a new subfolder named after the project. It does not
// create anything.
func ResolveDest(dir, name string) (string, error) {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	if len(ents) == 0 {
		return dir, nil
	}
	base := sanitizeName(name)
	for i := 0; i < 1000; i++ {
		n := base
		if i > 0 {
			n = fmt.Sprintf("%s_%d", base, i+1)
		}
		cand := filepath.Join(dir, n)
		if _, err := os.Lstat(cand); errors.Is(err, os.ErrNotExist) {
			return cand, nil
		}
	}
	return "", errors.New("foreignproj: no free folder name")
}

func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Toml renders the pagezero.toml of the result.
func (r *Result) Toml() string {
	var b strings.Builder
	fmt.Fprintf(&b, "name = %s\nmachine = %s\n", tomlQuote(sanitizeName(r.Name)), tomlQuote(r.Machine))
	if r.DefaultProfile != "" {
		fmt.Fprintf(&b, "default_profile = %s\n", tomlQuote(r.DefaultProfile))
	}
	for _, t := range r.Targets {
		fmt.Fprintf(&b, "\n[[targets]]\nname = %s\n", tomlQuote(t.Name))
		if t.Output != "" {
			fmt.Fprintf(&b, "output = %s\n", tomlQuote(t.Output))
		}
		fmt.Fprintf(&b, "language = %s\n", tomlQuote(t.Language))
		if t.Assembler != "" {
			fmt.Fprintf(&b, "assembler = %s\n", tomlQuote(t.Assembler))
		}
		q := make([]string, len(t.Sources))
		for i, s := range t.Sources {
			q[i] = tomlQuote(s)
		}
		fmt.Fprintf(&b, "sources = [%s]\n", strings.Join(q, ", "))
	}
	for _, p := range r.Profiles {
		fmt.Fprintf(&b, "\n[profiles.%s]\n", tomlQuote(p.Name))
		keys := make([]string, 0, len(p.Defines))
		for k := range p.Defines {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			var d []string
			for _, k := range keys {
				d = append(d, fmt.Sprintf("%s = %d", tomlQuote(k), p.Defines[k]))
			}
			fmt.Fprintf(&b, "defines = { %s }\n", strings.Join(d, ", "))
		}
	}
	return b.String()
}

// Report renders IMPORT.md in English.
func (r *Result) Report() string { return r.ReportIn(nil) }

// ReportIn renders IMPORT.md in the language of tr (English when nil).
func (r *Result) ReportIn(tr Translator) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n", msg("import_title", "Import report").Render(tr),
		msg("import_intro", "Imported from a %s project: **%s**. The original files were not changed.", r.Format, r.Name).Render(tr))
	sec := func(title string, l []string) {
		if len(l) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		for _, s := range l {
			fmt.Fprintf(&b, "- %s\n", r.line(s, tr))
		}
	}
	sec(msg("import_sec_mapped", "Mapped").Render(tr), r.Mapped)
	sec(msg("import_sec_converted", "Converted").Render(tr), r.Converted)
	var copied []string
	for _, f := range r.Files {
		if f.Note != "" {
			nm, ok := r.msgs[f.Note]
			if !ok {
				nm = Msg{text: f.Note}
			}
			copied = append(copied, msg("import_pair", "%s: %s", f.Dst, nm).Render(tr))
		}
	}
	sec(msg("import_sec_copied", "Copied as they are (PageZero has no editor or converter for them)").Render(tr), copied)
	sec(msg("import_sec_skipped", "Skipped").Render(tr), r.Skipped)
	sec(msg("import_sec_warnings", "Warnings").Render(tr), r.Warnings)
	return b.String()
}

// Write creates the project in dir (made if needed): the files, converted
// where needed, pagezero.toml and IMPORT.md. Nothing is written outside dir.
// When a step fails, what this call made is removed again.
func Write(r *Result, dir string) error { return WriteIn(r, dir, nil) }

// WriteIn is Write with the report in the language of tr.
func WriteIn(r *Result, dir string, tr Translator) (err error) {
	if len(r.Files) > MaxFiles {
		return ErrTooBig
	}
	if len(r.Targets) == 0 {
		return ErrNoSources
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	var made []string // files and folders made here, in order
	defer func() {
		if err != nil {
			for i := len(made) - 1; i >= 0; i-- {
				_ = os.Remove(made[i])
			}
		}
	}()
	mkdirs := func(d string) error {
		var missing []string
		for p := d; ; p = filepath.Dir(p) {
			if _, e := os.Lstat(p); e == nil || filepath.Dir(p) == p {
				break
			}
			missing = append(missing, p)
		}
		for i := len(missing) - 1; i >= 0; i-- {
			if e := os.Mkdir(missing[i], 0o755); e != nil {
				return e
			}
			made = append(made, missing[i])
		}
		return nil
	}
	write := func(path string, data []byte) error {
		if e := mkdirs(filepath.Dir(path)); e != nil {
			return e
		}
		existed := false
		if _, e := os.Lstat(path); e == nil {
			existed = true
		}
		if e := os.WriteFile(path, data, 0o644); e != nil {
			return e
		}
		if !existed {
			made = append(made, path)
		}
		return nil
	}
	if err := mkdirs(root); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range r.Files {
		rel, err := SafeRel(f.Dst)
		if err != nil || seen[strings.ToLower(rel)] {
			r.warn(msg("import_n_not_copied_name", "%s: not copied (name refused or used twice)", f.Dst))
			continue
		}
		seen[strings.ToLower(rel)] = true
		data := f.Data
		if data == nil {
			var err error
			if data, err = readCapped(f.Src, MaxSourceFile); err != nil {
				r.warn(msg("import_n_not_copied_err", "%s: not copied (%v)", rel, err))
				continue
			}
		}
		if f.Convert {
			out, warns := convertBASIC(data)
			data = out
			for _, w := range warns {
				r.warn(msg("import_pair", "%s: %s", rel, w))
			}
			r.Converted = append(r.Converted, r.say(msg("import_n_basic_converted", "%s: BASIC macros turned into PageZero escapes, capitals lower-cased", rel)))
		}
		dst := filepath.Join(root, filepath.FromSlash(rel))
		if rr, err := filepath.Rel(root, dst); err != nil || strings.HasPrefix(rr, "..") {
			return ErrUnsafePath
		}
		if err := write(dst, data); err != nil {
			return err
		}
	}
	if err := write(filepath.Join(root, "pagezero.toml"), []byte(r.Toml())); err != nil {
		return err
	}
	return write(filepath.Join(root, "IMPORT.md"), []byte(r.ReportIn(tr)))
}

// Import converts the foreign project file and writes it below dest (see
// ResolveDest). It returns the folder made and the result.
func Import(file, dest string) (string, *Result, error) { return ImportIn(file, dest, nil) }

// ImportIn is Import with IMPORT.md in the language of tr.
func ImportIn(file, dest string, tr Translator) (string, *Result, error) {
	r, err := Convert(file)
	if err != nil {
		return "", nil, err
	}
	dir, err := ResolveDest(dest, r.Name)
	if err != nil {
		return "", nil, err
	}
	if src, e1 := filepath.Abs(filepath.Dir(file)); e1 == nil {
		if d, e2 := filepath.Abs(dir); e2 == nil && (d == src || strings.HasPrefix(d, src+string(filepath.Separator))) {
			// writing into the source folder would mix the files up
			return "", nil, ErrTargetInSrc
		}
	}
	if err := WriteIn(r, dir, tr); err != nil {
		return "", nil, err
	}
	return dir, r, nil
}

// addFile registers a file of the foreign project below root; it reports
// false (with a warning) when the path is refused or the file is missing.
func (r *Result) addFile(root, home, prefix, name string, convertBASIC bool) (string, bool) {
	rel, err := relUnder(name, home)
	if err != nil {
		r.warn(msg("import_n_path_refused", "%s: path refused (absolute or outside the project folder)", q(name)))
		return "", false
	}
	abs, err := resolve(root, rel)
	if err != nil {
		if errors.Is(err, ErrLinkOutside) {
			r.warn(msg("import_n_link_outside", "%s: skipped, a link in its path leads outside the project folder", rel))
		} else {
			r.warn(msg("import_n_not_found", "%s: file not found or not a regular file", rel))
		}
		return "", false
	}
	for _, f := range r.Files {
		if f.Src == abs {
			return f.Dst, true
		}
	}
	if len(r.Files) >= MaxFiles {
		r.warn(msg("import_n_too_many_file", "%s: too many files, the rest is skipped", rel))
		return "", false
	}
	f := File{Src: abs, Dst: prefix + rel, Kind: kindOf(rel)}
	if f.Kind == "basic" && convertBASIC {
		f.Convert = true
	}
	if f.Kind == "editor" {
		f.Note = r.say(msg("import_n_editor_kept", "editor file of %s, kept for reference", r.Format))
	}
	r.Files = append(r.Files, f)
	return f.Dst, true
}
