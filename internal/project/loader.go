package project

import (
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/disk"
	"pagezero/internal/toolchain"
)

// Loaders a disk target may name. The program is never in the project: it is
// the user's tools.<loader> setting.
const LoaderSpindle = "spindle"

// Loaders lists the IRQ loaders a disk target may name.
var Loaders = []string{LoaderSpindle}

// MaxLoaderParts bounds the parts of one loader disk.
const MaxLoaderParts = toolchain.MaxSpindleParts

// LoaderPart is one chunk of a trackmo disk. Exactly one of Target and File
// is set. Parts are loaded in the order listed: the first call is made by the
// boot program, every part after it is one loader call of the demo, unless
// WithPrevious puts it in the call of the part before.
type LoaderPart struct {
	// Target is a target that writes a .prg; its program is loaded at its own
	// load address.
	Target string `toml:"target"`
	// File is a file of the project. Load is its load address (0: the first
	// two bytes of the file, as in a PRG); Offset and Length select a piece
	// of it (Length 0: to the end).
	File   string `toml:"file"`
	Load   int    `toml:"load"`
	Offset int    `toml:"offset"`
	Length int    `toml:"length"`
	// WithPrevious loads this part in the same loader call as the part before.
	WithPrevious bool `toml:"with_previous"`
}

// loaderFieldsSet reports whether a field that only a loader disk uses is set.
func (t *Target) loaderFieldsSet() bool {
	return len(t.Parts) > 0 || t.Entry != 0 || t.ResidentPage != 0 || t.BufferPage != 0 || t.ZeroPage != 0 || t.Squeeze
}

