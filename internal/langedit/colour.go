package langedit

import (
	"strconv"

	"pagezero/internal/machine"
)

// colourHover is the line of the hover of a number that can be a colour of
// the machine m, "" when it cannot be one.
//
//   - Plus/4: a TED colour byte, 0-127: the hue (bits 0-3) and the luminance
//     (bits 4-6).
//   - VIC-20: 0-15, the 16 colours of the VIC; a character uses only 0-7.
//   - C64 and C128: 0-15 with the VIC-II names. The C128's VDC (80 columns)
//     has other colours (RGBI), but a number says nothing of the chip it is
//     written to, so the VIC-II names are what the hover gives.
func colourHover(env Env, m machine.Profile, v int) string {
	switch m.ID {
	case machine.Plus4ID:
		if v < 0 || v > 127 {
			return ""
		}
		return env.TF("lang_hover_colour_ted", map[string]any{
			"Name": tedHue(env, v&15), "Lum": strconv.Itoa(v >> 4 & 7)})
	case machine.VIC20ID:
		if v < 0 || v > 15 {
			return ""
		}
		if v > 7 {
			return env.TF("lang_hover_colour_vic20_aux", map[string]any{"Name": vic20Colour(env, v)})
		}
		return env.TF("lang_hover_colour", map[string]any{"Name": vic20Colour(env, v)})
	}
	if v < 0 || v > 15 {
		return ""
	}
	return env.TF("lang_hover_colour", map[string]any{"Name": c64Colour(env, v)})
}

// The names of the colours of each machine's palette, one call for each ID
// so that the locale check sees every ID is used.
// c64Colour is the name of the VIC-II's colour v (0-15).
func c64Colour(env Env, v int) string {
	switch v {
	case 0:
		return env.TF("gfx_colour_0", nil)
	case 1:
		return env.TF("gfx_colour_1", nil)
	case 2:
		return env.TF("gfx_colour_2", nil)
	case 3:
		return env.TF("gfx_colour_3", nil)
	case 4:
		return env.TF("gfx_colour_4", nil)
	case 5:
		return env.TF("gfx_colour_5", nil)
	case 6:
		return env.TF("gfx_colour_6", nil)
	case 7:
		return env.TF("gfx_colour_7", nil)
	case 8:
		return env.TF("gfx_colour_8", nil)
	case 9:
		return env.TF("gfx_colour_9", nil)
	case 10:
		return env.TF("gfx_colour_10", nil)
	case 11:
		return env.TF("gfx_colour_11", nil)
	case 12:
		return env.TF("gfx_colour_12", nil)
	case 13:
		return env.TF("gfx_colour_13", nil)
	case 14:
		return env.TF("gfx_colour_14", nil)
	case 15:
		return env.TF("gfx_colour_15", nil)
	}
	return ""
}

// vic20Colour is the name of the VIC's colour v (0-15).
func vic20Colour(env Env, v int) string {
	switch v {
	case 0:
		return env.TF("colour_vic20_0", nil)
	case 1:
		return env.TF("colour_vic20_1", nil)
	case 2:
		return env.TF("colour_vic20_2", nil)
	case 3:
		return env.TF("colour_vic20_3", nil)
	case 4:
		return env.TF("colour_vic20_4", nil)
	case 5:
		return env.TF("colour_vic20_5", nil)
	case 6:
		return env.TF("colour_vic20_6", nil)
	case 7:
		return env.TF("colour_vic20_7", nil)
	case 8:
		return env.TF("colour_vic20_8", nil)
	case 9:
		return env.TF("colour_vic20_9", nil)
	case 10:
		return env.TF("colour_vic20_10", nil)
	case 11:
		return env.TF("colour_vic20_11", nil)
	case 12:
		return env.TF("colour_vic20_12", nil)
	case 13:
		return env.TF("colour_vic20_13", nil)
	case 14:
		return env.TF("colour_vic20_14", nil)
	case 15:
		return env.TF("colour_vic20_15", nil)
	}
	return ""
}

// tedHue is the name of the TED's hue v (0-15).
func tedHue(env Env, v int) string {
	switch v {
	case 0:
		return env.TF("colour_ted_0", nil)
	case 1:
		return env.TF("colour_ted_1", nil)
	case 2:
		return env.TF("colour_ted_2", nil)
	case 3:
		return env.TF("colour_ted_3", nil)
	case 4:
		return env.TF("colour_ted_4", nil)
	case 5:
		return env.TF("colour_ted_5", nil)
	case 6:
		return env.TF("colour_ted_6", nil)
	case 7:
		return env.TF("colour_ted_7", nil)
	case 8:
		return env.TF("colour_ted_8", nil)
	case 9:
		return env.TF("colour_ted_9", nil)
	case 10:
		return env.TF("colour_ted_10", nil)
	case 11:
		return env.TF("colour_ted_11", nil)
	case 12:
		return env.TF("colour_ted_12", nil)
	case 13:
		return env.TF("colour_ted_13", nil)
	case 14:
		return env.TF("colour_ted_14", nil)
	case 15:
		return env.TF("colour_ted_15", nil)
	}
	return ""
}
