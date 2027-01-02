package vice

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"pagezero/internal/vice/binmon"
)

// Errors returned by this package.
var (
	// ErrAlreadyRunning: the IDE runs one emulator at a time.
	ErrAlreadyRunning = errors.New("vice: an emulator session is already running")
	// ErrKilled is returned by Stop when VICE did not quit in time and was killed.
	ErrKilled = errors.New("vice: emulator did not quit in time and was killed")
)

// StartFailure says why VICE could not be started (StartError.Kind).
type StartFailure int

const (
	StartOther     StartFailure = iota // none of the cases below
	StartNotRun                        // the program could not be run at all (missing, not executable)
	StartTimeout                       // VICE did not answer on its monitor within the start timeout and was stopped
	StartExited                        // VICE ended by itself while starting
	StartPortTaken                     // every attempt found the monitor port taken by another process
)

// StartError is a failed start of VICE. Error is the full technical text
// (for the log); Kind, Detail and Timeout are what the IDE tells the user.
type StartError struct {
	Kind StartFailure
	// Detail is the last line VICE printed or, when it printed nothing, how
	// it ended ("exit status 3"); for StartNotRun the system's reason.
	// Cleaned of control characters and capped at maxDetail runes.
	Detail string
	// Timeout is the start timeout that ran out (StartTimeout).
	Timeout time.Duration
	Err     error
}

func (e *StartError) Error() string { return e.Err.Error() }
func (e *StartError) Unwrap() error { return e.Err }

// maxDetail caps StartError.Detail.
const maxDetail = 160

// detailText cleans one line for StartError.Detail: control characters
// become spaces, the length is capped.
func detailText(l string) string {
	r := []rune(strings.TrimSpace(l))
	for i, c := range r {
		if c < 0x20 || c == 0x7f {
			r[i] = ' '
		}
	}
	if len(r) > maxDetail {
		return string(r[:maxDetail]) + "…"
	}
	return string(r)
}

// lastLine is the last line of out that has text.
func lastLine(out string) string {
	for out != "" {
		i := strings.LastIndexByte(strings.TrimRight(out, "\r\n"), '\n')
		l := strings.TrimSpace(out[i+1:])
		if l != "" {
			return l
		}
		if i < 0 {
			break
		}
		out = out[:i]
	}
	return ""
}

// The one session of the IDE.
var (
	slotMu   sync.Mutex
	slot     *Session      // live session, if any
	reserved bool          // a Launch is starting a session
	flight   *launchFlight // that Launch, so Shutdown can end it
)

// launchFlight is a Launch in progress: Shutdown cancels it and waits for
// done, which release closes once the slot is settled.
type launchFlight struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// killWait bounds the wait for a killed emulator to end.
const killWait = 5 * time.Second

// shutdownWait bounds how long [Shutdown] waits for a cancelled Launch to
// end: the launch kills its half-started emulator and waits up to killWait.
var shutdownWait = killWait + 3*time.Second

// Session is a running emulator with its monitor connection.
//
// The emulator never outlives the IDE:
//   - Linux: the kernel kills it when the IDE dies (PR_SET_PDEATHSIG).
//   - Windows: it runs in a job object that kills it when the IDE ends.
//   - macOS and other Unix: no such facility exists. The IDE must call
//     [Shutdown] (or Stop) when it exits normally or receives
//     SIGINT/SIGTERM/SIGHUP; a hard kill of the IDE leaves VICE running.
type Session struct {
	cmd    *exec.Cmd
	addr   string
	text   string // text monitor address; empty when not started
	client *binmon.Client
	out    *tail

	stopTimeout time.Duration
	lifetimeErr error

	exited  chan struct{} // closed when the process has ended
	waitErr error         // valid after exited
	gone    bool          // the process has ended; guarded by slotMu

	stopOnce sync.Once
	stopErr  error
}

// Launch starts VICE with the monitor on a free 127.0.0.1 port, connects to
// it and returns once VICE answers a ping and has been let go (the
// emulation runs, the program autostarts). Only one session can exist:
// while one lives, Launch returns [ErrAlreadyRunning].
func Launch(ctx context.Context, cfg Config, prog Program) (*Session, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	ReapOrphans() // once; ends VICEs left by an IDE or test run that was killed
	prog, err := prog.resolve()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := reserve(cancel); err != nil {
		return nil, err
	}
	s, err := launch(ctx, cfg, prog)
	if err != nil {
		release(nil)
		return nil, err
	}
	release(s)
	return s, nil
}

func reserve(cancel context.CancelFunc) error {
	slotMu.Lock()
	defer slotMu.Unlock()
	if reserved || slot != nil {
		return ErrAlreadyRunning
	}
	reserved = true
	flight = &launchFlight{cancel: cancel, done: make(chan struct{})}
	return nil
}

