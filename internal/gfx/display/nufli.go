package display

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/gfx"
)

// The NUFLI displayer is PageZero's own code; only the memory image comes
// from the picture. It shows the picture as the NUFLI Editor's files are
// laid out (see gfx.NUFLI) and as RECOIL renders them:
//
//   - Picture line y is raster line 48+y, so that all 100 FLI line pairs,
//     the last at line 198 (raster 246), get a bad line: the VIC-II makes no
//     bad line after raster 247. Lines 0-2 lie in the upper border, so the
//     displayer opens the vertical border: in raster lines 248-250 it
//     switches to 24 rows, which the bottom border check then misses.
//   - Every even line is a bad line: lines 8k naturally ($D011 YSCROLL 0),
//     the others by writing $D011 in cycle 14, which makes the FLI bug of
//     the first 3 cells (the "$FF" colours). Each odd line has the CPU from
//     cycle 11 to 54: it sets the screen ($D018) of the next pair, the
//     sprite colours that change, and the $D011 value of the next bad line.
//     The code is generated per picture and only writes what changes; a
//     model of the bus (nufBA) times every write, and A and X keep $38 and
//     $3E so that even a pair that changes all six colour tables fits.
//   - The eight sprites are on in every line and Y-expanded. Their data
//     counter must be at the row RECOIL reads: it starts at raster 41,
//     a sprite crunch in raster 46 (clearing $D017 in cycle 15) moves it to
//     row 5 for line 0, and when it runs out after lines 122 and 164 the
//     sprites start again from row 0 (Y = 170 and 212). The Y writes for the
//     second restart go where lines 123-163 have time left; the NUFLI
//     Editor leaves that time free too (its "$1x" table entries).
//   - Sprite pointers come from the screen of each line; in the border lines
//     before and after the picture they come from a blank screen in bank 0
//     ($0400, pointers at $07F8 to the empty block at $0780).
//   - Lines 0-127 come from VIC bank 1, lines 128-199 from bank 0. The
//     switch is a $DD00 write in cycle 55 of line 127, after its last bitmap
//     read and before the first sprite pointer read of line 128; $D018
//     stays, so lines 128-129 read a copy of their screen row and pointers
//     at $0280 and $03F8.
//
// The timing is PAL (63 cycles, 312 lines) and checked against VICE x64sc
// (TestRealNUFLI, TestRealNUFLITiming). A picture whose colour changes do
// not fit the cycles is refused with the line that overflows.
const (
	nufIRQLine   = 38     // the raster interrupt that starts the picture
	nufTop       = 48     // raster line of picture line 0
	nufSpriteY   = 41     // the sprites start in this raster line
	nufCrunch    = 46     // the sprite crunch is in cycle 15 of this line
	nufSyncCycle = 50     // the "inc" that absorbs the interrupt jitter starts here (line 41)
	nufBlankD018 = 0x18   // bank 0: screen $0400, its sprite pointers at $07F8
	nufBlankData = 0x0780 // the empty sprite block they point to
	nufLine128   = 0x0000 // bank 0 screen of lines 128-129, $D018 as in line 127
)

// nufRestarts are the raster lines whose Y compare starts the sprites again.
var nufRestarts = [2]int{170, 212}

// nufColK places a colour register write on the screen: a write in cycle c
// changes the pixels from sprite X coordinate 8c+nufColK on. Measured with
// x64sc (TestRealNUFLI): a write in cycle 19 already colours X 46, the last
// pixel pair of the multicolour sprite. A write in cycle 16 still colours
// X 24, the first pixel of the bug sprites, which the line pairs that
// change every colour need.
const nufColK = -106

// nufMargin keeps colour writes this many cycles away from the pixels.
const nufMargin = 0

// NUFLI returns the displayer of a NUFLI picture as a .prg.
func NUFLI(n *gfx.NUFLI) ([]byte, error) {
	p, _, err := nufliProgram(n, 0)
	return p, err
}

