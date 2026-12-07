package vim

import (
	"strings"
)

// Key mappings: the :map family. A mapping belongs to modes; when the keys
// typed start a mapping's left side, the machine waits for the rest (up to
// 'timeoutlen'), then the right side replaces them.

type mapModes uint8

const (
	mapN mapModes = 1 << iota // normal
	mapV                      // visual (Vim's x and v: there is no select mode)
	mapO                      // operator-pending
	mapI                      // insert and replace
	mapC                      // command line

	mapNVO = mapN | mapV | mapO
	mapIC  = mapI | mapC
)

type mapping struct {
	lhs, rhs []Key
	noremap  bool
	modes    mapModes
}

// Limits of the mappings: how many, and the keys of one side.
const (
	maxMaps    = 4096
	maxMapKeys = 4096
)

// mapKind is what a :map family command does.
type mapKind uint8

const (
	mapAdd mapKind = iota
	mapDel
	mapClear
)

type mapCmdDef struct {
	modes   mapModes
	noremap bool
	kind    mapKind
}

// mapCmds are the :map family by full name; "!" after map, noremap, unmap
// and mapclear means insert and command line mode.
var mapCmds = map[string]mapCmdDef{
	"map": {mapNVO, false, mapAdd}, "noremap": {mapNVO, true, mapAdd},
	"nmap": {mapN, false, mapAdd}, "nnoremap": {mapN, true, mapAdd},
	"vmap": {mapV, false, mapAdd}, "vnoremap": {mapV, true, mapAdd},
	"xmap": {mapV, false, mapAdd}, "xnoremap": {mapV, true, mapAdd},
	"omap": {mapO, false, mapAdd}, "onoremap": {mapO, true, mapAdd},
	"imap": {mapI, false, mapAdd}, "inoremap": {mapI, true, mapAdd},
	"cmap": {mapC, false, mapAdd}, "cnoremap": {mapC, true, mapAdd},
	"unmap": {mapNVO, false, mapDel}, "nunmap": {mapN, false, mapDel},
	"vunmap": {mapV, false, mapDel}, "xunmap": {mapV, false, mapDel},
	"ounmap": {mapO, false, mapDel}, "iunmap": {mapI, false, mapDel},
	"cunmap":   {mapC, false, mapDel},
	"mapclear": {mapNVO, false, mapClear}, "nmapclear": {mapN, false, mapClear},
	"vmapclear": {mapV, false, mapClear}, "xmapclear": {mapV, false, mapClear},
	"omapclear": {mapO, false, mapClear}, "imapclear": {mapI, false, mapClear},
	"cmapclear": {mapC, false, mapClear},
}

// mapCmd runs a :map family command (name is the full name). It returns a
// listing for a command without a right side.
func (sh *Shared) mapCmd(name string, bang bool, arg string) (list string, listed bool, err *setError) {
	def, ok := mapCmds[name]
	if !ok {
		return "", false, &setError{MsgNotEditorCommand, name}
	}
	modes := def.modes
	if bang {
		if name != "map" && name != "noremap" && name != "unmap" && name != "mapclear" {
			return "", false, &setError{MsgTrailing, "!"}
		}
		modes = mapIC
	}
	arg = strings.TrimLeft(arg, " \t")
	// The special arguments; <buffer> works as a global mapping.
	for {
		lower := strings.ToLower(arg)
		found := false
		for _, s := range []string{"<buffer>", "<silent>", "<nowait>", "<unique>", "<special>", "<script>"} {
			if strings.HasPrefix(lower, s) {
				arg = strings.TrimLeft(arg[len(s):], " \t")
				found = true
			}
		}
		if strings.HasPrefix(lower, "<expr>") {
			return "", false, &setError{MsgNotSupported, "<expr>"}
		}
		if !found {
			break
		}
	}
	switch def.kind {
	case mapClear:
		if arg != "" {
			return "", false, &setError{MsgTrailing, arg}
		}
		sh.clearModes(func(*mapping) bool { return true }, modes)
		return "", false, nil
	case mapDel:
		lhs := ParseKeys(unescapeBar(strings.TrimRight(arg, " \t")), sh.Opt.Leader)
		if len(lhs) == 0 {
			return "", false, &setError{MsgArgRequired, ""}
		}
		if !sh.clearModes(func(mp *mapping) bool { return keysEqual(mp.lhs, lhs) }, modes) {
			return "", false, &setError{MsgNoMapping, ""}
		}
		return "", false, nil
	}
	lhsText, rhsText := splitMapArg(arg)
	if lhsText == "" {
		return sh.listMaps(modes, nil), true, nil
	}
	lhs := ParseKeys(lhsText, sh.Opt.Leader)
	if len(lhs) > maxMapKeys {
		return "", false, &setError{MsgInvalidArgument, clip(lhsText, 40)}
	}
	if rhsText == "" {
		return sh.listMaps(modes, lhs), true, nil
	}
	rhs := ParseKeys(unescapeBar(rhsText), sh.Opt.Leader)
	if len(rhs) > maxMapKeys {
		return "", false, &setError{MsgInvalidArgument, clip(rhsText, 40)}
	}
	if strings.EqualFold(rhsText, "<nop>") {
		rhs = []Key{{R: KeyNop}}
	}
	sh.clearModes(func(mp *mapping) bool { return keysEqual(mp.lhs, lhs) }, modes)
	if len(sh.maps) >= maxMaps {
		return "", false, &setError{MsgInvalidArgument, clip(lhsText, 40)}
	}
	sh.maps = append(sh.maps, mapping{lhs: lhs, rhs: rhs, noremap: def.noremap, modes: modes})
	return "", false, nil
}

