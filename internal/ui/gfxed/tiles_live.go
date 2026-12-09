package gfxed

import (
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/live"
)

// Live editing of a tile/map project: the character images are written to
// the character set in the emulator's memory, only the bytes that changed
// since the last write. A project is edited by structural steps too (adding
// and removing characters, Optimise, undo), which the byte level change
// tracking of the model does not follow, so what was sent last is kept and the
// next write is the difference to it. The map and the tiles are not sent:
// where a game keeps its screen is its own layout. The colour of every
// character goes to colour RAM only when the user asks (see SetLiveColours).

// defaultCharsAddr is where the characters go when the project has no
// address of its own: the usual place of a custom character set.
const defaultCharsAddr = 0x2000

// SetLiveColours switches the writing of the character colours to colour RAM
// on or off. The colours go to the colour address plus the character number,
// as there is no way to know which screen cell shows which character.
func (e *Editor) SetLiveColours(on bool) {
	if e.Kind != KindTiles || e.tiles.liveColours == on {
		return
	}
	e.tiles.liveColours = on
	e.tiles.liveCol = nil
	e.rev++
	if on && e.Live && e.Push != nil {
		if w := e.tileLiveWrites(); len(w) > 0 {
			if err := e.Push(w); err != nil {
				e.tiles.liveData, e.tiles.liveCol = nil, nil
				e.msg = e.tr.TF("gfx_live_error", map[string]any{"Err": err})
			}
		}
	}
}

// LiveColours reports whether the character colours are written to colour
// RAM.
func (e *Editor) LiveColours() bool { return e.tiles.liveColours }

// tileLiveWrites returns the memory writes that bring the emulator up to date
// with the characters (and their colours, when on), and remembers what they
// say.
func (e *Editor) tileLiveWrites() []live.Write {
	t := &e.tiles
	var ps []gfx.Patch
	chars := e.tm.Bytes(gfx.PartData)
	ps = append(ps, diffPatches(gfx.PartData, t.liveData, chars)...)
	t.liveData = chars
	if t.liveColours {
		cols := e.tm.Bytes(gfx.PartColour)
		for i := range cols {
			cols[i] &= 15 // the high nibble is the material, not in colour RAM
		}
		ps = append(ps, diffPatches(gfx.PartColour, t.liveCol, cols)...)
		t.liveCol = cols
	}
	return e.liveMap().Writes(ps)
}

// diffPatches returns the runs of bytes of now that differ from before (what
// was sent last; nil when nothing was).
func diffPatches(part gfx.Part, before, now []byte) []gfx.Patch {
	var out []gfx.Patch
	for i := 0; i < len(now); {
		if i < len(before) && before[i] == now[i] {
			i++
			continue
		}
		j := i + 1
		for j < len(now) && (j >= len(before) || before[j] != now[j]) {
			j++
		}
		out = append(out, gfx.Patch{Part: part, Addr: i, Bytes: append([]byte(nil), now[i:j]...)})
		i = j
	}
	return out
}
