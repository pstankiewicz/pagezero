// Package guest is the pattern for a language whose interpreter runs inside
// the emulator (durexForth now; COMAL 80, Logo and Pascal follow). PageZero
// does not compile such a language. The build writes a disk image with the
// project's source files converted to what the interpreter reads, and a Run
// that says what the IDE does next: start VICE with the interpreter's image
// (a cartridge the user supplies, settings key images.<ID>), attach the disk
// as unit 8, wait until the interpreter shows its prompt, and type the
// command that loads and starts the program into the keyboard buffer.
//
// What the interpreter prints on its screen is not parsed; an error shows up
// in the emulator window only (see ReadScreenLine for the one optional
// exception).
package guest

import (
	"fmt"
	"path"
	"strings"
	"time"

	"pagezero/internal/disk"
)

// Spec describes one language of this kind.
type Spec struct {
	ID    string // "forth"
	Name  string // "durexForth"
	Image string // the settings key images.<Image> of the interpreter
	// Exts are the source file extensions, lower case with the dot.
	Exts []string
	// Prepare, when not nil, runs on every source before Encode (COMAL
	// numbers its lines there); an error stops the build.
	Prepare func(src []byte) ([]byte, *PrepareError)
	// Quote says the file name is typed in double quotes (enter "main").
	Quote bool
	// After, when not empty, is a second line typed after Command (run).
	After string
	// Boot lists steps typed before the interpreter's own Ready banner, for
	// an interpreter that is itself loaded from a disk (Logo): each step
	// waits for its Ready text, then types its Keys.
	Boot []Step
	// ImageDisk says the image of Image is a disk, not a cartridge: it is
	// attached read only to unit 8, and the built disk goes to unit 9.
	ImageDisk bool
	// Timeout bounds the wait for Ready; 0 means the default of the IDE.
	Timeout time.Duration
	// DiskExt is added to the name of every file on the disk (".logo").
	DiskExt string
	// TypedKeys, when not nil, makes the keys typed after Ready from the
	// sources themselves (the interpreter has no way to load them from the
	// disk); the problems it returns are build errors. No start wrapper is
	// written then. start is the command to run last, "" for none.
	TypedKeys func(srcs []Source, start string) (keys string, problems []string)
	// StartLast makes the start line a Run.Last of its own: the IDE types it
	// once the keys have been read and the emulator is back at normal speed.
	StartLast bool
	// Encode converts a source text to the contents of its disk file and
	// counts the characters it could not represent.
	Encode func(src []byte) (data []byte, bad int)
	// Type is the file type on the disk (the interpreter reads PRG or SEQ).
	Type disk.FileType
	// Ready is lower case text the screen shows when the interpreter is up
	// (the boot banner); the IDE types after it appears or after Timeout.
	Ready string
	// Command is what is typed to load the main file, e.g. "include main".
	Command string
	// StartLoader, when not empty, is the name of the wrapper file the build
	// writes when the project names a start word; it holds Command and the
	// word, and Command is typed with this name.
	StartLoader string
	// WrapperText is the text of the wrapper file for the main file and the
	// start word.
	WrapperText func(main, start string) string
}

// PrepareError is what Spec.Prepare reports; Line is 1-based, 0 for none.
type PrepareError struct {
	Key, Arg, Msg string
	Line          int
}

// Step is one wait-then-type of a Run.
type Step struct {
	Ready   string // lower case screen text to wait for
	Keys    string // typed once Ready shows (or after Timeout)
	Timeout time.Duration
}

// Source is one file of the project to put on the disk.
type Source struct {
	Path string // project-relative, slash-separated
	Data []byte
}

// Run says how the IDE starts the program inside the interpreter.
type Run struct {
	ID    string // Spec.ID
	Name  string // Spec.Name
	Image string // the settings key images.<Image>
	Keys  string // typed into the keyboard buffer once the interpreter is ready
	Ready string // see Spec.Ready
	// Boot, ImageDisk and Timeout come from the Spec (see there).
	Boot      []Step
	ImageDisk bool
	Timeout   time.Duration
	// Last, when not empty, is typed after Keys have been processed and the
	// warp mode of the boot is off (the start command of the program).
	Last string
}

