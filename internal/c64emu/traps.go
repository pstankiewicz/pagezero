package c64emu

import (
	"bytes"
	"errors"
	"fmt"

	"pagezero/internal/preload"
)

// KERNAL traps. The machine looks at the PC before each instruction in the
// KERNAL area ($E000-$FFFF with the KERNAL ROM mapped) and takes over at:
//
//   - $F4A5, the LOAD routine behind the vector at $0330 (ILOAD; the KERNAL
//     entry $FFD5 stores X/Y in $C3/$C4 and jumps through it): for the
//     virtual drive's device it loads (or verifies) from the drive and
//     returns as the routine does: carry clear, X/Y and $AE/$AF the end
//     address, ST ($90) $40; or carry set and the KERNAL error number in A.
//   - $F5ED, the SAVE routine behind $0332 (ISAVE; $FFD8 stores the end in
//     $AE/$AF and the start in $C1/$C2): the memory from start to end goes to
//     the drive.
//   - $ED09 (TALK), $EDC7 (TKSA), $EE13 (ACPTR) and $EDEF (UNTLK): the
//     serial bus. There is no bus, so without the traps a TALK hangs the
//     KERNAL for good in its wait for a device (OPEN15,8,15 and then
//     INPUT#15). TALK to any device but the mounted drive sets ST to $80 and
//     returns, so BASIC prints ?DEVICE NOT PRESENT ERROR; TALK to the mounted
//     drive reads its command channel (secondary address 15): the status as
//     "00, OK,00,00" (see Drive.Status), one byte per ACPTR, the last one with
//     ST $40. Other channels read as an empty file. Writing to the channel
//     (PRINT#15) still gives DEVICE NOT PRESENT, as OPEN with a name does.
//   - $E5CD, the KERNAL's wait for a key (LDA $C6 ... BEQ $E5CD), which BASIC
//     sits in at the READY prompt: a pending autostart loads its program
//     there.
//
// The traps are on only for a KERNAL whose code at these addresses is the
// known one (all the 901227 revisions and the other images in knownROMs
// share it); otherwise they are off and TrapNote says why. A program that
// changes the vectors at $0330/$0332 (a fast loader) bypasses the drive, as
// it would on a real machine without its drive code.
const (
	trapLoadPC  = 0xF4A5
	trapSavePC  = 0xF5ED
	trapReadyPC = 0xE5CD
	trapTalkPC  = 0xED09
	trapTksaPC  = 0xEDC7
	trapUntlkPC = 0xEDEF
	trapAcptrPC = 0xEE13
)

var (
	// STA $93, LDA #$00, STA $90, LDA $BA.
	loadCode  = []byte{0x85, 0x93, 0xA9, 0x00, 0x85, 0x90, 0xA5, 0xBA}
	saveCode  = []byte{0xA5, 0xBA, 0xD0}
	readyCode = []byte{0xA5, 0xC6, 0x85, 0xCC, 0x8D, 0x92, 0x02, 0xF0, 0xF7}
	// ORA #$40, BIT $2009 (TALK shares its code with LISTEN).
	talkCode = []byte{0x09, 0x40, 0x2C, 0x09, 0x20}
	// STA $95, JSR $ED36.
	tksaCode = []byte{0x85, 0x95, 0x20, 0x36, 0xED}
	// SEI, JSR $EE8E.
	untlkCode = []byte{0x78, 0x20, 0x8E, 0xEE}
	// SEI, LDA #$00, STA $A5.
	acptrCode = []byte{0x78, 0xA9, 0x00, 0x85, 0xA5}
	// The default vectors at $FD30 + 2*14: ILOAD $F4A5, ISAVE $F5ED.
	vectorCode = []byte{0xA5, 0xF4, 0xED, 0xF5}
)

type trapState struct {
	drive bool // LOAD and SAVE traps
	ready bool // the READY trap (autostart)
	talk  bool // the serial bus traps (TALK, TKSA, ACPTR, UNTLK)
	note  string
}

func (t *trapState) check(kernal []byte, info ROMInfo) {
	at := func(addr uint16, code []byte) bool {
		o := int(addr - 0xE000)
		return o+len(code) <= len(kernal) && bytes.Equal(kernal[o:o+len(code)], code)
	}
	t.ready = at(trapReadyPC, readyCode)
	t.talk = at(trapTalkPC, talkCode) && at(trapTksaPC, tksaCode) && at(trapUntlkPC, untlkCode) && at(trapAcptrPC, acptrCode)
	t.drive = at(trapLoadPC, loadCode) && at(trapSavePC, saveCode) && at(0xFD30+28, vectorCode)
	switch {
	case !t.drive:
		t.note = fmt.Sprintf("the KERNAL (CRC32 %08x) has a LOAD or SAVE routine PageZero does not know, so the virtual drive is off", info.CRC)
	case info.Known == "":
		t.note = fmt.Sprintf("the KERNAL (CRC32 %08x) is not a known image, but its LOAD and SAVE routines are the usual ones; the virtual drive is on", info.CRC)
	}
}