func release(s *Session) {
	slotMu.Lock()
	defer slotMu.Unlock()
	reserved = false
	if s != nil && !s.gone {
		slot = s
	}
	if flight != nil {
		close(flight.done)
		flight = nil
	}
}

// vacate frees the slot of s. The process goroutine calls it before it closes
// exited, so a caller that has seen the session end (Stop returned, Exited is
// closed) can launch again at once. gone covers a process that ended before
// Launch had stored the session.
func (s *Session) vacate() {
	slotMu.Lock()
	defer slotMu.Unlock()
	s.gone = true
	if slot == s {
		slot = nil
	}
}

// Active returns the running session, or nil.
func Active() *Session {
	slotMu.Lock()
	defer slotMu.Unlock()
	return slot
}

// Shutdown stops the running session, if any. Call it when the IDE exits.
// A Launch still starting VICE is cancelled first and waited for (at most
// shutdownWait), so that no half-started emulator outlives the IDE.
func Shutdown() error {
	slotMu.Lock()
	f := flight
	slotMu.Unlock()
	if f != nil {
		f.cancel()
		t := time.NewTimer(shutdownWait)
		select {
		case <-f.done:
		case <-t.C:
		}
		t.Stop()
	}
	if s := Active(); s != nil {
		return s.Stop()
	}
	return nil
}

// maxLaunchAttempts bounds how often a launch is repeated on fresh ports
// when the monitor port turned out not to be VICE's.
const maxLaunchAttempts = 3

// pingTimeout bounds the first answer of a monitor that accepted the
// connection. A listener that is not VICE's (another process took the port,
// or another VICE that already has its client) never answers; a real VICE
// does within moments of listening.
var pingTimeout = 10 * time.Second

// pickPort returns a free loopback port (replaced in tests).
var pickPort = freePort

// errPortTaken marks a launch that failed because a monitor port was not
// VICE's: VICE could not bind it, or the other end of it is not VICE's
// monitor. Such a launch is repeated on other ports.
var errPortTaken = errors.New("monitor port is taken by another process")

// pickPorts returns the port of the binary monitor and, when asked for, a
// different one for the text monitor. The probe's port is free again once
// closed, so a second probe can return the same one; ask again until they
// differ.
func pickPorts(text bool) (port, textPort int, err error) {
	if port, err = pickPort(); err != nil {
		return 0, 0, fmt.Errorf("vice: no free port: %w", err)
	}
	if !text {
		return port, 0, nil
	}
	for i := 0; i < 8 && (textPort == 0 || textPort == port); i++ {
		if textPort, err = pickPort(); err != nil {
			return 0, 0, fmt.Errorf("vice: no free port: %w", err)
		}
	}
	if textPort == port {
		return 0, 0, errors.New("vice: no second free port")
	}
	return port, textPort, nil
}

// launch starts VICE. Between the moment a probe frees a port and the moment
// VICE binds it another process (another VICE starting at the same time,
// say) can take it. VICE then keeps running without a monitor, or the
// connection reaches the other process. launchOnce notices that and the
// launch is repeated on fresh ports, a few times.
func launch(ctx context.Context, cfg Config, prog Program) (*Session, error) {
	var last error
	for i := 0; i < maxLaunchAttempts; i++ {
		s, err := launchOnce(ctx, cfg, prog)
		if err == nil {
			return s, nil
		}
		if !errors.Is(err, errPortTaken) || ctx.Err() != nil {
			return nil, err
		}
		last = err
	}
	return nil, &StartError{
		Kind: StartPortTaken,
		Err:  fmt.Errorf("vice: the monitor port was taken by another process in each of %d attempts: %w", maxLaunchAttempts, last),
	}
}