// nufliProgram builds the displayer; adjust moves the jitter absorbing
// "inc" (for the timing test only).
func nufliProgram(n *gfx.NUFLI, adjust int) ([]byte, map[string]int, error) {
	if n == nil {
		return nil, nil, errors.New("display: no picture")
	}
	mem := newMemory()
	if err := mem.put(gfx.NUFLILoad, n.Image()); err != nil {
		return nil, nil, err
	}
	src, _, err := nufliSource(n, adjust)
	if err != nil {
		return nil, nil, err
	}
	labels, err := mem.assemble(src)
	if err != nil {
		return nil, nil, err
	}
	if labels["codeend"] > gfx.NUFLILoad {
		return nil, nil, fmt.Errorf("display: the displayer code ends at $%04X, over the picture", labels["codeend"])
	}
	return mem.prg(), labels, nil
}

// ctime is a moment of the frame: raster line and cycle (1-63).
type ctime struct{ line, cyc int }

func (t ctime) next() ctime {
	if t.cyc == 63 {
		return ctime{t.line + 1, 1}
	}
	return ctime{t.line, t.cyc + 1}
}

func (t ctime) prev() ctime {
	if t.cyc == 1 {
		return ctime{t.line - 1, 63}
	}
	return ctime{t.line, t.cyc - 1}
}

// nufBA says whether the VIC-II holds BA low (stops the CPU on reads).
func nufBA(t ctime) bool {
	shown := func(l int) bool { return l > nufSpriteY && l <= nufRestarts[1]+42 }
	if t.cyc >= 55 && shown(t.line+1) || t.cyc <= 10 && shown(t.line) {
		return true // sprite pointer and data reads
	}
	y := t.line - nufTop
	if y >= 0 && y < 200 && y&1 == 0 {
		if y&7 == 0 {
			return t.cyc >= 12 && t.cyc <= 54
		}
		return t.cyc >= 15 && t.cyc <= 54 // the FLI bad line from the write in cycle 14
	}
	return false
}

// nufAEC says whether the VIC-II has the bus: 3 cycles after BA went low.
func nufAEC(t ctime) bool {
	for i := 0; i < 4; i++ {
		if !nufBA(t) {
			return false
		}
		t = t.prev()
	}
	return true
}

// nins is one instruction of the generated code.
type nins struct {
	op   string // lda ldx ldy sta stx sty nop bit inc
	mode byte   // '#' immediate, 'z' zero page, 'a' absolute, 'x' absolute,X, 0 implied
	arg  int
	lbl  string // label before it
	// a store must land in cycles [rel, dl] of line (line 0: anywhere)
	line, rel, dl int
}

func (i nins) pattern() string {
	switch i.op {
	case "lda", "ldx", "ldy":
		return map[byte]string{'#': "RR", 'z': "RRR", 'a': "RRRR"}[i.mode]
	case "sta", "stx", "sty":
		return map[byte]string{'z': "RRW", 'a': "RRRW", 'x': "RRRRW"}[i.mode]
	case "nop":
		return "RR"
	case "bit":
		return "RRR"
	case "inc":
		return "RRRWW"
	}
	panic("display: unknown instruction " + i.op)
}

func (i nins) text() string {
	switch i.mode {
	case '#':
		return fmt.Sprintf("%s #$%02x", i.op, i.arg)
	case 'z':
		return fmt.Sprintf("%s $%02x", i.op, i.arg)
	case 'a':
		return fmt.Sprintf("%s $%04x", i.op, i.arg)
	case 'x':
		return fmt.Sprintf("%s $%04x,x", i.op, i.arg)
	}
	return i.op
}

// reg is the register an instruction loads or stores: 0 A, 1 X, 2 Y.
func (i nins) reg() int { return strings.IndexByte("axy", i.op[2]) }

// nemit runs the generated code on a model of the CPU and the VIC-II's bus
// use, so that the time of every write is known.
type nemit struct {
	t     ctime  // the next opcode fetch is tried here
	regs  [3]int // known register values, -1 unknown
	zp    map[int]int
	code  []nins
	fetch []ctime // when each instruction's opcode fetch was first tried
}

func (e *nemit) clone() *nemit {
	c := *e
	c.code = append([]nins(nil), e.code...)
	c.fetch = append([]ctime(nil), e.fetch...)
	return &c
}

