package sid

// The high nibble of a colour RAM read.
//
// The colour RAM has four bits; the other four of a read at $D800-$DBFF are
// whatever the data bus holds, and in x64sc that is the byte the VIC-II
// fetched in the first half of the same cycle. This file works out that
// byte from the VIC's state when a tune reads the colour RAM (rare: so it is
// computed on demand, not tracked every cycle). The first-phase accesses of a
// line, from Christian Bauer's description of the VIC-II (section 3.6.3),
// with 1-based cycles:
//
//   - the sprite pointers (p-accesses) of sprites 0 to 7 every other cycle
//     from cycle 58 on, round the end of the line (sprites 3 to 7 in cycles
//     1 to 9; NTSC from cycle 59, sprites 4 to 7 in cycles 2 to 8: x64sc),
//     from the video matrix + $3F8 + n; in the cycle after each, the middle
//     byte of the sprite's data when its DMA is on, an idle access otherwise;
//   - five DRAM refreshes in cycles 11 to 15, at $3F00 + a counter that is
//     $FF at the start of line 0 and counts down once per refresh;
//   - the graphics (g-accesses) in cycles 16 to 55, in the display state the
//     character generator (or the bitmap) for the column, in the idle state
//     $3FFF ($39FF with ECM);
//   - idle accesses at $3FFF in the cycles left (56, 57; NTSC 56 to 58 and
//     10).
//
// The VIC sees 16 KiB of the 64 chosen by CIA 2 port A, with the character
// ROM at $1000-$1FFF of banks 0 and 2. Checked against x64sc by
// TestVICEColorRAM.

// vicFetch reads a byte as the VIC sees it: a 14-bit address in its bank.
func (m *c64) vicFetch(a uint16) byte {
	pa := m.cia[1].pra | ^m.cia[1].ddra
	bank := uint16(^pa & 3)
	a &= 0x3FFF
	if bank&1 == 0 && a >= 0x1000 && a < 0x2000 {
		return m.chargen[a-0x1000]
	}
	return m.ram[bank<<14|a]
}

// vicPhi1 returns the byte the VIC fetches in the first half of the cycle
// now.
func (m *c64) vicPhi1(now uint64) byte {
	m.vicTick(now)
	v := &m.vs
	c := 1 + (now-1)%m.cyclesLine // 1-based cycle of the line
	line := m.rasterLine(now)
	vm := uint16(m.vic[0x18]>>4) << 10
	ecm := m.vic[0x11]&0x40 != 0
	idle := func() byte {
		if ecm {
			return m.vicFetch(0x39FF)
		}
		return m.vicFetch(0x3FFF)
	}
	// The pointer of sprite 0 is fetched in cycle 58 (NTSC: 59); the
	// sixteen cycles from there go round the end of the line.
	first := uint64(58)
	if m.cyclesLine > 63 {
		first = 59
	}
	sprite := func(n int, data bool) byte {
		if !data {
			return m.vicFetch(vm + 0x3F8 + uint16(n))
		}
		if !v.dma[n] {
			return idle()
		}
		p := uint16(m.vicFetch(vm+0x3F8+uint16(n))) << 6
		return m.vicFetch(p | uint16((v.mc[n]-2)&63))
	}
	if pos := (c + m.cyclesLine - first) % m.cyclesLine; pos < 16 {
		return sprite(int(pos/2), pos%2 == 1)
	}
	switch {
	case c <= 10:
		return idle()
	case c <= 15:
		ref := byte(0xFF - 5*line - int(c-11))
		return m.vicFetch(0x3F00 | uint16(ref))
	case c <= 55:
		return m.vicGraphics(line, int(c-16), ecm, idle)
	}
	return idle()
}

// vicGraphics is the g-access of column col (0 to 39) in a line: the display
// state lasts from a badline to the line whose row counter is 7.
func (m *c64) vicGraphics(line, col int, ecm bool, idle func() byte) byte {
	v := &m.vs
	if !v.denLatch || line < 0x30 {
		return idle()
	}
	ys := int(m.vic[0x11] & 7)
	// The last badline at or before this line, and the first of the frame.
	bad, first := line-(line-ys)&7, 0x30+ys
	if bad < first || bad > 0xF7 {
		return idle()
	}
	rc := uint16(line - bad)
	vc := uint16((bad-first)/8*40+col) & 0x3FF
	vm := uint16(m.vic[0x18]>>4) << 10
	var a uint16
	if m.vic[0x11]&0x20 != 0 { // bitmap
		a = uint16(m.vic[0x18]&0x08)<<10 | vc<<3 | rc
	} else {
		code := uint16(m.vicFetch(vm + vc))
		if ecm {
			code &= 0x3F
		}
		a = uint16(m.vic[0x18]&0x0E)<<10 | code<<3 | rc
	}
	if ecm {
		a &= 0x39FF
	}
	return m.vicFetch(a)
}
