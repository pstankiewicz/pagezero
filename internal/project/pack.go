package project

import (
	"fmt"

	"pagezero/internal/toolchain"
)

// MaxPackOptions bounds pack_options.
const MaxPackOptions = toolchain.MaxPackOptions

// checkPack validates pack, pack_start and pack_options of a target. Whether
// the packer exists is the user's settings' business and is checked when the
// build runs.
func checkPack(t *Target, field string, add addFunc) {
	if t.Pack == "" {
		if t.PackStart != 0 || len(t.PackOptions) > 0 {
			add(field+".pack", "prj_pack_fields", "", "pack_start and pack_options need pack")
		}
		return
	}
	if !validPackID(t.Pack) {
		add(field+".pack", "prj_pack", fmt.Sprintf("%q", t.Pack), "invalid packer name %q (lower-case letters, digits, '-' and '_'; set the packer up in the user settings)", t.Pack)
	}
	if t.Language == LangDisk || t.Language == LangCart {
		add(field+".pack", "prj_pack_lang", "", "a disk or cartridge target cannot be packed; pack the programs on it instead")
	}
	if t.PackStart < 0 || t.PackStart > 0xFFFF {
		add(field+".pack_start", "prj_pack_start", fmt.Sprint(t.PackStart), "address %d is outside 0-65535", t.PackStart)
	}
	if len(t.PackOptions) > MaxPackOptions {
		add(field+".pack_options", "prj_pack_many", fmt.Sprint(MaxPackOptions), "too many packer options (limit %d)", MaxPackOptions)
		t.PackOptions = t.PackOptions[:MaxPackOptions]
	}
	if len(t.PackOptions) > 0 && !toolchain.IsSFXPacker(t.Pack) {
		add(field+".pack_options", "prj_pack_fields", "", "pack_options apply to pack = \"exomizer\", \"tscrunch\" and \"dali\" only; other packers are set up in the user settings")
		return
	}
	for j, o := range t.PackOptions {
		if !toolchain.PackerOption(t.Pack, o) {
			add(fmt.Sprintf("%s.pack_options[%d]", field, j), "prj_pack_option", fmt.Sprintf("%q", o), "packer option %q is not allowed in a project file", o)
		}
	}
	if t.Pack == toolchain.PackZX0 {
		add(field+".pack", "prj_pack_data", "", "zx0 makes data only, not a program that runs; use tscrunch, dali or exomizer")
	}
}

// validPackID reports whether s can name a packer.
func validPackID(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