// exec runs one instruction and returns when its (last) write lands.
func (e *nemit) exec(in nins) (ctime, error) {
	var w ctime
	for k, c := range in.pattern() {
		if c == 'R' {
			if k == 0 {
				e.fetch = append(e.fetch, e.t)
			}
			for nufBA(e.t) {
				e.t = e.t.next()
			}
		} else if nufAEC(e.t) {
			return w, fmt.Errorf("display: write in %d/%d while the VIC-II has the bus", e.t.line, e.t.cyc)
		} else {
			w = e.t
		}
		e.t = e.t.next()
	}
	e.code = append(e.code, in)
	switch in.op {
	case "lda", "ldx", "ldy":
		v := in.arg
		if in.mode == 'z' {
			v = e.zp[in.arg]
		}
		e.regs[in.reg()] = v
	case "sta", "stx", "sty":
		if in.line != 0 && (w.line != in.line || w.cyc < in.rel || w.cyc > in.dl) {
			return w, fmt.Errorf("display: write to $%04X in %d/%d, not in %d/%d-%d", in.arg, w.line, w.cyc, in.line, in.rel, in.dl)
		}
	}
	return w, nil
}

// holder is the register that holds val, or -1.
func (e *nemit) holder(val int) int {
	for r := 0; r < 3; r++ {
		if e.regs[r] == val {
			return r
		}
	}
	return -1
}

// store writes val to addr, loading Y unless a register holds val. In the
// picture A and X keep the $D011 values $38 and $3E, as in Crest's own
// displayer: then even a line pair that changes every colour fits.
func (e *nemit) store(addr, val int, line, rel, dl int) (ctime, error) {
	r := e.holder(val)
	if r < 0 {
		if _, err := e.exec(nins{op: "ldy", mode: '#', arg: val}); err != nil {
			return ctime{}, err
		}
		r = 2
	}
	return e.exec(nins{op: "st" + "axy"[r:r+1], mode: 'a', arg: addr, line: line, rel: rel, dl: dl})
}

// pad waits until the next opcode fetch is in cycle c of the line.
func (e *nemit) pad(line, c int) error {
	for e.t.line < line {
		t := e.t
		for nufBA(t) {
			t = t.next()
		}
		if t.line > line {
			return fmt.Errorf("display: line %d is over", line)
		}
		if _, err := e.exec(nins{op: "nop"}); err != nil {
			return err
		}
	}
	if e.t.line > line {
		return fmt.Errorf("display: line %d is over", line)
	}
	d := c - e.t.cyc
	if c == 55 && d < 0 && e.t.cyc <= 57 {
		// The last instruction wrote in cycle 55 or later: the CPU stops
		// on the next read all the same.
		return nil
	}
	if d < 0 || d == 1 {
		return fmt.Errorf("display: cannot wait %d cycles in line %d", d, line)
	}
	for ; d > 4 || d == 3; d -= 3 {
		if _, err := e.exec(nins{op: "bit", mode: 'z', arg: 0xea}); err != nil {
			return err
		}
	}
	for ; d > 0; d -= 2 {
		if _, err := e.exec(nins{op: "nop"}); err != nil {
			return err
		}
	}
	return nil
}

// nufJob is a register write that must land in cycles [rel, dl] of its line.
type nufJob struct{ addr, val, rel, dl int }

// nufLine is what an odd picture line (or a border line) does.
type nufLine struct {
	raster int
	jobs   []nufJob
	endV   int // $D011 value of the next bad line, -1 none
	carry  int // the first value the line after needs, -1 none
	bank   int // zero page address of the $DD00 value to write in cycle 55, 0 none
}

// nufReg is the VIC-II register of sprite colour i (gfx.NUFLI.SpriteColours).
func nufReg(i int) int {
	switch i {
	case 7:
		return 0xD025
	case 8:
		return 0xD02E
	case 9:
		return 0xD026
	}
	return 0xD027 + i
}