// TrapNote says why the virtual drive is off (or that the KERNAL is unknown
// but the drive works); empty when all is well.
func (m *Machine) TrapNote() string { return m.traps.note }

// DriveTrapsOn reports whether LOAD and SAVE for the virtual drive work.
func (m *Machine) DriveTrapsOn() bool { return m.traps.drive }

// trap handles the traps at pc; it reports whether it changed the CPU state
// (the instruction at pc must not run).
func (m *Machine) trap(pc uint16) bool {
	switch pc {
	case trapReadyPC:
		if m.auto != nil && m.traps.ready {
			m.autoInject()
		}
	case trapTalkPC:
		if m.traps.talk {
			m.kernalTalk()
			return true
		}
	case trapTksaPC:
		if m.traps.talk && m.talking != talkNone {
			m.kernalTksa()
			return true
		}
	case trapAcptrPC:
		if m.traps.talk && m.talking != talkNone {
			m.kernalAcptr()
			return true
		}
	case trapUntlkPC:
		if m.traps.talk && m.talking != talkNone {
			m.talking = talkNone
			m.rts()
			return true
		}
	case trapLoadPC:
		if m.traps.drive && m.drive.Mounted() && m.ram[0xBA] == m.drive.Device {
			m.kernalLoad()
			return true
		}
	case trapSavePC:
		if m.traps.drive && m.drive.Mounted() && m.ram[0xBA] == m.drive.Device {
			m.kernalSave()
			return true
		}
	}
	return false
}

// rts returns from the trapped routine.
func (m *Machine) rts() {
	c := m.cpu
	lo := m.ram[0x100|uint16(c.SP+1)]
	hi := m.ram[0x100|uint16(c.SP+2)]
	c.SP += 2
	c.PC = (uint16(lo) | uint16(hi)<<8) + 1
}

// kernalReturn ends a trapped routine: err 0 is success (carry clear),
// otherwise carry set and the KERNAL error number in A.
func (m *Machine) kernalReturn(err byte) {
	c := m.cpu
	if err != 0 {
		c.A = err
		c.P |= 1
	} else {
		c.P &^= 1
	}
	m.rts()
}

// KERNAL error numbers.
const (
	errFileOpen     = 2
	errFileNotFound = 4
	errNotOutput    = 7
	errMissingName  = 8
)

// fileName reads the name LOAD or SAVE was given ($BB/$BC, length $B7).
func (m *Machine) fileName() []byte {
	n := int(m.ram[0xB7])
	p := uint16(m.ram[0xBB]) | uint16(m.ram[0xBC])<<8
	out := make([]byte, n)
	for i := range out {
		out[i] = m.Peek(p + uint16(i))
	}
	return out
}

func (m *Machine) kernalLoad() {
	c := m.cpu
	verify := c.A != 0
	m.ram[0x93] = c.A
	m.ram[0x90] = 0
	name := m.fileName()
	if len(name) == 0 {
		m.kernalReturn(errMissingName)
		return
	}
	prg, ok := m.drive.load(name)
	if !ok || len(prg) < 2 {
		m.ram[0x90] = 0x42
		m.kernalReturn(errFileNotFound)
		return
	}
	start := uint16(prg[0]) | uint16(prg[1])<<8
	if m.ram[0xB9] == 0 {
		start = uint16(m.ram[0xC3]) | uint16(m.ram[0xC4])<<8
	}
	addr := start
	for _, b := range prg[2:] {
		if verify {
			if m.Peek(addr) != b {
				m.ram[0x90] |= 0x10
			}
		} else {
			m.write(addr, b)
			// A store watchpoint sees the bytes LOAD writes; the stop
			// comes when the trap has served the whole call.
			if m.OnAccess != nil && m.OnAccess(addr, b, true) {
				m.stopReq = true
			}
		}
		addr++
		if addr == 0 {
			break
		}
	}
	m.ram[0x90] |= 0x40
	m.ram[0xAE], m.ram[0xAF] = byte(addr), byte(addr>>8)
	c.X, c.Y = byte(addr), byte(addr>>8)
	m.kernalReturn(0)
}