func launchOnce(ctx context.Context, cfg Config, prog Program) (*Session, error) {
	port, textPort, err := pickPorts(cfg.TextMonitor)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	textAddr := ""
	if textPort > 0 {
		textAddr = net.JoinHostPort("127.0.0.1", strconv.Itoa(textPort))
	}

	// The monitor must be this VICE's: the port may have been taken by
	// another VICE, whose emulation we must not touch. VICE gets a unique
	// value for a resource nothing else uses and the first thing asked of
	// the monitor is that value (a read; nothing changes before it matches).
	nonce := newNonce()
	keysDir := ""
	if cfg.NoHostKeys {
		var err error
		if keysDir, cfg.noKeysFile, err = writeNoKeysMap(); err != nil {
			return nil, fmt.Errorf("vice: keymap: %w", err)
		}
	}
	// VICE writes some cartridges back when it ends: it gets copies.
	cfg, prog, cartDirs, err := cartCopies(cfg, prog)
	if err != nil {
		if keysDir != "" {
			os.RemoveAll(keysDir)
		}
		return nil, fmt.Errorf("vice: cartridge copy: %w", err)
	}
	cleanup := func() {
		if keysDir != "" {
			os.RemoveAll(keysDir)
		}
		for _, d := range cartDirs {
			os.RemoveAll(d)
		}
	}
	args := cfg.args(port, textPort, prog)
	if slices.Contains(cfg.ExtraArgs, identityOption) {
		nonce = "" // the caller set it: only ping
	} else {
		args = append([]string{identityOption, nonce}, args...)
	}
	dir, err := cfg.workDir()
	if err != nil {
		cleanup()
		return nil, err
	}
	out := &tail{}
	cmd := exec.Command(cfg.Exe, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	prepare(cmd)

	s := &Session{
		cmd:         cmd,
		addr:        addr,
		text:        textAddr,
		out:         out,
		stopTimeout: cfg.stopTimeout(),
		exited:      make(chan struct{}),
	}
	if keysDir != "" || len(cartDirs) > 0 {
		go func() { <-s.exited; cleanup() }()
	}

	// Start and wait from one goroutine pinned to its OS thread: on Linux
	// the parent-death signal belongs to the thread that forked.
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer close(s.exited)
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		s.lifetimeErr = bind(cmd)
		started <- nil
		s.waitErr = cmd.Wait()
		s.vacate() // before exited is closed
	}()
	if err := <-started; err != nil {
		return nil, &StartError{Kind: StartNotRun, Detail: detailText(err.Error()), Err: fmt.Errorf("vice: start %s: %w", cfg.Exe, err)}
	}

	dctx, cancel := context.WithTimeout(ctx, cfg.startTimeout())
	defer cancel()
	// The dial stops when VICE ends or says that it could not bind a port
	// (it then runs on without a monitor, and nothing would ever listen).
	abort := make(chan struct{})
	stop := make(chan struct{})
	defer close(stop)
	failed := out.BindFailed()
	go func() {
		select {
		case <-s.exited:
		case <-failed:
		case <-stop:
			return
		}
		close(abort)
	}()
	client, err := binmon.Dial(dctx, addr, binmon.DialOptions{Abort: abort})
	if err == nil {
		// A connection that the kernel accepted for a port VICE failed to
		// bind gets no answer: stop waiting when VICE ends or says so.
		pctx, pcancel := context.WithTimeout(dctx, pingTimeout)
		go func() {
			select {
			case <-abort:
				pcancel()
			case <-pctx.Done():
			}
		}()
		err = connect(pctx, client, nonce)
		pcancel()
		if err != nil {
			client.Close()
		}
	}
	if err == nil && out.SawBindFailure() {
		// The text monitor port (or the binary one, with another VICE
		// answering on it) was not bound by this VICE.
		client.Close()
		err = errors.New("VICE could not bind its monitor port")
	}
	if err != nil {
		// Whether VICE ended by itself is read before the kill below, so
		// PageZero's own kill after a timeout is not reported as a crash.
		selfEnded := s.ended()
		timedOut := ctx.Err() == nil && errors.Is(dctx.Err(), context.DeadlineExceeded)
		retry := ctx.Err() == nil && (out.SawBindFailure() || errors.Is(err, errForeignMonitor) || dctx.Err() == nil && !selfEnded)
		s.kill()
		err = s.explain(err, selfEnded, timedOut, cfg.startTimeout())
		if retry {
			return nil, fmt.Errorf("%w: %w", errPortTaken, err)
		}
		if ctx.Err() != nil {
			return nil, err // cancelled: the caller knows why
		}
		se := &StartError{Kind: StartOther, Err: err}
		switch {
		case selfEnded:
			se.Kind = StartExited
			se.Detail = detailText(lastLine(s.out.String()))
			if se.Detail == "" && s.waitErr != nil {
				se.Detail = detailText(s.waitErr.Error())
			}
		case timedOut:
			se.Kind, se.Timeout = StartTimeout, cfg.startTimeout()
		}
		return nil, se
	}
	s.client = client
	return s, nil
}

// ended reports whether the process has ended.
func (s *Session) ended() bool {
	select {
	case <-s.exited:
		return true
	default:
		return false
	}
}

// identityOption and identityResource carry the nonce a VICE is started
// with: the host a netplay client connects to (network.c in VICE 3.10). Its
// setter only stores the string; it is read only when the user connects to
// a netplay server from VICE's menu, which PageZero never does, so it names
// no file, opens no connection and does not change the emulation. Every
// emulator with a binary monitor has it (both need HAVE_NETWORK). It must
// not be a resource that names a file: AutostartPrgDiskImage, used before,
// is where autostart in VICE's PRG mode 2 writes its disk image, so a
// debugger autostart left a D64 named after the nonce in VICE's working
// directory.
const (
	identityOption   = "-netplayserver"
	identityResource = "NetworkServerName"
)

