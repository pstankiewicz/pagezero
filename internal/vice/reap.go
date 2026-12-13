package vice

import (
	"path"
	"strings"
	"sync"
	"time"
)

// On macOS and the BSDs the kernel cannot end VICE when the IDE dies hard
// (SIGKILL, a crash, a go test timeout). Such a VICE is reparented to
// process 1 and runs on. [ReapOrphans] finds these and ends them. A process
// is ended only when all of this holds:
//
//   - its parent is process 1 (a VICE of another IDE or of a parallel test
//     run still has a live parent and is never touched);
//   - its command line holds "-netplayserver pz-" and 16 lowercase hex
//     digits, the nonce PageZero starts every VICE with (see identityOption);
//   - the program before that option has the base name of a VICE emulator.

// reapProc is one line of the process list.
type reapProc struct {
	pid, ppid int
	command   string // the program and its arguments, joined by spaces
}

// viceNames are the emulators PageZero starts (machine.ViceBinary and the
// per-machine choices) and the other VICE programs with the same options.
var viceNames = map[string]bool{
	"x64sc": true, "x64": true, "x64dtv": true, "x128": true, "xvic": true,
	"xplus4": true, "xpet": true, "xcbm2": true, "xcbm5x0": true,
	"xscpu64": true, "vsid": true,
}

// isNonce reports whether s is "pz-" and 16 lowercase hex digits.
func isNonce(s string) bool {
	if len(s) != 3+16 || s[:3] != "pz-" {
		return false
	}
	for i := 3; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// isOrphanVICE applies the rules above to one process.
func isOrphanVICE(p reapProc) bool {
	if p.ppid != 1 || p.pid <= 1 {
		return false
	}
	// PageZero puts the option right after the program, so the program is
	// everything before it (a path may hold spaces).
	const opt = " " + identityOption + " "
	i := strings.Index(p.command, opt)
	if i <= 0 {
		return false
	}
	rest := p.command[i+len(opt):]
	nonce, _, _ := strings.Cut(rest, " ")
	if !isNonce(nonce) {
		return false
	}
	exe := p.command[:i]
	if k := strings.LastIndexByte(exe, '\\'); k >= 0 { // defensive
		exe = exe[k+1:]
	}
	return viceNames[path.Base(exe)]
}

// parsePS reads the output of `ps -axo pid=,ppid=,command=`. It is
// defensive: lines over maxLine bytes, lines that do not start with two
// numbers and anything over maxProcs entries are skipped.
func parsePS(out string) []reapProc {
	const maxLine, maxProcs = 64 << 10, 50000
	var procs []reapProc
	for len(out) > 0 && len(procs) < maxProcs {
		line, rest, _ := strings.Cut(out, "\n")
		out = rest
		if len(line) > maxLine {
			continue
		}
		line = strings.TrimRight(line, "\r")
		pid, line, ok1 := leadingInt(line)
		ppid, line, ok2 := leadingInt(line)
		if !ok1 || !ok2 {
			continue
		}
		procs = append(procs, reapProc{pid: pid, ppid: ppid, command: strings.TrimSpace(line)})
	}
	return procs
}

// leadingInt skips spaces and reads a decimal number of at most 9 digits.
func leadingInt(s string) (n int, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	i := 0
	for i < len(s) && i < 10 && s[i] >= '0' && s[i] <= '9' {
		n = n*10 + int(s[i]-'0')
		i++
	}
	if i == 0 || i > 9 {
		return 0, s, false
	}
	return n, s[i:], true
}

// reapWith ends the orphans in list(): SIGTERM first, then, after grace, a
// kill for those still there. The list is read again before the kill so a
// reused process id is never hit. It returns the number of processes
// signalled.
func reapWith(list func() []reapProc, kill func(pid int, force bool), grace time.Duration, sleep func(time.Duration)) int {
	var pids []int
	for _, p := range list() {
		if isOrphanVICE(p) {
			pids = append(pids, p.pid)
			kill(p.pid, false)
		}
	}
	if len(pids) == 0 {
		return 0
	}
	sleep(grace)
	still := map[int]bool{}
	for _, p := range list() {
		if isOrphanVICE(p) {
			still[p.pid] = true
		}
	}
	for _, pid := range pids {
		if still[pid] {
			kill(pid, true)
		}
	}
	return len(pids)
}

var reapOnce sync.Once

// ReapOrphans ends VICE emulators started by PageZero whose IDE or test run
// died without stopping them. It does the work once per process (the IDE
// calls it at startup, [Launch] before the first start, so test runs clean
// up after killed earlier runs too) and does nothing on Linux and Windows,
// where the system ends the child. It blocks for a moment; call it from a
// goroutine.
func ReapOrphans() {
	reapOnce.Do(func() {
		reapWith(listProcesses, killProcess, 700*time.Millisecond, time.Sleep)
	})
}
