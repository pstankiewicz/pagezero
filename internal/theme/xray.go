package theme

import "image/color"

// The Frame X-ray colours its cells by who owned the bus. They come from the
// tokens of the theme and are kept at 3:1 against the Base the grid sits on;
// the marks drawn over the cells (selection ring, IRQ outline, sprite bar,
// owner patterns) take an ink that is kept at 3:1 against the cell under
// them. UsedPairs lists these pairs, so a theme that breaks one fails its
// contrast test.

// NumXrayOwners is the number of owner colours (CPU read, CPU write, bad
// line, sprite, nobody), in the order of vicii.Owner.
const NumXrayOwners = 5

// XrayOwners gives the cell colour of each owner in the theme.
func XrayOwners(t *Theme) [NumXrayOwners]color.NRGBA {
	// The neutral cell is a grey that is still 3:1 on Base.
	none := Mix(t.Base, t.TextSecondary, 0.35)
	for k := 0.35; k <= 1.0 && Contrast(none, t.Base) < AAUI+0.2; k += 0.05 {
		none = Mix(t.Base, t.TextSecondary, k)
	}
	return [NumXrayOwners]color.NRGBA{t.Hue.Green, t.Hue.Cyan, t.Hue.Orange, t.Hue.Purple, none}
}

// XrayInk is the colour of a mark drawn over a cell: the text colour when it
// reads on the cell, the base colour otherwise. One of the two is always at
// 3:1 or better, because the text reads on the base.
func XrayInk(t *Theme, cell color.NRGBA) color.NRGBA {
	if Contrast(t.Text, cell) >= AAUI+0.2 || Contrast(t.Text, cell) >= Contrast(t.Base, cell) {
		return t.Text
	}
	return t.Base
}

// FlowEdge is the colour of a plain call or jump edge of the Flow graph: the
// secondary text mixed into the Base the graph sits on.
func FlowEdge(t *Theme) color.NRGBA { return Mix(t.Base, t.TextSecondary, 0.8) }
