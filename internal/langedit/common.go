package langedit

import (
	"strconv"
	"strings"

	"pagezero/internal/c64/memmap"
	"pagezero/internal/machine"
)

// hex2 is v in at least two upper case hex digits.
func hex2(v int) string {
	s := strings.ToUpper(strconv.FormatInt(int64(v), 16))
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}

func colourName(n int) string {
	if n < 0 || n >= len(memmap.ColorNames) {
		return ""
	}
	return memmap.ColorNames[n]
}

// numberMarkdown is the hover of a number: its value in hex, decimal and
// binary, what the machine m keeps at that address (from its profile's
// memory map; a syntax profile has none), and the colour it names.
func numberMarkdown(env Env, m machine.Profile, token string, v int) string {
	md := "**" + token + "** = $" + strings.ToUpper(strconv.FormatInt(int64(v), 16)) + " · " + strconv.Itoa(v)
	if v >= 0 && v <= 0xFFFF {
		width := 16
		if v <= 0xFF {
			width = 8
		}
		b := strconv.FormatInt(int64(v), 2)
		md += " · %" + strings.Repeat("0", width-len(b)) + b
		if name, desc := m.DescribeAddr(uint16(v)); name != "" || desc != "" {
			what := desc
			if name != "" && desc != "" {
				what = name + " · " + desc
			} else if name != "" {
				what = name
			}
			md += "\n\n" + env.TF("lang_hover_c64", map[string]any{"Machine": m.ShortName, "What": what})
		}
	}
	if v >= 0 && v <= 15 {
		md += "\n\n" + env.TF("lang_hover_colour", map[string]any{"Name": colourName(v)})
	}
	return md
}