func (m *Machine) kernalSave() {
	m.ram[0x90] = 0
	name := m.fileName()
	if len(name) == 0 {
		m.kernalReturn(errMissingName)
		return
	}
	start := uint16(m.ram[0xC1]) | uint16(m.ram[0xC2])<<8
	end := uint16(m.ram[0xAE]) | uint16(m.ram[0xAF])<<8
	prg := []byte{byte(start), byte(start >> 8)}
	for a := start; a != end; a++ {
		prg = append(prg, m.Peek(a))
	}
	if code := m.drive.save(name, prg); code != saveOK {
		// BASIC prints the error (a real drive would only blink its LED,
		// but a program that never reads the channel must not think it
		// saved). The KERNAL has no "file exists" or "disk full", so the
		// nearest of its own are used.
		m.ram[0x90] = 0x80
		m.kernalReturn(saveErrorKernal(code))
		return
	}
	m.kernalReturn(0)
}

// saveErrorKernal maps a failed SAVE (the drive's error number) to the
// KERNAL error number BASIC prints: 63 as "FILE OPEN" (the name is taken),
// 33 as "MISSING FILE NAME", the rest (write error, write protect, disk
// full) as "NOT OUTPUT FILE".
func saveErrorKernal(code int) byte {
	switch code {
	case saveExists:
		return errFileOpen
	case saveSyntax:
		return errMissingName
	}
	return errNotOutput
}

// talkState says whom the last TALK addressed.
type talkState uint8

const (
	talkNone   talkState = iota
	talkDrive            // the mounted drive
	talkAbsent           // a device that is not there: ST has $80; the KERNAL still calls TKSA
)

// kernalTalk is TALK (A is the device number): the mounted drive becomes the
// talker; any other device is not on the bus.
func (m *Machine) kernalTalk() {
	if m.drive.Mounted() && m.cpu.A&0x1F == m.drive.Device {
		m.talking = talkDrive
		m.talkChan, m.talkBuf, m.talkPos = 0, nil, 0
	} else {
		m.talking = talkAbsent
		m.ram[0x90] |= 0x80 // device not present
	}
	m.rts()
}

// kernalTksa is TKSA (A is the secondary address): the channel to read.
func (m *Machine) kernalTksa() {
	if m.talking == talkAbsent {
		m.rts()
		return
	}
	m.talkChan = m.cpu.A & 0x0F
	m.talkBuf, m.talkPos = nil, 0
	if m.talkChan == 15 {
		m.talkBuf = append([]byte(m.drive.Status()), 0x0D)
	}
	m.rts()
}

// kernalAcptr is ACPTR: the next byte from the channel. The last byte comes
// with ST $40 (end of file); a channel without data answers a return and
// ST $42 (end of file, time out). After the whole status was read, the
// drive's status is "00, OK,00,00" again, as on a real drive.
func (m *Machine) kernalAcptr() {
	c := m.cpu
	if m.talking == talkAbsent {
		m.ram[0x90] |= 0x82 // never reached after the KERNAL's own check
		c.A = 0x0D
		c.P &^= 0x01 | 0x04
		m.rts()
		return
	}
	if m.talkPos < len(m.talkBuf) {
		c.A = m.talkBuf[m.talkPos]
		m.talkPos++
		if m.talkPos == len(m.talkBuf) {
			m.ram[0x90] |= 0x40
			if m.talkChan == 15 {
				m.drive.status = ""
			}
		}
	} else {
		c.A = 0x0D
		m.ram[0x90] |= 0x42
	}
	c.P &^= 0x01 | 0x04 // carry clear; the routine ends with CLI
	m.rts()
}

// StartMode says how Autostart starts a program.
type StartMode uint8

const (
	// StartAuto: RUN for a program loaded at the start of BASIC ($0801),
	// SYS to the load address otherwise.
	StartAuto StartMode = iota
	// StartRUN types RUN.
	StartRUN
	// StartSYS types SYS with the given address (the load address when 0).
	StartSYS
	// StartNone only loads the program.
	StartNone
)

type autostart struct {
	prg  []byte
	mode StartMode
	sys  uint16
	name []byte // the file name LOAD would have been given (PETSCII)
	// preload is put into RAM when the program is loaded, before it starts.
	preload []preload.Block
}

// Errors of program loading.
var (
	ErrNotPRG   = errors.New("c64emu: not a C64 program file")
	ErrTooLarge = errors.New("c64emu: the program does not fit in memory")
)

func checkPRG(prg []byte) (load, end uint16, err error) {
	if len(prg) < 3 {
		return 0, 0, ErrNotPRG
	}
	l := int(prg[0]) | int(prg[1])<<8
	e := l + len(prg) - 2
	if e > 0x10000 {
		return 0, 0, ErrTooLarge
	}
	return uint16(l), uint16(e), nil
}

