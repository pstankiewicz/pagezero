package settings

import (
	"fmt"
	"sort"
	"strings"
)

// ExomizerID is the packer ID of exomizer, which is built in: its program is
// Tools.Exomizer and its command line is made by PageZero. Every other packer
// is a Packer in Settings.Packers.
const ExomizerID = "exomizer"

// The other packers PageZero knows by name; like exomizer their program is a
// Tools setting and their command line is made by PageZero.
const (
	TSCrunchID = "tscrunch"
	DaliID     = "dali"
	ZX0ID      = "zx0"
)

// KnownPackerID reports whether id is a packer with its own Tools setting.
func KnownPackerID(id string) bool {
	return id == ExomizerID || id == TSCrunchID || id == DaliID || id == ZX0ID
}

// Limits of a Packer.
const (
	MaxPackers      = 16
	MaxPackerArgs   = 32
	MaxPackerArgLen = 512
	MaxPackerIDLen  = 32
)

// Placeholders of Packer.Args. {in} is the PRG to pack, {out} the file the
// packer must write, {start} the start address of the packed program as
// "0x0810" (a target without pack_start gives no value and the build refuses
// a packer whose arguments use {start}).
const (
	PackIn    = "{in}"
	PackOut   = "{out}"
	PackStart = "{start}"
)

// Packer is how a packer other than exomizer is set up. A project names it by
// its ID (`pack = "pucrunch"`); nothing else about it comes from the project.
//
//	[packers.pucrunch]
//	program = "/opt/pucrunch/pucrunch"
//	args = ["-c64", "{in}", "{out}"]
//
// Each argument may hold {in}, {out} and {start}; the packer must write {out}
// as a PRG. The arguments are passed as they are, without a shell.
type Packer struct {
	Program string   `toml:"program"`
	Args    []string `toml:"args"`
}

// ValidPackerID reports whether id can name a packer: 1 to 32 lower-case
// letters, digits, '-' and '_'.
func ValidPackerID(id string) bool {
	if id == "" || len(id) > MaxPackerIDLen {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func (s Settings) validatePackers() error {
	if len(s.Packers) > MaxPackers {
		return fmt.Errorf("settings: packers: more than %d packers", MaxPackers)
	}
	ids := make([]string, 0, len(s.Packers))
	for id := range s.Packers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !ValidPackerID(id) {
			return fmt.Errorf("settings: packers.%s: invalid packer ID (lower-case letters, digits, '-' and '_', up to %d)", id, MaxPackerIDLen)
		}
		if KnownPackerID(id) {
			return fmt.Errorf("settings: packers.%s: %s is set with tools.%s", id, id, id)
		}
		p := s.Packers[id]
		if err := checkValue(p.Program); err != nil {
			return fmt.Errorf("settings: packers.%s.program: %w", id, err)
		}
		if len(p.Args) > MaxPackerArgs {
			return fmt.Errorf("settings: packers.%s.args: more than %d arguments", id, MaxPackerArgs)
		}
		for _, a := range p.Args {
			if len(a) > MaxPackerArgLen || strings.ContainsAny(a, "\x00\r\n") {
				return fmt.Errorf("settings: packers.%s.args: an argument is too long or has a control character", id)
			}
		}
	}
	return nil
}