// checkLoader validates a disk target that names a loader and fills in the
// disk defaults. The targets the parts name are checked once all targets are
// known (checkLoaderTargets).
func checkLoader(t *Target, field, root string, fold bool, add addFunc, addErr func(field string, err error)) {
	if !contains(Loaders, t.Loader) {
		add(field+".loader", "prj_loader", fmt.Sprintf("%q", t.Loader), "unknown loader %q (%s)", t.Loader, strings.Join(Loaders, ", "))
	}
	if t.TapeFormat() != "" || !strings.EqualFold(filepath.Ext(t.Output), ".d64") {
		add(field+".output", "prj_loader_output", "", "a loader disk is a .d64 file")
	}
	if len(t.Programs) > 0 || len(t.Files) > 0 || t.ErrorInfo || t.Interleave != 0 || t.TapeNTSC {
		add(field, "prj_loader_files", "", "a loader disk lists what goes on it in parts, not in programs or files")
	}
	if t.DiskName == "" {
		t.DiskName = t.Name
		if len(t.DiskName) > disk.MaxNameLen {
			t.DiskName = t.DiskName[:disk.MaxNameLen]
		}
	}
	if t.DiskID == "" {
		t.DiskID = "01"
	}
	if t.Tracks == 0 {
		t.Tracks = 35
	}
	if t.Tracks != 35 && t.Tracks != 40 {
		add(field+".tracks", "prj_loader_tracks", fmt.Sprint(t.Tracks), "a loader disk has 35 or 40 tracks, not %d", t.Tracks)
	}
	if _, err := disk.New(disk.Options{Name: t.DiskName, ID: t.DiskID, Tracks: 35, Format: disk.D64}); err != nil {
		if strings.HasPrefix(err.Error(), "disk ID") {
			addErr(field+".disk_id", disk.Problem(err))
		} else {
			addErr(field+".disk_name", disk.Problem(err))
		}
	}
	if t.Entry < 0 || t.Entry > 0xffff {
		add(field+".entry", "prj_loader_entry", fmt.Sprint(t.Entry), "entry %d is outside 0-65535", t.Entry)
	}
	page := func(name string, v int) {
		if v != 0 && (v < 2 || v > 0xff || v&0xf0 == 0xd0) {
			add(field+"."+name, "prj_loader_page", fmt.Sprintf("%s = %d", name, v), "%s %d is not a page the loader can use (2-255, not $D0-$DF)", name, v)
		}
	}
	page("resident_page", t.ResidentPage)
	page("buffer_page", t.BufferPage)
	if t.ResidentPage == 8 || t.ResidentPage == 9 {
		add(field+".resident_page", "prj_loader_resident", "", "the resident page collides with the boot program ($0800-$09FF)")
	}
	res, buf := t.ResidentPage, t.BufferPage
	if res == 0 {
		res = 2
	}
	if buf == 0 {
		buf = 3
	}
	if res == buf {
		add(field+".buffer_page", "prj_loader_same_page", "", "the resident page and the buffer page must differ")
	}
	if t.ZeroPage != 0 && (t.ZeroPage < 2 || t.ZeroPage > 0xfb) {
		add(field+".zero_page", "prj_loader_zp", fmt.Sprint(t.ZeroPage), "zero_page %d is outside 2-251 (the loader uses five bytes)", t.ZeroPage)
	}
	if len(t.Parts) == 0 {
		add(field+".parts", "prj_loader_no_parts", "", "a loader disk needs at least one part")
		return
	}
	if len(t.Parts) > MaxLoaderParts {
		add(field+".parts", "prj_loader_many", fmt.Sprint(MaxLoaderParts), "too many parts (limit %d)", MaxLoaderParts)
		return
	}
	for j := range t.Parts {
		pt := &t.Parts[j]
		f := fmt.Sprintf("%s.parts[%d]", field, j)
		if j == 0 && pt.WithPrevious {
			add(f+".with_previous", "prj_loader_first", "", "the first part cannot be loaded with a part before it")
		}
		switch {
		case (pt.Target == "") == (pt.File == ""):
			add(f, "prj_loader_part", "", "a part names exactly one of target and file")
		case pt.Target != "":
			if samePath(pt.Target, t.Name, fold) {
				add(f+".target", "prj_disk_self", "", "a disk cannot hold itself")
			}
			if pt.Load != 0 || pt.Offset != 0 || pt.Length != 0 {
				add(f, "prj_loader_target_fields", "", "a part that names a target is loaded at the address of its program; load, offset and length apply to file parts")
			}
		default:
			if _, err := resolveIn(root, pt.File, fold); err != nil {
				addErr(f+".file", err)
			} else if strings.ContainsAny(pt.File, "\"") {
				add(f+".file", "prj_loader_name", fmt.Sprintf("%q", pt.File), "the file name %q cannot be used in a loader script", pt.File)
			}
			if pt.Load < 0 || pt.Load > 0xffff {
				add(f+".load", "prj_loader_range", fmt.Sprint(pt.Load), "load %d is outside 0-65535", pt.Load)
			}
			if pt.Offset < 0 {
				add(f+".offset", "prj_loader_range", fmt.Sprint(pt.Offset), "offset %d is negative", pt.Offset)
			}
			if pt.Length < 0 || pt.Length > 0xffff {
				add(f+".length", "prj_loader_range", fmt.Sprint(pt.Length), "length %d is outside 0-65535", pt.Length)
			}
		}
	}
}

// checkLoaderTargets checks the targets the parts of every loader disk name.
func checkLoaderTargets(p *Project, fold bool, add addFunc) {
	for i := range p.Targets {
		t := &p.Targets[i]
		for j, pt := range t.Parts {
			if pt.Target == "" {
				continue
			}
			f := fmt.Sprintf("targets[%d].parts[%d].target", i, j)
			ref, ok := p.target(pt.Target, fold)
			switch {
			case !ok:
				add(f, "prj_disk_no_target", fmt.Sprintf("%q", pt.Target), "no target %q", pt.Target)
			case !strings.EqualFold(filepath.Ext(ref.Output), ".prg"):
				add(f, "prj_loader_not_prg", fmt.Sprintf("%q", pt.Target), "target %q does not write a .prg program", pt.Target)
			}
		}
	}
}