// LoadPRG puts a program file in RAM at its load address, as LOAD"...",8,1
// does (the RAM below ROMs and I/O gets the bytes). When it is loaded at the
// start of BASIC, the end-of-program pointers are set as LOAD sets them, so
// RUN and LIST work. It returns the load and end addresses (end is one past
// the last byte; 0 when the program reaches $FFFF).
func (m *Machine) LoadPRG(prg []byte) (load, end uint16, err error) {
	load, end, err = checkPRG(prg)
	if err != nil {
		return 0, 0, err
	}
	copy(m.ram[load:], prg[2:])
	txt := uint16(m.ram[0x2B]) | uint16(m.ram[0x2C])<<8
	if txt == 0 || txt == 0xFFFF {
		txt = 0x0801
	}
	if load == txt {
		for _, p := range []uint16{0x2D, 0x2F, 0x31, 0xAE} {
			m.ram[p], m.ram[p+1] = byte(end), byte(end>>8)
		}
	}
	return load, end, nil
}

// Autostart loads a program and starts it once the KERNAL is at the READY
// prompt: right away when it already is, else after the boot (about 2.5
// million cycles after a reset). The start is typed into the keyboard buffer
// (RUN, or SYS and the address).
func (m *Machine) Autostart(prg []byte, mode StartMode, sys uint16) error {
	return m.AutostartNamed(nil, prg, mode, sys)
}

// AutostartNamed is Autostart of the drive's file name (PETSCII, at most 16
// bytes are kept): when a drive is mounted, the KERNAL's zero page is left
// as LOAD"name",8,1 leaves it (see loadState), so a program that loads its
// next part from the device it came from finds drive 8.
func (m *Machine) AutostartNamed(name, prg []byte, mode StartMode, sys uint16) error {
	if _, _, err := checkPRG(prg); err != nil {
		return err
	}
	if len(name) > 16 {
		name = name[:16]
	}
	m.auto = &autostart{prg: append([]byte(nil), prg...), mode: mode, sys: sys, name: append([]byte(nil), name...)}
	return nil
}

// AutostartPreload sets memory blocks the pending autostart writes into RAM
// (under any ROM) just before it loads the program and starts it. It does
// nothing when no autostart is pending.
func (m *Machine) AutostartPreload(blocks []preload.Block) {
	if m.auto != nil {
		m.auto.preload = blocks
	}
}

// autoNameAt is where the autostart leaves the file name: BASIC's input
// buffer after the LOAD token and the quote, where the name of a typed
// LOAD"name",8,1 is when the KERNAL gets it.
const autoNameAt = 0x0202

// loadState sets what a LOAD"name",8,1 from the mounted drive leaves in the
// zero page: the device ($BA), the secondary address ($B9), the logical file
// ($B8, 0 from BASIC), the name ($B7 its length, $BB/$BC its address), the
// load/verify flag ($93), ST ($90, end of file), the end address ($AE/$AF)
// and BASIC's load address ($C3/$C4, the start of BASIC it passes).
func (m *Machine) loadState(name []byte, end uint16) {
	m.ram[0xBA] = m.drive.Device
	m.ram[0xB9] = 1
	m.ram[0xB8] = 0
	copy(m.ram[autoNameAt:autoNameAt+16], name)
	m.ram[0xB7] = byte(len(name))
	m.ram[0xBB], m.ram[0xBC] = autoNameAt&0xFF, autoNameAt>>8
	m.ram[0x93] = 0
	m.ram[0x90] = 0x40
	m.ram[0xAE], m.ram[0xAF] = byte(end), byte(end>>8)
	m.ram[0xC3], m.ram[0xC4] = m.ram[0x2B], m.ram[0x2C]
}

// autoFallbackCycles is when an autostart happens without the READY trap (an
// unknown KERNAL): well after the boot of a stock C64.
const autoFallbackCycles = 3_500_000

func (m *Machine) autoFallback() {
	if !m.traps.ready && m.cpu.Cycles-m.base >= autoFallbackCycles {
		m.autoInject()
	}
}

func (m *Machine) autoInject() {
	a := m.auto
	m.auto = nil
	for _, b := range a.preload {
		if b.End() <= len(m.ram) {
			copy(m.ram[b.Addr:], b.Data)
		}
	}
	load, end, err := m.LoadPRG(a.prg)
	if err != nil {
		return
	}
	if m.drive.Mounted() {
		m.loadState(a.name, end)
	}
	mode := a.mode
	if mode == StartAuto {
		if load == 0x0801 {
			mode = StartRUN
		} else {
			mode = StartSYS
		}
	}
	switch mode {
	case StartRUN:
		m.Type("RUN\r")
	case StartSYS:
		addr := a.sys
		if addr == 0 {
			addr = load
		}
		m.Type(fmt.Sprintf("SYS%d\r", addr))
	}
	m.feedKeyboard()
}
