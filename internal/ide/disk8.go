package ide

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/project"
)

// DriveSpec is what a start asks for drive 8, besides the program: the
// disk8 and drive8 of a run (MCP) or of the target's keys. Both empty asks
// for nothing.
type DriveSpec struct {
	// Disk8 is the name of a disk target (built first) or a path of the
	// project to a disk image.
	Disk8 string
	// Drive8 is "" or project.Drive8None.
	Drive8 string
}

// Any reports whether the spec asks for anything.
func (d DriveSpec) Any() bool { return d.Disk8 != "" || d.Drive8 != "" }

// Drive8 is a resolved DriveSpec: the absolute path of the image to attach
// (empty: none) and whether drive 8 is off.
type Drive8 struct {
	Path string
	None bool
}

// Any reports whether the start has to change drive 8.
func (d Drive8) Any() bool { return d.Path != "" || d.None }

// ParseDrive8 checks a drive8 value: "" or "none" (any case). It returns
// the value in its canonical form.
func ParseDrive8(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	if strings.EqualFold(s, project.Drive8None) {
		return project.Drive8None, nil
	}
	return "", fmt.Errorf("drive8 is %q (the only value) or left out", project.Drive8None)
}

// EffectiveDrive merges what a call asks with the keys of the target: a
// call that gives disk8 or drive8 replaces both keys of the target (the two
// are one choice), otherwise the target's keys apply. A target that does not
// exist has none.
func EffectiveDrive(p *project.Project, target string, ask DriveSpec) DriveSpec {
	if ask.Any() {
		return ask
	}
	if t, ok := p.Target(target); ok {
		return DriveSpec{Disk8: t.Disk8, Drive8: t.Drive8}
	}
	return DriveSpec{}
}

// ResolveDrive8 turns spec into a Drive8. build builds a disk target and
// returns the path of its output (absolute, or relative to the project);
// self is the target that is run, which cannot be its own disk. Every error
// says what is wrong with the value.
func ResolveDrive8(ctx context.Context, p *project.Project, self string, spec DriveSpec, build func(name string) (string, error)) (Drive8, error) {
	v, err := ParseDrive8(spec.Drive8)
	if err != nil {
		return Drive8{}, err
	}
	none := v != ""
	if spec.Disk8 == "" {
		return Drive8{None: none}, nil
	}
	if none {
		return Drive8{}, errors.New(`disk8 and drive8 "none" exclude each other: a disk cannot go into a drive that is off`)
	}
	if len(spec.Disk8) > project.MaxDisk8Len {
		return Drive8{}, fmt.Errorf("disk8 is longer than %d characters", project.MaxDisk8Len)
	}
	if t, ok := p.Target(spec.Disk8); ok {
		if strings.EqualFold(t.Name, self) {
			return Drive8{}, fmt.Errorf("disk8 %q is the target that runs; name a disk target or a path", clip(spec.Disk8))
		}
		if t.Language != project.LangDisk {
			return Drive8{}, fmt.Errorf("disk8 target %q is not a disk target (language %q)", t.Name, t.Language)
		}
		out, err := build(t.Name)
		if err != nil {
			return Drive8{}, fmt.Errorf("disk8 target %q: %s", t.Name, clip(err.Error()))
		}
		if !project.IsDiskImageExt(filepath.Ext(out)) {
			return Drive8{}, fmt.Errorf("disk8 target %q builds %s, not a disk image", t.Name, clip(filepath.Ext(out)))
		}
		if !filepath.IsAbs(out) {
			abs, err := p.Resolve(filepath.ToSlash(out))
			if err != nil {
				return Drive8{}, fmt.Errorf("disk8 target %q: its output is not inside the project", t.Name)
			}
			out = abs
		}
		return Drive8{Path: out}, nil
	}
	rel, err := project.CheckDisk8Path(spec.Disk8)
	if err != nil {
		return Drive8{}, fmt.Errorf("%s (disk8 is the name of a disk target or a path inside the project)", clip(err.Error()))
	}
	abs, err := p.Resolve(rel)
	if err != nil {
		return Drive8{}, fmt.Errorf("disk8 %q is not a path inside the project: %s", clip(spec.Disk8), clip(err.Error()))
	}
	st, err := os.Stat(abs)
	if err != nil || !st.Mode().IsRegular() {
		return Drive8{}, fmt.Errorf("disk8 %q is not an existing file; build a disk target and name it, or create the image first", clip(spec.Disk8))
	}
	return Drive8{Path: abs}, nil
}

// CheckOwnDrive refuses a Drive8 that clashes with the program itself: a
// disk image run from drive 8 (own, the absolute path of its output, "" when
// the program is not a disk) cannot have another disk or no drive. The same
// disk as the program is no clash.
func (d Drive8) CheckOwnDrive(own string) error {
	if !d.Any() || own == "" {
		return nil
	}
	if d.None {
		return errors.New(`drive8 "none" cannot go with a program that runs from a disk in drive 8`)
	}
	if !samePathFile(d.Path, own) {
		return errors.New("disk8 names another disk, but the program is a disk image that already sits in drive 8; use a PRG or cartridge target, or leave disk8 out")
	}
	return nil
}

func samePathFile(a, b string) bool {
	if a == b {
		return true
	}
	sa, ea := os.Stat(a)
	sb, eb := os.Stat(b)
	return ea == nil && eb == nil && os.SameFile(sa, sb)
}
