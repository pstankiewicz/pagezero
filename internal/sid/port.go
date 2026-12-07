package sid

// The processor port at $00/$01 as x64sc reads it (VICE 3.10 c64pla.c and
// c64mem.c; TestVICEProcessorPort).
// The 6510 has six port lines, P0-P5; a line set to input reads what drives
// it from outside:
//
//   - P0-P2 (the banking lines) and P4 (the cassette sense, no button
//     pressed) have pull-ups and read 1;
//   - P3 (cassette write) reads the level it last drove as an output;
//   - P5 (cassette motor) reads 0.
//
// Bits 6 and 7 have no line. As outputs they read what was written; as
// inputs they read a charge that a write leaves while the bit is an output
// (and that a switch from output to input keeps), until it falls off
// portFallOff cycles after that switch.

// portFallOff is the time after which a bit 6 or 7 switched to input loses
// its charge. x64sc takes C64_CPU6510_DATA_PORT_FALL_OFF_CYCLES (350000) plus
// a random 0 to 70000 (FALLOFF_RANDOM) for each switch, so no two of its runs
// agree; the model takes the middle (TestVICEProcessorPort measures VICE
// within 35000 cycles of it).
const portFallOff = 350000 + 35000

// portCharge is the charge of bit 6 or 7.
type portCharge struct {
	bit     byte   // the charged bit (0 or the bit's mask)
	falling bool   // the bit is an input and the charge falls off at until
	until   uint64 // the cycle after which it has fallen off
}

// portState is what a read of $01 depends on besides DDR and the data
// register.
type portState struct {
	out    byte          // the level of each line, the last one driven for an input
	charge [2]portCharge // bits 6 and 7
}

// resetPort puts the port as the KERNAL's boot leaves it: DDR $2F, data $37
// (the boot writes $E7 to the data register first, with DDR 0, which leaves
// bits 6 and 7 without charge).
func (m *c64) resetPort() {
	m.ddr, m.port = 0x2F, 0x37
	m.pp = portState{out: 0x37}
}

// writeDDR is a write to $00.
func (m *c64) writeDDR(v byte) {
	for i := range m.pp.charge {
		bit := byte(0x40) << i
		if m.ddr&bit != 0 && v&bit == 0 {
			m.pp.charge[i] = portCharge{bit: m.port & bit, falling: true, until: m.cpu.Cycles + portFallOff}
		}
	}
	m.ddr = v
	m.pp.out = m.pp.out&^v | m.port&v
}

// writePortData is a write to $01.
func (m *c64) writePortData(v byte) {
	for i := range m.pp.charge {
		bit := byte(0x40) << i
		if m.ddr&bit != 0 {
			m.pp.charge[i] = portCharge{bit: v & bit}
		}
	}
	m.port = v
	m.pp.out = m.pp.out&^m.ddr | v&m.ddr
}

// readPortData is a read of $01.
func (m *c64) readPortData() byte {
	const pullUps = 0x17
	v := (m.port | ^m.ddr) & (m.pp.out | pullUps)
	if m.ddr&0x20 == 0 {
		v &^= 0x20
	}
	for i := range m.pp.charge {
		bit := byte(0x40) << i
		ch := &m.pp.charge[i]
		if ch.falling && ch.until < m.cpu.Cycles {
			*ch = portCharge{}
		}
		if m.ddr&bit == 0 {
			v = v&^bit | ch.bit
		}
	}
	return v
}
