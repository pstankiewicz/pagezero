package io

import "strconv"

// CIA1 is the first CIA, $DC00-$DC0F, repeated every 16 bytes up to $DCFF:
// keyboard, joysticks, timers, the IRQ.
var CIA1 = &Chip{Name: "CIA 1", Base: 0xDC00, Last: 0xDCFF, Period: 16, Regs: ciaRegs(0xDC00, true)}

// CIA2 is the second CIA, $DD00-$DD0F, repeated every 16 bytes up to $DDFF:
// VIC bank, serial bus, user port, the NMI.
var CIA2 = &Chip{Name: "CIA 2", Base: 0xDD00, Last: 0xDDFF, Period: 16, Regs: ciaRegs(0xDD00, false)}

func bcd(v uint8) string { return strconv.Itoa(int(v>>4)*10 + int(v&15)) }

func joyBits() []Field {
	names := [5]string{"UP", "DOWN", "LEFT", "RIGHT", "FIRE"}
	out := make([]Field, 0, 8)
	for i, n := range names {
		out = append(out, flagV(uint8(i), "JOY "+n, "Joystick "+n+" (active low: 0 = pressed)", "pressed", "released"))
	}
	return out
}

func ddrFields(port string) []Field {
	out := make([]Field, 8)
	for i := range out {
		n := strconv.Itoa(i)
		out[i] = flagV(uint8(i), "P"+port+n, "Direction of port "+port+" bit "+n, "input", "output")
	}
	return out
}

func ciaRegs(base uint16, first bool) []Register {
	r := make([]Register, 0, 16)
	add := func(name, desc string, access Access, fields []Field) {
		r = append(r, Register{Addr: base + uint16(len(r)), Name: name, Desc: desc, Access: access, Fields: fields})
	}
	if first {
		pra := append(joyBits(), num(5, 3, "COL5-7", "Keyboard column select bits 5-7 (write; active low)"))
		add("CIAPRA", "Port A: keyboard column select (write), joystick 2 (read)", ReadWrite, pra)
		prb := append(joyBits(), num(5, 3, "ROW5-7", "Keyboard rows 5-7 (read; 0 = a key is down in a selected column)"))
		add("CIAPRB", "Port B: keyboard rows (read), joystick 1", ReadWrite, prb)
	} else {
		add("CI2PRA", "Port A: VIC-II bank (bits 0-1, inverted) and the serial bus", ReadWrite, []Field{
			{Name: "VA", Shift: 0, Width: 2, Desc: "VIC-II bank, inverted: 3 = bank 0 ($0000), 0 = bank 3 ($C000)",
				Text: func(v uint8) string {
					bank := 3 - int(v&3)
					return "bank " + strconv.Itoa(bank) + " " + hex("$", bank<<14) + "-" + hex("$", bank<<14|0x3FFF)
				}},
			flag(2, "TXD", "RS-232 data out (user port)"),
			flag(3, "ATN OUT", "Serial bus ATN out (inverted)"),
			flag(4, "CLK OUT", "Serial bus CLK out (inverted)"),
			flag(5, "DATA OUT", "Serial bus DATA out (inverted)"),
			flag(6, "CLK IN", "Serial bus CLK in (inverted)"),
			flag(7, "DATA IN", "Serial bus DATA in (inverted)"),
		})
		add("CI2PRB", "Port B: user port", ReadWrite, perBit("PB", "User port pin PB"))
	}
	add("DDRA", "Data direction of port A (1 = output)", ReadWrite, ddrFields("A"))
	add("DDRB", "Data direction of port B (1 = output)", ReadWrite, ddrFields("B"))
	add("TALO", "Timer A, low byte (read: counter; write: latch)", ReadWrite, whole("TA", "Timer A low byte"))
	add("TAHI", "Timer A, high byte", ReadWrite, whole("TA", "Timer A high byte"))
	add("TBLO", "Timer B, low byte (read: counter; write: latch)", ReadWrite, whole("TB", "Timer B low byte"))
	add("TBHI", "Timer B, high byte", ReadWrite, whole("TB", "Timer B high byte"))
	add("TOD10", "Time of day: tenths of a second (BCD)", ReadWrite, []Field{num(0, 4, "TENTHS", "Tenths of a second")})
	add("TODSEC", "Time of day: seconds (BCD)", ReadWrite, []Field{{Name: "SEC", Shift: 0, Width: 7, Desc: "Seconds", Text: bcd7}})
	add("TODMIN", "Time of day: minutes (BCD)", ReadWrite, []Field{{Name: "MIN", Shift: 0, Width: 7, Desc: "Minutes", Text: bcd7}})
	add("TODHR", "Time of day: hours (BCD, 1-12) and AM/PM; reading latches the clock until tenths are read", ReadWrite, []Field{
		{Name: "HOUR", Shift: 0, Width: 5, Desc: "Hours", Text: func(v uint8) string { return bcd(v) }},
		flagV(7, "PM", "AM or PM", "AM", "PM"),
	})
	add("SDR", "Serial data register", ReadWrite, whole("SDR", "Serial shift register"))
	add("CIAICR", "Interrupt control. Read: pending interrupts (reading clears them). Write: bit 7 = set (1) or clear (0) the mask bits written as 1", ReadWrite, []Field{
		flag(0, "TA", "Timer A underflow"),
		flag(1, "TB", "Timer B underflow"),
		flag(2, "ALARM", "TOD clock reached the alarm time"),
		flag(3, "SP", "Serial port: byte shifted"),
		flag(4, "FLAG", "FLAG pin (negative edge)"),
		flag(7, "IR", "An interrupt occurred (read) / set-clear (write)"),
	})
	add("CIACRA", "Control register A: timer A and the TOD clock frequency", ReadWrite, []Field{
		flag(0, "START", "Timer A running"),
		flag(1, "PBON", "Timer A output on port B bit 6"),
		flagV(2, "OUTMODE", "Port B output mode", "pulse", "toggle"),
		flagV(3, "RUNMODE", "Run mode", "continuous", "one-shot"),
		flag(4, "LOAD", "Force load of the latch (strobe; reads 0)"),
		flagV(5, "INMODE", "Timer A counts", "system clock (phi2)", "CNT pin"),
		flagV(6, "SPMODE", "Serial port", "input", "output"),
		flagV(7, "TODIN", "TOD clock input frequency", "60 Hz", "50 Hz"),
	})
	add("CIACRB", "Control register B: timer B and the TOD alarm", ReadWrite, []Field{
		flag(0, "START", "Timer B running"),
		flag(1, "PBON", "Timer B output on port B bit 7"),
		flagV(2, "OUTMODE", "Port B output mode", "pulse", "toggle"),
		flagV(3, "RUNMODE", "Run mode", "continuous", "one-shot"),
		flag(4, "LOAD", "Force load of the latch (strobe; reads 0)"),
		{Name: "INMODE", Shift: 5, Width: 2, Desc: "Timer B counts", Values: []string{
			"system clock (phi2)", "CNT pin", "timer A underflows", "timer A underflows while CNT is high"}},
		flagV(7, "ALARM", "Writes to the TOD registers set", "the clock", "the alarm"),
	})
	return r
}