// nufSpan is the X range (sprite coordinates) of the sprite colour i shows in.
func nufSpan(i int) (int, int) {
	if i >= 1 && i <= 6 {
		return 48 * i, 48*i + 47
	}
	return 24, 47
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// nufBefore is the last cycle a write can land in to change the first
// pixel of colour i's sprite in this line; nufAfter the first cycle it can
// land in without changing its last pixel.
func nufBefore(i int) int {
	x0, _ := nufSpan(i)
	return floorDiv(x0-nufColK, 8) - nufMargin
}

func nufAfter(i int) int {
	_, x1 := nufSpan(i)
	return floorDiv(x1-nufColK, 8) + 1 + nufMargin
}

// nufD018 is the $D018 value of the screen at addr (bitmap at +$2000).
func nufD018(addr int) int { return (addr&0x3FFF)/0x400<<4 | 8 }

const (
	zpDummy = 0x02
	zpBank0 = 0x03
	zpBank1 = 0x04
	zpConst = 0x10 // constants for loads that must take a cycle longer
)

// nufGen generates the frame code.
type nufGen struct {
	n      *gfx.NUFLI
	e      *nemit
	sb     strings.Builder
	consts map[int]int // value -> zero page address
	flex   int         // sprite Y writes still to do
}

func (g *nufGen) constant(v int) int {
	if a, ok := g.consts[v]; ok {
		return a
	}
	a := zpConst + len(g.consts)
	g.consts[v] = a
	g.e.zp[a] = v
	return a
}

// lineJobs lists what odd line y (-1: raster 47) must write.
func (g *nufGen) lineJobs(y int) []nufJob {
	var jobs []nufJob
	if y >= 1 {
		was, now := g.n.SpriteColours(y-1), g.n.SpriteColours(y)
		for i := 0; i < 10; i++ {
			if was[i]&15 != now[i]&15 {
				jobs = append(jobs, nufJob{nufReg(i), int(now[i] & 15), 1, nufBefore(i)})
			}
		}
	}
	if y+1 <= 199 {
		if y >= 0 {
			now, next := g.n.SpriteColours(y), g.n.SpriteColours(y+1)
			for i := 0; i < 10; i++ {
				if now[i]&15 != next[i]&15 {
					jobs = append(jobs, nufJob{nufReg(i), int(next[i] & 15), nufAfter(i), 55})
				}
			}
		}
		if y != 127 && (y < 0 || gfx.NUFLIScreen(y+1) != gfx.NUFLIScreen(y)) {
			jobs = append(jobs, nufJob{0xD018, nufD018(gfx.NUFLIScreen(y + 1)), 11, 55})
		}
		if (y+1)&7 == 0 && y >= 0 {
			jobs = append(jobs, nufJob{0xD011, 0x38, 11, 55})
		}
	} else {
		jobs = append(jobs, nufJob{0xD018, nufBlankD018, 11, 55})
	}
	sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].dl < jobs[b].dl })
	return jobs
}

func (g *nufGen) line(y int) nufLine {
	l := nufLine{raster: nufTop + y, jobs: g.lineJobs(y), endV: -1, carry: -1}
	if y+2 <= 199 {
		if next := g.lineJobs(y + 2); len(next) > 0 {
			l.carry = next[0].val
		}
	}
	if y+1 <= 199 && (y+1)&7 != 0 {
		l.endV = 0x38 | (y+1)&7
	}
	switch y {
	case 127:
		l.bank = zpBank0
	}
	return l
}