// Problem is a thing wrong with one source file; Key is a message key of the
// build (bld_guest_*), Arg its value.
type Problem struct {
	Path, Key, Arg, Msg string
	Line                int // 1-based line of the source, 0 for none
}

// DiskName is the name a source gets on the disk: its file name without the
// extension, in lower case (the interpreters read lower case names).
func DiskName(p string) string {
	base := path.Base(strings.ReplaceAll(p, `\`, "/"))
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		base = base[:i]
	}
	return strings.ToLower(base)
}

// BuildDisk writes the disk image of a program: every source as a file named
// by DiskName (the first source is the main file), and the wrapper file when
// start is not empty. label is the name of the disk. It returns the image,
// the Run and the problems; with problems there is no image.
func BuildDisk(s Spec, label string, srcs []Source, start string) ([]byte, Run, []Problem) {
	var probs []Problem
	run := Run{ID: s.ID, Name: s.Name, Image: s.Image, Ready: s.Ready, Boot: s.Boot, ImageDisk: s.ImageDisk, Timeout: s.Timeout}
	if len(srcs) == 0 {
		return nil, run, []Problem{{Key: "bld_guest_no_source", Msg: "no source files"}}
	}
	w, err := disk.New(disk.Options{Name: label, ID: "01", Format: disk.D64})
	if err != nil {
		return nil, run, []Problem{{Key: "bld_guest_disk", Arg: err.Error(), Msg: err.Error()}}
	}
	for _, src := range srcs {
		name := DiskName(src.Path) + s.DiskExt
		body := src.Data
		if s.Prepare != nil {
			var pe *PrepareError
			if body, pe = s.Prepare(body); pe != nil {
				probs = append(probs, Problem{Path: src.Path, Key: pe.Key, Arg: pe.Arg, Msg: src.Path + ": " + pe.Msg, Line: pe.Line})
				continue
			}
		}
		data, _ := s.Encode(body)
		if err := w.Add(name, s.Type, data); err != nil {
			k := disk.Problem(err)
			arg := k.Arg
			if arg == "" {
				arg = src.Path
			}
			probs = append(probs, Problem{Path: src.Path, Key: k.Key, Arg: arg, Msg: fmt.Sprintf("%s: %v", src.Path, err)})
		}
	}
	main := DiskName(srcs[0].Path)
	run.Keys = s.keys(main)
	if s.TypedKeys != nil {
		st := start
		if s.StartLast {
			st = ""
			if start != "" {
				run.Last = strings.ToUpper(start) + "\n"
			}
		}
		keys, tp := s.TypedKeys(srcs, st)
		run.Keys = keys
		for _, m := range tp {
			probs = append(probs, Problem{Path: srcs[0].Path, Key: "bld_guest_typed", Arg: m, Msg: m})
		}
	} else if start != "" && s.StartLoader != "" && s.WrapperText != nil {
		data, _ := s.Encode([]byte(s.WrapperText(main, start)))
		if err := w.Add(s.StartLoader, s.Type, data); err != nil {
			probs = append(probs, Problem{Path: srcs[0].Path, Key: "bld_guest_loader", Arg: s.StartLoader, Msg: err.Error()})
		}
		run.Keys = s.keys(s.StartLoader)
	}
	if len(probs) > 0 {
		return nil, run, probs
	}
	img, err := w.Image()
	if err != nil {
		k := disk.Problem(err)
		return nil, run, []Problem{{Key: k.Key, Arg: k.Arg, Msg: err.Error()}}
	}
	return img, run, nil
}

// keys is what is typed to load the file name and start it.
func (s Spec) keys(name string) string {
	n := typed(name)
	if s.Quote {
		n = "\"" + n + "\""
	}
	k := s.Command + " " + n + "\n"
	if s.After != "" {
		k += s.After + "\n"
	}
	return k
}