// clearModes takes modes away from the mappings sel picks, dropping those
// left with none. It reports whether one was changed.
func (sh *Shared) clearModes(sel func(*mapping) bool, modes mapModes) bool {
	changed := false
	keep := sh.maps[:0]
	for _, mp := range sh.maps {
		if sel(&mp) && mp.modes&modes != 0 {
			mp.modes &^= modes
			changed = true
		}
		if mp.modes != 0 {
			keep = append(keep, mp)
		}
	}
	clear(sh.maps[len(keep):])
	sh.maps = keep
	return changed
}

// splitMapArg splits "lhs rhs" at the first blank that is not escaped with
// a backslash or Ctrl-V. The right side keeps its trailing blanks, as in Vim.
func splitMapArg(s string) (lhs, rhs string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', 0x16:
			if i+1 < len(s) {
				i++
			}
		case ' ', '\t':
			return s[:i], strings.TrimLeft(s[i+1:], " \t")
		}
	}
	return s, ""
}

// unescapeBar turns "\|" into "|" (the command line keeps it to tell it
// from the command separator).
func unescapeBar(s string) string {
	if !strings.Contains(s, `\|`) {
		return s
	}
	return strings.ReplaceAll(s, `\|`, "|")
}

// listMaps lists the mappings of modes, those starting with prefix only
// when it is not nil.
func (sh *Shared) listMaps(modes mapModes, prefix []Key) string {
	var b strings.Builder
	for _, mp := range sh.maps {
		if mp.modes&modes == 0 || len(prefix) > 0 && (len(mp.lhs) < len(prefix) || !keysEqual(mp.lhs[:len(prefix)], prefix)) {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(modeLetters(mp.modes))
		b.WriteString("  ")
		lhs := KeysString(mp.lhs)
		b.WriteString(lhs)
		for i := len(lhs); i < 12; i++ {
			b.WriteByte(' ')
		}
		if mp.noremap {
			b.WriteString(" * ")
		} else {
			b.WriteString("   ")
		}
		if len(mp.rhs) == 1 && mp.rhs[0].R == KeyNop {
			b.WriteString("<Nop>")
		} else {
			b.WriteString(clip(KeysString(mp.rhs), 200))
		}
	}
	return b.String()
}

func modeLetters(m mapModes) string {
	switch m {
	case mapNVO:
		return " "
	case mapIC:
		return "!"
	}
	var b strings.Builder
	for _, x := range []struct {
		m mapModes
		c byte
	}{{mapN, 'n'}, {mapV, 'v'}, {mapO, 'o'}, {mapI, 'i'}, {mapC, 'c'}} {
		if m&x.m != 0 {
			b.WriteByte(x.c)
		}
	}
	return b.String()
}

// mapMode returns the mode mappings are looked up in now; false when a key
// cannot be mapped (the second key of "g", a character argument ...).
func (m *Machine) mapMode() (mapModes, bool) {
	switch m.mode {
	case Insert, Replace:
		return mapI, true
	case CmdLine:
		return mapC, true
	}
	if m.cf != nil {
		return 0, false
	}
	p := m.pend
	i := 0
	if len(p) > 0 && p[0].Is('"') {
		if len(p) < 2 {
			return 0, false
		}
		i = 2
	}
	_, i = readCount(p, i)
	if i == len(p) {
		if m.isVisual() {
			return mapV, true
		}
		return mapN, true
	}
	if !m.isVisual() && opPending(p) {
		return mapO, true
	}
	return 0, false
}

// matchMap looks for a mapping at the start of the input. It returns the
// longest mapping whose left side the input starts with, the number of keys
// it takes, and whether a longer mapping may still match (wait for a key).
func (m *Machine) matchMap() (*mapping, int, bool) {
	if len(m.sh.maps) == 0 {
		return nil, 0, false
	}
	mode, ok := m.mapMode()
	if !ok {
		return nil, 0, false
	}
	var best *mapping
	wait := false
	for i := range m.sh.maps {
		mp := &m.sh.maps[i]
		if mp.modes&mode == 0 || len(mp.lhs) == 0 {
			continue
		}
		n := 0
		for n < len(mp.lhs) && n < m.in.len() && (n == 0 || !m.in.at(n).noremap) &&
			m.in.at(n).k.Normal() == mp.lhs[n].Normal() {
			n++
		}
		switch {
		case n == len(mp.lhs):
			if best == nil || len(mp.lhs) > len(best.lhs) {
				best = mp
			}
		case n == m.in.len():
			wait = true
		}
	}
	if best != nil {
		return best, len(best.lhs), wait
	}
	return nil, 0, wait
}