// tryLine generates l on a copy of the emitter; flex sprite Y writes are
// added at the end of the jobs.
func (g *nufGen) tryLine(l nufLine, flex int, preload bool) (*nemit, error) {
	e := g.e.clone()
	start := len(e.code)
	pending := append([]nufJob(nil), l.jobs...)
	fl := 8 - g.flex
	doFlex := func() error {
		_, err := e.store(0xD001+2*fl, nufRestarts[1], 0, 0, 0)
		fl++
		flex--
		return err
	}
	for len(pending) > 0 {
		best := -1
		for k, j := range pending {
			c := e.clone()
			w, err := c.store(j.addr, j.val, 0, 0, 0)
			if err != nil || w.line != l.raster || w.cyc > j.dl {
				return nil, fmt.Errorf("display: NUFLI line %d: no time for $%04X", l.raster-nufTop, j.addr)
			}
			if w.cyc >= j.rel && (best < 0 || j.dl < pending[best].dl) {
				best = k
			}
		}
		if best < 0 {
			var err error
			if flex > 0 {
				err = doFlex()
			} else {
				_, err = e.exec(nins{op: "nop"})
			}
			if err != nil {
				return nil, err
			}
			continue
		}
		j := pending[best]
		if _, err := e.store(j.addr, j.val, l.raster, j.rel, j.dl); err != nil {
			return nil, err
		}
		pending = append(pending[:best], pending[best+1:]...)
	}
	for flex > 0 {
		if err := doFlex(); err != nil {
			return nil, err
		}
	}
	var tail []nins
	if l.endV >= 0 && e.holder(l.endV) < 0 {
		tail = append(tail, nins{op: "ldy", mode: '#', arg: l.endV})
	} else if preload && l.carry >= 0 && e.holder(l.carry) < 0 {
		tail = append(tail, nins{op: "ldy", mode: '#', arg: l.carry})
	}
	for _, in := range tail {
		if _, err := e.exec(in); err != nil {
			return nil, err
		}
	}
	target := 55
	if l.bank != 0 {
		target = 49
	}
	if e.t.line > l.raster || e.t.line == l.raster && e.t.cyc > target && !(target == 55 && e.t.cyc <= 57) {
		return nil, fmt.Errorf("display: NUFLI line %d: out of cycles", l.raster-nufTop)
	}
	if e.t.line == l.raster && target-e.t.cyc == 1 {
		// One cycle too few to wait: make the last immediate load of the
		// line a zero page load and run the line again.
		k := -1
		for i := len(e.code) - 1; i >= start; i-- {
			if e.code[i].mode == '#' {
				k = i
				break
			}
		}
		if k < 0 {
			return nil, fmt.Errorf("display: NUFLI line %d: cannot wait one cycle", l.raster-nufTop)
		}
		code := append([]nins(nil), e.code[start:]...)
		code[k-start].mode, code[k-start].arg = 'z', g.constant(code[k-start].arg)
		e = g.e.clone()
		for _, in := range code {
			if _, err := e.exec(in); err != nil {
				return nil, err
			}
		}
	}
	if err := e.pad(l.raster, target); err != nil {
		return nil, err
	}
	if l.bank != 0 {
		if _, err := e.exec(nins{op: "ldy", mode: 'z', arg: l.bank}); err != nil {
			return nil, err
		}
		if _, err := e.exec(nins{op: "sty", mode: 'a', arg: 0xDD00, line: l.raster, rel: 55, dl: 55}); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// emitLine generates an odd line, with as many sprite Y writes as fit when
// they are due.
func (g *nufGen) emitLine(y int, l nufLine) error {
	r := l.raster
	flexOK := r > nufRestarts[0] && r < nufRestarts[1]
	var firstErr error
	for _, pre := range []bool{true, false} {
		max := 0
		if flexOK {
			max = g.flex
		}
		for f := max; f >= 0; f-- {
			e, err := g.tryLine(l, f, pre)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			g.e = e
			g.flex -= f
			return nil
		}
	}
	return firstErr
}

// nufliSource generates the displayer source.
func nufliSource(n *gfx.NUFLI, adjust int) (string, map[string]ctime, error) {
	g := &nufGen{n: n, consts: map[int]int{}, flex: 8}
	w := func(format string, a ...any) { fmt.Fprintf(&g.sb, format+"\n", a...) }
	// The frame code, from the cycle the jitter absorbing "inc" ends in.
	g.e = &nemit{t: ctime{nufSpriteY, 55}, regs: [3]int{nufSpriteY, -1, -1}, zp: map[int]int{zpBank0: -1, zpBank1: -1}}
	label := map[int]string{}
	mark := func(name string) { label[len(g.e.code)] = name }
	// Raster lines 42-45: the Y of the first restart and the colours of
	// line 0, then A = X = 0 for the crunch.
	type wr struct{ addr, val int }
	var setup []wr
	for s := 0; s < 8; s++ {
		setup = append(setup, wr{0xD001 + 2*s, nufRestarts[0]})
	}
	c0 := n.SpriteColours(0)
	for i := 0; i < 10; i++ {
		setup = append(setup, wr{nufReg(i), int(c0[i] & 15)})
	}
	for r := nufSpriteY + 1; r < nufCrunch; r++ {
		for len(setup) > 0 {
			c := g.e.clone()
			limit := 53 // room to wait until cycle 55
			if r == nufCrunch-1 {
				limit = 49 // and for the two loads
			}
			if _, err := c.store(setup[0].addr, setup[0].val, r, 1, 55); err != nil || c.t.line != r || c.t.cyc > limit {
				break
			}
			g.e = c
			setup = setup[1:]
		}
		if r == nufCrunch-1 {
			if len(setup) > 0 {
				return "", nil, errors.New("display: NUFLI setup does not fit")
			}
			for _, in := range []nins{{op: "lda", mode: '#', arg: 0}, {op: "ldx", mode: '#', arg: 0}} {
				if _, err := g.e.exec(in); err != nil {
					return "", nil, err
				}
			}
		}
		if err := g.e.pad(r, 55); err != nil {
			return "", nil, err
		}
	}
	// The sprite crunch: $D017 cleared in cycle 15, set again in the line.
	mark("crunch")
	for _, in := range []nins{
		{op: "sta", mode: 'x', arg: 0xD017, line: nufCrunch, rel: 15, dl: 15},
		{op: "lda", mode: '#', arg: 0xFF},
		{op: "sta", mode: 'a', arg: 0xD017, line: nufCrunch, rel: 16, dl: 54},
		{op: "lda", mode: '#', arg: 0x38},
		{op: "ldx", mode: '#', arg: 0x3E},
	} {
		if _, err := g.e.exec(in); err != nil {
			return "", nil, err
		}
	}
	if err := g.e.pad(nufCrunch, 55); err != nil {
		return "", nil, err
	}
	// Raster 47 and the picture.
	for y := -1; y < 200; y += 2 {
		if y > 0 && (y-1)&7 != 0 {
			mark(fmt.Sprintf("fli%d", y-1))
			r := g.e.holder(0x38 | (y-1)&7)
			if r < 0 {
				return "", nil, fmt.Errorf("display: NUFLI line %d: no register holds the $D011 value", y-1)
			}
			if _, err := g.e.exec(nins{op: "st" + "axy"[r:r+1], mode: 'a', arg: 0xD011, line: nufTop + y - 1, rel: 14, dl: 14}); err != nil {
				return "", nil, err
			}
		}
		if y < 0 {
			// Raster 47: from the blank screen in bank 0 to line 0's screen
			// in bank 1, for the sprite pointers read from cycle 58 on.
			mark("border")
			for _, in := range []nins{
				{op: "ldy", mode: 'z', arg: zpBank1},
				{op: "sty", mode: 'a', arg: 0xDD00, line: nufTop - 1, rel: 11, dl: 57},
			} {
				if _, err := g.e.exec(in); err != nil {
					return "", nil, err
				}
			}
		} else {
			mark(fmt.Sprintf("ln%d", y))
		}
		if err := g.emitLine(y, g.line(y)); err != nil {
			return "", nil, err
		}
		if y > nufRestarts[1]-nufTop-2 && g.flex > 0 {
			return "", nil, fmt.Errorf("display: NUFLI: no time for the sprite Y writes before line %d", y)
		}
	}
	// Raster 248: 24 rows, so that the bottom border is never switched on.
	mark("done")
	for _, in := range []nins{
		{op: "lda", mode: '#', arg: 0x30},
		{op: "sta", mode: 'a', arg: 0xD011, line: nufTop + 200, rel: 1, dl: 63},
	} {
		if _, err := g.e.exec(in); err != nil {
			return "", nil, err
		}
	}

	// The program around the frame code.
	w("dummy = $%02x", zpDummy)
	w("bank0 = $%02x", zpBank0)
	w("bank1 = $%02x", zpBank1)
	g.sb.WriteString(basicStub)
	w("        sei")
	w("        lda #$7f")
	w("        sta $dc0d")
	w("        sta $dd0d")
	w("        lda $dc0d")
	w("        lda $dd0d")
	w("        lda #$35")
	w("        sta $01")
	w("        lda #0")
	w("        sta $d01a")
	w("        sta $d015")
	w("        sta $d020")
	w("        sta $d021")
	w("        lda #$0b") // screen off until the first frame
	w("        sta $d011")
	w("        lda #$08")
	w("        sta $d016")
	for s, x := range []int{24, 48, 96, 144, 192, 240, 288, 24} {
		w("        lda #%d", x&0xFF)
		w("        sta $d0%02x", 2*s)
	}
	w("        lda #$40") // sprite 6 is right of X 255
	w("        sta $d010")
	w("        lda #$7e") // sprites 1-6 X-expanded
	w("        sta $d01d")
	w("        lda #$80") // sprite 7 multicolour
	w("        sta $d01c")
	w("        lda #$ff") // all behind the bitmap's set pixels
	w("        sta $d01b")
	w("        lda $dd00")
	w("        and #$fc")
	w("        ora #%d", bankBits(0x4000))
	w("        sta bank1")
	w("        ora #%d", bankBits(0x0000))
	w("        sta bank0")
	w("        sta $dd00")
	w("        lda #$%02x", nufBlankD018)
	w("        sta $d018")
	// The blank screen's sprite pointers and their empty block; lines
	// 128-129 read their screen row and sprite pointers from bank 0's
	// $0000, as the $D018 value of line 127 says there: a copy of the
	// $2000 screen's.
	w("        ldx #63")
	w("        lda #0")
	w("blank   sta $%04x,x", nufBlankData)
	w("        dex")
	w("        bpl blank")
	w("        ldx #7")
	w("ptrs    lda #$%02x", nufBlankData/64)
	w("        sta $%04x,x", nufBlankD018>>4*0x400+0x3F8)
	w("        lda $%04x,x", gfx.NUFLIScreen(128)+0x3F8)
	w("        sta $%04x,x", nufLine128+0x3F8)
	w("        dex")
	w("        bpl ptrs")
	w("        ldx #39")
	w("row16   lda $%04x,x", gfx.NUFLIScreen(128)+640)
	w("        sta $%04x,x", nufLine128+640)
	w("        dex")
	w("        bpl row16")
	keys := make([]int, 0, len(g.consts))
	for v := range g.consts {
		keys = append(keys, v)
	}
	sort.Ints(keys)
	for _, v := range keys {
		w("        lda #$%02x", v)
		w("        sta $%02x", g.consts[v])
	}
	w("        lda #<irq")
	w("        sta $fffe")
	w("        lda #>irq")
	w("        sta $ffff")
	w("        lda #<nmi")
	w("        sta $fffa")
	w("        lda #>nmi")
	w("        sta $fffb")
	w("        lda #%d", nufIRQLine)
	w("        sta $d012")
	w("        lda #$ff")
	w("        sta $d019")
	w("        lda #1")
	w("        sta $d01a")
	w("        cli")
	// The idle loop is 5 cycles long: the interrupt comes in all its phases.
	w("idle    nop")
	w("        jmp idle")
	w("nmi     rti")
	w("")
	// The interrupt, entered in cycle fliIRQEntry (+0..2) of raster 38.
	w("irq     lda #$38")  // 2: bitmap, 25 rows, YSCROLL 0
	w("        sta $d011") // 4
	w("        lda #$%02x", nufBlankD018)
	w("        sta $d018")
	w("        lda bank0") // 3
	w("        sta $dd00")
	w("        lda #$ff")
	w("        sta $d015")
	w("        sta $d017")
	w("        lda #%d", nufSpriteY)
	for s := 0; s < 8; s++ {
		w("        sta $d0%02x", 2*s+1)
	}
	cyc := 2 + 4 + 2 + 4 + 3 + 4 + 2 + 4 + 4 + 2 + 8*4
	// The "inc" reads in its first 3 cycles and writes in the last 2: when
	// it starts in cycle 50, 51 or 52 of raster 41, the opcode after it is
	// fetched in cycle 55-57, where the sprites, switched on in that very
	// line, stop the CPU until cycle 11 of the next one.
	target := (nufSpriteY-nufIRQLine)*63 + nufSyncCycle - fliIRQEntry + adjust
	emitDelay(&g.sb, target-cyc)
	w("        inc dummy")
	for i, in := range g.e.code {
		if name, ok := label[i]; ok {
			w("%s", name)
		}
		w("        %s", in.text())
	}
	w("        lda #1")
	w("        sta $d019")
	w("        rti")
	w("codeend")
	times := map[string]ctime{}
	for i, name := range label {
		times[name] = g.e.fetch[i]
	}
	return g.sb.String(), times, nil
}
