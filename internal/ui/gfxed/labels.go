package gfxed

// The translated texts that are chosen at run time. Every message ID is a
// string literal in a call of T, so that the check of the message files can
// find the uses.

// Label is the translated name of the choice.
func (c Choice) Label(tr Translator) string {
	switch c.ID {
	case "gfx_choice_charset":
		return tr.T("gfx_choice_charset")
	case "gfx_choice_charset_mc":
		return tr.T("gfx_choice_charset_mc")
	case "gfx_choice_screen":
		return tr.T("gfx_choice_screen")
	case "gfx_choice_screen_mc":
		return tr.T("gfx_choice_screen_mc")
	case "gfx_choice_screen_ecm":
		return tr.T("gfx_choice_screen_ecm")
	case "gfx_choice_sprites":
		return tr.T("gfx_choice_sprites")
	case "gfx_choice_bitmap":
		return tr.T("gfx_choice_bitmap")
	case "gfx_choice_bitmap_mc":
		return tr.T("gfx_choice_bitmap_mc")
	}
	return c.ID
}

// KindName is the translated name of an asset kind.
func KindName(tr Translator, k Kind) string {
	switch k {
	case KindCharset:
		return tr.T("gfx_kind_charset")
	case KindScreen:
		return tr.T("gfx_kind_screen")
	case KindSprites:
		return tr.T("gfx_kind_sprites")
	case KindTiles:
		return tr.T("gfx_kind_tiles")
	case KindFLI:
		return tr.T("gfx_kind_fli")
	case KindNUFLI:
		return tr.T("gfx_kind_nufli")
	}
	return tr.T("gfx_kind_bitmap")
}

func toolName(tr Translator, t Tool) string {
	switch t {
	case ToolPencil:
		return tr.T("gfx_tool_pencil")
	case ToolLine:
		return tr.T("gfx_tool_line")
	case ToolRect:
		return tr.T("gfx_tool_rect")
	case ToolRectFill:
		return tr.T("gfx_tool_rect_fill")
	case ToolEllipse:
		return tr.T("gfx_tool_ellipse")
	case ToolEllipseFill:
		return tr.T("gfx_tool_ellipse_fill")
	case ToolFill:
		return tr.T("gfx_tool_fill")
	}
	return tr.T("gfx_tool_select")
}

// penName is the translated name of a pen.
func penName(tr Translator, id string) string {
	switch id {
	case "gfx_pen_bg":
		return tr.T("gfx_pen_bg")
	case "gfx_pen_mc1":
		return tr.T("gfx_pen_mc1")
	case "gfx_pen_mc2":
		return tr.T("gfx_pen_mc2")
	case "gfx_pen_fg":
		return tr.T("gfx_pen_fg")
	}
	return id
}

// colourName is the translated name of a C64 colour.
func colourName(tr Translator, c int) string {
	names := [16]string{
		tr.T("gfx_colour_0"), tr.T("gfx_colour_1"), tr.T("gfx_colour_2"), tr.T("gfx_colour_3"),
		tr.T("gfx_colour_4"), tr.T("gfx_colour_5"), tr.T("gfx_colour_6"), tr.T("gfx_colour_7"),
		tr.T("gfx_colour_8"), tr.T("gfx_colour_9"), tr.T("gfx_colour_10"), tr.T("gfx_colour_11"),
		tr.T("gfx_colour_12"), tr.T("gfx_colour_13"), tr.T("gfx_colour_14"), tr.T("gfx_colour_15"),
	}
	return names[c&15]
}

// tileColourName is the translated name of a colour of a tile/map project.
func tileColourName(tr Translator, id string) string {
	switch id {
	case "gfx_tm_bg1":
		return tr.T("gfx_tm_bg1")
	case "gfx_tm_mc1":
		return tr.T("gfx_tm_mc1")
	case "gfx_tm_mc2":
		return tr.T("gfx_tm_mc2")
	case "gfx_tm_bg4":
		return tr.T("gfx_tm_bg4")
	}
	return tr.T("gfx_tm_char_colour")
}