func bcd7(v uint8) string { return bcd(v & 0x7F) }

// TimerState is the state of a CIA timer decoded from its registers.
type TimerState struct {
	Value   uint16 // the counter
	Running bool
	OneShot bool
	// Input tells what the timer counts: "system clock (phi2)", "CNT pin",
	// "timer A underflows" or "timer A underflows while CNT is high".
	Input string
}

// DecodeTimers decodes both timers from regs, the 16 registers of a CIA
// (index 0 is $DC00 or $DD00). Missing registers read as zero.
func DecodeTimers(regs []byte) (a, b TimerState) {
	at := func(i int) byte {
		if i < len(regs) {
			return regs[i]
		}
		return 0
	}
	cra, crb := at(14), at(15)
	a = TimerState{Value: uint16(at(4)) | uint16(at(5))<<8, Running: cra&1 != 0, OneShot: cra&8 != 0}
	a.Input = "system clock (phi2)"
	if cra&0x20 != 0 {
		a.Input = "CNT pin"
	}
	b = TimerState{Value: uint16(at(6)) | uint16(at(7))<<8, Running: crb&1 != 0, OneShot: crb&8 != 0}
	b.Input = TimerBInput(crb >> 5 & 3)
	return a, b
}

// TimerBInput names the timer B input mode bits (control register B,
// bits 5-6).
func TimerBInput(m byte) string {
	return [4]string{
		"system clock (phi2)", "CNT pin", "timer A underflows", "timer A underflows while CNT is high",
	}[m&3]
}

// TOD is a decoded time-of-day clock.
type TOD struct {
	Hours, Minutes, Seconds, Tenths int
	PM                              bool
}

// DecodeTOD decodes the clock from the 16 registers of a CIA.
func DecodeTOD(regs []byte) TOD {
	at := func(i int) int {
		if i < len(regs) {
			return int(regs[i])
		}
		return 0
	}
	dec := func(v int) int { return v>>4*10 + v&15 }
	return TOD{
		Tenths:  at(8) & 15,
		Seconds: dec(at(9) & 0x7F),
		Minutes: dec(at(10) & 0x7F),
		Hours:   dec(at(11) & 0x1F),
		PM:      at(11)&0x80 != 0,
	}
}

// String formats the time as "01:02:03.4 PM".
func (t TOD) String() string {
	two := func(n int) string {
		if n < 10 {
			return "0" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	ap := " AM"
	if t.PM {
		ap = " PM"
	}
	return two(t.Hours) + ":" + two(t.Minutes) + ":" + two(t.Seconds) + "." + strconv.Itoa(t.Tenths) + ap
}

// VICBank decodes bits 0-1 of $DD00 into the VIC-II bank (0-3) and its base
// address.
func VICBank(dd00 byte) (bank int, base uint16) {
	bank = 3 - int(dd00&3)
	return bank, uint16(bank) << 14
}
