package c64emu

// The keyboard is an 8x8 matrix on CIA 1: a row is a bit of port A (which
// the KERNAL drives low one at a time) and a column a bit of port B (which it
// reads). Row 1, column 2 is A, for example; the full table is in the C64
// Programmer's Reference Guide. RESTORE is not in the matrix (see Restore).

// Joystick bits (active when set).
const (
	JoyUp    = 1 << 0
	JoyDown  = 1 << 1
	JoyLeft  = 1 << 2
	JoyRight = 1 << 3
	JoyFire  = 1 << 4
)

// SetKey presses or releases the key at row (CIA 1 port A bit, 0-7) and
// column (port B bit, 0-7). Out-of-range positions are ignored.
func (m *Machine) SetKey(row, col int, down bool) {
	if row < 0 || row > 7 || col < 0 || col > 7 {
		return
	}
	if down {
		m.keys[row] |= 1 << col
	} else {
		m.keys[row] &^= 1 << col
	}
}

// ReleaseKeys releases every key.
func (m *Machine) ReleaseKeys() { m.keys = [8]byte{} }

// SetJoystick sets the state of joystick port 1 or 2 (Joy* bits).
func (m *Machine) SetJoystick(port int, bits byte) {
	if port == 1 || port == 2 {
		m.joy[port-1] = bits & 0x1F
	}
}

// KERNAL keyboard buffer.
const (
	kbBuf   = 0x0277
	kbCount = 0x00C6
	kbMax   = 0x0289
)

// Type queues text for the KERNAL's keyboard buffer: it is fed at the end of
// each frame while the buffer is empty, as if typed. Letters of either case
// become the unshifted PETSCII letters, a newline is RETURN; characters
// without a plain PETSCII twin are dropped. At most 64 characters wait; the
// rest is dropped and Type reports how many it took.
func (m *Machine) Type(text string) int {
	n := 0
	for i := 0; i < len(text) && len(m.typeBuf) < cap(m.typeBuf); i++ {
		if c, ok := petsciiKey(text[i]); ok {
			m.typeBuf = append(m.typeBuf, c)
			n++
		}
	}
	return n
}

func petsciiKey(c byte) (byte, bool) {
	switch {
	case c == '\n' || c == '\r':
		return 0x0D, true
	case c >= 'a' && c <= 'z':
		return c - 0x20, true
	case c >= 0x20 && c <= 0x5D:
		return c, true
	}
	return 0, false
}

// feedKeyboard moves typed text into an empty keyboard buffer.
func (m *Machine) feedKeyboard() {
	if len(m.typeBuf) == 0 || m.ram[kbCount] != 0 {
		return
	}
	max := int(m.ram[kbMax])
	if max <= 0 || max > 10 {
		max = 10
	}
	n := copy(m.ram[kbBuf:kbBuf+max], m.typeBuf)
	m.ram[kbCount] = byte(n)
	m.typeBuf = append(m.typeArr[:0], m.typeBuf[n:]...)
}
