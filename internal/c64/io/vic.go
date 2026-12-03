package io

import "strconv"

// VIC is the VIC-II, $D000-$D02E, repeated every 64 bytes up to $D3FF.
var VIC = &Chip{Name: "VIC-II", Base: 0xD000, Last: 0xD3FF, Period: 64, Regs: vicRegs()}

func vicRegs() []Register {
	r := make([]Register, 0, 0x2F)
	add := func(name, desc string, access Access, fields []Field) {
		r = append(r, Register{Addr: 0xD000 + uint16(len(r)), Name: name, Desc: desc, Access: access, Fields: fields})
	}
	for n := 0; n < 8; n++ {
		s := strconv.Itoa(n)
		add("SP"+s+"X", "Sprite "+s+" X position (bits 0-7; bit 8 is in $D010)", ReadWrite, whole("X", "X position, low 8 bits"))
		add("SP"+s+"Y", "Sprite "+s+" Y position", ReadWrite, whole("Y", "Y position"))
	}
	add("MSIGX", "Sprite X position bit 8, one bit per sprite", ReadWrite, perBit("MSB", "Sprite X bit 8 of sprite"))
	add("SCROLY", "Control register 1: vertical scroll, rows, display, bitmap, extended colour, raster bit 8", ReadWrite, []Field{
		num(0, 3, "YSCROLL", "Vertical fine scroll (0-7, 3 is the normal position)"),
		flagV(3, "RSEL", "Screen height", "24 rows", "25 rows"),
		flagV(4, "DEN", "Display enable (off: the screen shows only the border colour)", "off", "on"),
		flagV(5, "BMM", "Bitmap mode", "text", "bitmap"),
		flagV(6, "ECM", "Extended background colour mode", "off", "on"),
		num(7, 1, "RST8", "Raster line, bit 8 (read: current line; write: IRQ compare line)"),
	})
	add("RASTER", "Raster line, bits 0-7 (read: current line; write: raster IRQ compare line)", ReadWrite, whole("RASTER", "Raster line, low 8 bits"))
	add("LPX", "Light pen X position", ReadOnly, whole("LPX", "Light pen X / 2"))
	add("LPY", "Light pen Y position", ReadOnly, whole("LPY", "Light pen Y"))
	add("SPENA", "Sprite enable, one bit per sprite", ReadWrite, perBit("SPR", "Sprite enabled:"))
	add("SCROLX", "Control register 2: horizontal scroll, columns, multicolour mode", ReadWrite, []Field{
		num(0, 3, "XSCROLL", "Horizontal fine scroll (0-7)"),
		flagV(3, "CSEL", "Screen width", "38 columns", "40 columns"),
		flagV(4, "MCM", "Multicolour mode", "off", "on"),
		flag(5, "RES", "Reset bit of the 6567; no effect on the picture"),
	})
	add("YXPAND", "Sprite double height, one bit per sprite", ReadWrite, perBit("YEXP", "Sprite double height:"))
	add("VMCSB", "Memory pointers: video matrix (bits 4-7), character set or bitmap (bits 1-3)", ReadWrite, []Field{
		{Name: "CB", Shift: 1, Width: 3, Desc: "Character set at 2 KiB steps of the bank (in bitmap mode only bit 3 counts: bitmap at +$0000 or +$2000)",
			Text: func(v uint8) string { return hex("+$", int(v)*0x800) }},
		{Name: "VM", Shift: 4, Width: 4, Desc: "Video matrix (screen) at 1 KiB steps of the bank",
			Text: func(v uint8) string { return hex("+$", int(v)*0x400) }},
	})
	add("VICIRQ", "Interrupt status; write 1 to a bit to acknowledge it", ReadWrite, []Field{
		flag(0, "IRST", "Raster compare reached"),
		flag(1, "IMBC", "Sprite-background collision"),
		flag(2, "IMMC", "Sprite-sprite collision"),
		flag(3, "ILP", "Light pen"),
		flag(7, "IRQ", "At least one enabled interrupt is pending (the IRQ line is low)"),
	})
	add("IRQMSK", "Interrupt enable", ReadWrite, []Field{
		flag(0, "ERST", "Raster compare interrupt"),
		flag(1, "EMBC", "Sprite-background collision interrupt"),
		flag(2, "EMMC", "Sprite-sprite collision interrupt"),
		flag(3, "ELP", "Light pen interrupt"),
	})
	add("SPBGPR", "Sprite priority, one bit per sprite (1: behind the foreground)", ReadWrite, perBit("BEHIND", "Sprite behind the foreground:"))
	add("SPMC", "Sprite multicolour, one bit per sprite", ReadWrite, perBit("MC", "Sprite multicolour:"))
	add("XXPAND", "Sprite double width, one bit per sprite", ReadWrite, perBit("XEXP", "Sprite double width:"))
	add("SPSPCL", "Sprite-sprite collision, one bit per sprite (cleared by reading)", ReadOnly, perBit("HIT", "Sprite collided with another sprite:"))
	add("SPBGCL", "Sprite-background collision, one bit per sprite (cleared by reading)", ReadOnly, perBit("HIT", "Sprite collided with the background:"))
	add("EXTCOL", "Border colour", ReadWrite, colorField("COLOR", "Border colour"))
	add("BGCOL0", "Background colour 0 (all text and bitmap modes)", ReadWrite, colorField("COLOR", "Background colour 0"))
	add("BGCOL1", "Background colour 1 (extended and multicolour text)", ReadWrite, colorField("COLOR", "Background colour 1"))
	add("BGCOL2", "Background colour 2 (extended and multicolour text)", ReadWrite, colorField("COLOR", "Background colour 2"))
	add("BGCOL3", "Background colour 3 (extended colour text)", ReadWrite, colorField("COLOR", "Background colour 3"))
	add("SPMC0", "Sprite multicolour 0 (shared by all multicolour sprites)", ReadWrite, colorField("COLOR", "Sprite multicolour 0"))
	add("SPMC1", "Sprite multicolour 1 (shared by all multicolour sprites)", ReadWrite, colorField("COLOR", "Sprite multicolour 1"))
	for n := 0; n < 8; n++ {
		s := strconv.Itoa(n)
		add("SP"+s+"COL", "Sprite "+s+" colour", ReadWrite, colorField("COLOR", "Sprite "+s+" colour"))
	}
	return r
}