func newNonce() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		binary.LittleEndian.PutUint64(b[:], uint64(time.Now().UnixNano()))
	}
	return "pz-" + hex.EncodeToString(b[:])
}

// connect checks that the other end is the monitor of the VICE we started
// (it reads the nonce back; nothing is changed until then) and lets the
// emulation run: the monitor stops the CPU while it handles commands. An
// empty nonce only pings.
func connect(ctx context.Context, c *binmon.Client, nonce string) error {
	if nonce == "" {
		if err := c.Ping(ctx); err != nil {
			return err
		}
		return c.Resume(ctx)
	}
	got, err := c.ResourceString(ctx, identityResource)
	if err != nil {
		return err
	}
	if got != nonce {
		return errForeignMonitor
	}
	return c.Resume(ctx)
}

// errForeignMonitor: something answers on the monitor port that is not the
// VICE this launch started.
var errForeignMonitor = errors.New("the monitor on the port belongs to another emulator")

// explain adds how VICE ended and what it printed to a start-up failure.
// selfEnded says VICE ended before PageZero killed it; timedOut that the
// start timeout ran out, after which PageZero stopped it.
func (s *Session) explain(err error, selfEnded, timedOut bool, timeout time.Duration) error {
	switch {
	case selfEnded:
		err = fmt.Errorf("%w (emulator exited: %v)", err, s.waitErr)
	case timedOut:
		err = fmt.Errorf("%w (no answer within %v; PageZero stopped the emulator)", err, timeout)
	}
	if o := s.out.String(); o != "" {
		return fmt.Errorf("vice: starting the emulator: %w\nemulator output:\n%s", err, o)
	}
	return fmt.Errorf("vice: starting the emulator: %w", err)
}

// lostGrace is how long Stop waits, with the monitor gone, for VICE to end
// by itself before it kills it.
var lostGrace = 300 * time.Millisecond

// Client is the monitor connection. Events and the debugger commands are
// reached through it.
func (s *Session) Client() *binmon.Client { return s.client }

// Addr is the monitor address, 127.0.0.1:port.
func (s *Session) Addr() string { return s.addr }

// TextAddr is the text monitor address, 127.0.0.1:port, or "" when the
// session was started without [Config.TextMonitor].
func (s *Session) TextAddr() string { return s.text }

// PID of the emulator process.
func (s *Session) PID() int { return s.cmd.Process.Pid }

// Exited is closed when the emulator process has ended.
func (s *Session) Exited() <-chan struct{} { return s.exited }

// Lost is closed when the monitor connection has ended: VICE quit, Stop
// closed it, or it broke while VICE runs on (a protocol error, a reset
// connection). In the last case nothing can reach VICE any more.
func (s *Session) Lost() <-chan struct{} { return s.client.Done() }

// monitorLost reports whether the monitor connection has ended.
func (s *Session) monitorLost() bool {
	select {
	case <-s.client.Done():
		return true
	default:
		return false
	}
}

// ExitErr is how the process ended; valid after [Session.Exited] is closed.
// Nil means a clean exit.
func (s *Session) ExitErr() error { return s.waitErr }

// Output is the last few KiB VICE wrote to stdout and stderr.
func (s *Session) Output() string { return s.out.String() }

// LifetimeErr is non-nil when the emulator could not be tied to the IDE's
// lifetime (Windows job object refused). The session still works.
func (s *Session) LifetimeErr() error { return s.lifetimeErr }

func (s *Session) kill() {
	_ = s.cmd.Process.Kill()
	t := time.NewTimer(killWait)
	defer t.Stop()
	select {
	case <-s.exited:
	case <-t.C:
	}
}

// Stop ends the session: it asks VICE to quit over the monitor and, if the
// process is still there after the configured StopTimeout, kills it (and
// returns [ErrKilled]). When the monitor connection is already gone, the
// quit cannot be sent: VICE is killed at once (also [ErrKilled]). It is
// safe to call more than once and from several goroutines; every call
// returns the first result.
func (s *Session) Stop() error {
	s.stopOnce.Do(func() {
		select {
		case <-s.exited:
		default:
			if s.monitorLost() {
				// VICE may be quitting by itself (its monitor closes
				// first); give it a moment before the kill.
				t := time.NewTimer(lostGrace)
				select {
				case <-s.exited:
				case <-t.C:
					s.kill()
					s.stopErr = ErrKilled
				}
				t.Stop()
				break
			}
			ctx, cancel := context.WithTimeout(context.Background(), s.stopTimeout)
			defer cancel()
			_ = s.client.Quit(ctx) // an error here is caught by the wait below
			select {
			case <-s.exited:
			case <-ctx.Done():
				s.kill()
				s.stopErr = ErrKilled
			}
		}
		_ = s.client.Close()
	})
	return s.stopErr
}
