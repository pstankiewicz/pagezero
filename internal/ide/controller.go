package ide

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/debugger"
	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
	"pagezero/internal/lang/basic"
	"pagezero/internal/machine"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/secret"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/ultimate"
	"pagezero/internal/vice"
	"pagezero/internal/vice/basicload"
	"pagezero/internal/vice/binmon"
	"pagezero/internal/x16emu"
	"pagezero/internal/xmega65"
)

// ErrBusy is returned by Start while a build or launch is still running: the
// IDE builds one thing at a time.
var ErrBusy = errors.New("ide: a build is already running")

// Session is a running emulator; *vice.Session implements it.
type Session interface {
	Stop() error
	Exited() <-chan struct{}
	ExitErr() error
	Output() string
}

// Deps is what the Controller needs from the outside world. DefaultDeps gives
// the real ones; tests replace them.
type Deps struct {
	LoadSettings func() (settings.Settings, error)
	SettingsPath func() (string, error)
	Build        func(ctx context.Context, p *project.Project, target string, o build.Options) (*build.Result, error)
	Launch       func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error)
	// Attach starts a debugger session on a launched emulator.
	Attach func(ctx context.Context, s Session, opt debugger.Options) (DebugSession, error)
	// Shutdown stops the emulators of the whole process (vice.Shutdown,
	// x16emu.Shutdown and xmega65.Shutdown).
	Shutdown func() error
	// LaunchX16 starts x16emu for a Commander X16 project. Nil means
	// x16emu.Launch.
	LaunchX16 func(cfg x16emu.Config) (Session, error)
	// LaunchMEGA65 starts xmega65 for a MEGA65 project. Nil means
	// xmega65.Launch.
	LaunchMEGA65 func(cfg xmega65.Config) (Session, error)
	// AttachMEGA65 connects the debugger to a launched xmega65's monitor.
	// Nil means the real monitor through the transport.
	AttachMEGA65 func(ctx context.Context, s Session, t xmega65.Transport, opt xmega65.Options) (DebugSession, error)
	// OnboardingPoll is how often a MEGA65 debug run looks for Xemu's
	// onboarding utility; 0 means once a second. Tests shorten it.
	OnboardingPoll time.Duration
	// GOOS is the operating system the MEGA65 debugger's transport and
	// warning are chosen for; empty means runtime.GOOS. Tests force it.
	GOOS string
	// IsOpenROMs says whether a MEGA65 ROM file is the free Open-ROMs
	// image, which runs C64-mode programs only. Nil means
	// xmega65.IsOpenROMs; tests replace it.
	IsOpenROMs func(path string) bool
	// MEGA65Profile is the Xemu settings folder of PageZero's own that
	// runs with Xemu's built-in Open-ROMs use instead of the user's. Nil means
	// xmega65.DefaultProfile.
	MEGA65Profile func() (string, error)
	Compilers     map[project.Language]build.Compiler
	// UltimateRun sends a file to an Ultimate; UltimateVersion checks the
	// connection. Nil means the real client.
	UltimateRun     func(ctx context.Context, cfg ultimate.Config, name string, data []byte) (ultimate.Kind, error)
	UltimateVersion func(ctx context.Context, cfg ultimate.Config) (string, error)
	// UltimateCheck resets the machine and runs a tiny program on it.
	UltimateCheck func(ctx context.Context, cfg ultimate.Config) (string, error)
	// Hardware holds the calls to a TeensyROM, a card folder and OpenCBM; nil
	// fields mean the real ones (see hardware.go).
	Hardware HardwareDeps
	// Secrets is the credential store of the Ultimate password. Nil means
	// none: the password stays where the settings file has it. DefaultDeps
	// sets the system store.
	Secrets secret.Store
	// WaitLoader waits until the loader PRG that VICE autostarted (the disk
	// version of a BASIC extension) has finished and the BASIC prompt is up.
	WaitLoader func(ctx context.Context, s Session, loader string) error
	// RunLoaded puts the BASIC program into the machine that a loader has
	// prepared and runs it, without a reset.
	RunLoaded func(ctx context.Context, s Session, prg string) error
	// WatchBasic watches a plain run of a BASIC program for its run time
	// errors; StartProgram then starts the program (autostart through the
	// monitor). Without WatchBasic a BASIC program starts from VICE's
	// command line and nothing is watched.
	WatchBasic   func(ctx context.Context, s Session, opt debugger.BasicWatchOptions) (BasicWatcher, error)
	StartProgram func(ctx context.Context, s Session, path string) error
	// StartPreloaded starts the program like StartProgram, with memory blocks
	// put into RAM after the reset and before RUN (nil: through the binary
	// monitor, see startPreloaded).
	StartPreloaded func(ctx context.Context, s Session, path string, blocks []preload.Block) error
	// SysIO gives the memory and keyboard of a launched emulator, to start a
	// machine code program that has no BASIC SYS line (see sysstart.go). Nil
	// means such a program is not started for the user.
	SysIO func(s Session) (SysIO, error)
	// StartEntry autostarts a disk image through the monitor with the file
	// number VICE counts from 1 (Job.ProgramEntry).
	StartEntry func(ctx context.Context, s Session, path string, entry uint16) error
	// WatchMachine does the same for an assembler or C program (run time
	// errors of the CPU); StartProgram starts it.
	WatchMachine func(ctx context.Context, s Session, opt debugger.MachineWatchOptions) (MachineWatcher, error)
	// TypeGuest waits until the interpreter of a language that runs inside the
	// emulator shows its banner (ready, lower case) and types keys into it;
	// timeout bounds the wait (0: guestReadyWait).
	TypeGuest func(ctx context.Context, s Session, ready, keys string, timeout time.Duration) error
	// TypeAttach is TypeGuest for a boot attach: it must type nothing and
	// fail when ready does not show. Nil uses TypeGuest.
	TypeAttach func(ctx context.Context, s Session, ready, keys string, timeout time.Duration) error
	// SetWarp turns the warp mode of a running emulator on or off;
	// WaitSettled waits until the screen stops changing (the program
	// has been read), at most max.
	SetWarp func(ctx context.Context, s Session, on bool) error
	// SetDrive8 switches drive 8 of a running emulator off or back on (the
	// MCP tool drive); see vice.SetDrive8 for the errors.
	SetDrive8 func(ctx context.Context, s Session, off bool) error
	// Volume and SetVolume read and set the sound volume of a running
	// emulator (the fast boot of a guest language is silent).
	Volume      func(ctx context.Context, s Session) (int, error)
	SetVolume   func(ctx context.Context, s Session, v int) error
	WaitSettled func(ctx context.Context, s Session, max time.Duration) error
	// ResetMachine soft-resets a running emulator (Restart Program).
	ResetMachine func(ctx context.Context, s Session) error
	// SetSound turns the sound of a running emulator on or off.
	SetSound func(ctx context.Context, s Session, on bool) error
	// Resume lets a running emulator go on after a monitor command (a
	// resource read or write stops the CPU until then).
	Resume func(ctx context.Context, s Session) error
	// ReadWindow reads the position and size of the emulator window;
	// LoadWindow and SaveWindow keep them between runs, per machine ID.
	// Without ReadWindow the window is not remembered.
	ReadWindow func(ctx context.Context, s Session) (vice.Geometry, error)
	LoadWindow func(machine string) vice.Geometry
	SaveWindow func(machine string, g vice.Geometry)
}

// BasicWatcher is a running watch of a BASIC program (*debugger.BasicWatch).
type BasicWatcher interface{ Close() }

// DefaultDeps returns the real settings, build, compilers and VICE.
func DefaultDeps() Deps {
	uc := DefaultUserConfig()
	return Deps{
		ResetMachine: resetMachine,
		SetSound:     setSound,
		SetWarp:      setWarp,
		SetDrive8:    setDrive8,
		Volume:       volumeOf,
		SetVolume:    setVolume,
		WaitSettled:  waitSettled,
		Resume:       resumeMachine,
		ReadWindow:   readWindow,
		LoadWindow:   func(m string) vice.Geometry { return LoadWindow(uc.WindowPath(), m) },
		SaveWindow:   func(m string, g vice.Geometry) { _ = SaveWindow(uc.WindowPath(), m, g) },
		LoadSettings: func() (settings.Settings, error) {
			s, _, err := settings.LoadDefault()
			return s, err
		},
		SettingsPath: settings.Path,
		Secrets:      secret.Default(),
		Build:        build.Build,
		Launch: func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
			s, err := vice.Launch(ctx, cfg, prog)
			if err != nil {
				return nil, err
			}
			return s, nil
		},
		Attach:       attachVICE,
		Shutdown:     shutdownAll(vice.Shutdown),
		Compilers:    builtin.Compilers(),
		WaitLoader:   waitLoader,
		RunLoaded:    runLoaded,
		WatchBasic:   watchBasic,
		WatchMachine: watchMachine,
		StartProgram: startProgram,
		SysIO:        monitorSysIOOf,
		StartEntry:   startEntry,
		TypeGuest:    typeGuest,
		TypeAttach:   typeAttach,
	}
}

// guestReadyWait bounds the wait for the interpreter's banner; after it the
// keys are typed anyway.
const guestReadyWait = 15 * time.Second

// guestSettleMax bounds the wait for the program of a guest language to be
// read before the start line is typed.
const guestSettleMax = 90 * time.Second

func typeGuest(ctx context.Context, s Session, ready, keys string, timeout time.Duration) error {
	t, ok := s.(interface {
		TypeWhenReady(ctx context.Context, ready, keys string, timeout time.Duration) (bool, error)
	})
	if !ok {
		return errors.New("ide: the emulator session cannot type")
	}
	if timeout <= 0 {
		timeout = guestReadyWait
	}
	_, err := t.TypeWhenReady(ctx, ready, keys, timeout)
	return err
}

// typeAttach is typeGuest for a boot attach: it types nothing and returns a
// keyed error when the prompt did not show within timeout.
func typeAttach(ctx context.Context, s Session, ready, keys string, timeout time.Duration) error {
	t, ok := s.(interface {
		TypeIfReady(ctx context.Context, ready, keys string, timeout time.Duration) (bool, error)
	})
	if !ok {
		return errors.New("ide: the emulator session cannot type")
	}
	seen, err := t.TypeIfReady(ctx, ready, keys, timeout)
	if err == nil && !seen {
		return preload.Err("attach_not_ready", "the BASIC prompt (READY.) did not show within %s; nothing was typed", timeout.String())
	}
	return err
}

func watchBasic(ctx context.Context, s Session, opt debugger.BasicWatchOptions) (BasicWatcher, error) {
	c, err := monitorOf(s)
	if err != nil {
		return nil, err
	}
	return debugger.WatchBasic(ctx, c, opt)
}

func watchMachine(ctx context.Context, s Session, opt debugger.MachineWatchOptions) (MachineWatcher, error) {
	c, err := monitorOf(s)
	if err != nil {
		return nil, err
	}
	return debugger.WatchMachine(ctx, c, opt)
}

func startProgram(ctx context.Context, s Session, path string) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return c.Autostart(cctx, path, true)
}

func startEntry(ctx context.Context, s Session, path string, entry uint16) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return c.AutostartEntry(cctx, path, true, entry)
}

// loaderWait bounds the wait for a loader to finish.
const loaderWait = 90 * time.Second

func monitorOf(s Session) (*binmon.Client, error) {
	m, ok := s.(interface{ Client() *binmon.Client })
	if !ok {
		return nil, errors.New("ide: the emulator session has no monitor connection")
	}
	return m.Client(), nil
}

func waitLoader(ctx context.Context, s Session, loader string) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	prg, err := basicload.ReadLoader(loader)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, loaderWait)
	defer cancel()
	return basicload.WaitLoader(wctx, c, prg)
}

func runLoaded(ctx context.Context, s Session, path string) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	prg, err := fsutil.ReadRegular(path)
	if err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := basicload.Inject(cctx, c, prg); err != nil {
		return err
	}
	return c.Resume(cctx)
}

// attachVICE attaches the debugger to the monitor of a *vice.Session.
func attachVICE(ctx context.Context, s Session, opt debugger.Options) (DebugSession, error) {
	m, ok := s.(interface{ Client() *binmon.Client })
	if !ok {
		return nil, errors.New("ide: the emulator session has no monitor connection")
	}
	if t, ok := s.(interface{ TextAddr() string }); ok && t.TextAddr() != "" && opt.History == nil {
		// Without the text monitor there is no history; the panel says so.
		// One connection serves both: closing it would let VICE run the CPU.
		if tm, err := debugger.NewTextMonitor(t.TextAddr()); err == nil {
			opt.History = tm
			if opt.Text == nil {
				opt.Text = tm
			}
			if opt.Clock == nil {
				opt.Clock = tm
			}
			if opt.Drive == nil {
				opt.Drive = tm // drive debugging reads and steps through it
			}
		}
	}
	d, err := debugger.Attach(ctx, m.Client(), opt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// Job is one build, optionally followed by running the result.
type Job struct {
	Project *project.Project
	Target  string
	Run     bool // start the PRG in VICE after a successful build
	// Debug builds with the debug profile and runs the PRG under the
	// debugger (breakpoints applied before it starts). It implies Run.
	Debug bool
	// Trusted says that the user trusts the project folder; a KickAssembler
	// build is refused without it (build.ErrNeedsTrust).
	Trusted bool
	// Ultimate sends the built file to the Ultimate set in the user settings
	// instead of starting VICE. It cannot be combined with Debug.
	Ultimate bool
	// Hardware sends the built file to real hardware other than an Ultimate
	// (see hardware.go); HWFolder is the card folder of HWSDCard.
	Hardware HWKind
	HWFolder string
	// Rebuild builds the target again even when its inputs did not change
	// (the incremental build cache is ignored, then refreshed).
	Rebuild bool
	// RebuildAll builds every target of the project again, not only Target
	// (it implies Rebuild).
	RebuildAll bool
	// Restart runs the program of the running emulator again without a
	// build: a soft reset and an autostart through the monitor. It is
	// started by Restart; Project and Target come from the running job.
	Restart bool
	// SoundDevice overrides the VICE sound device of the settings for this
	// start: "dummy" opens no audio device. Empty uses the setting. It is
	// part of the options a reused emulator must have been started with.
	SoundDevice string
	// NoHostKeys starts the emulator without the host keyboard (a run that a
	// tool started: keys meant for another program must not reach the
	// program). False keeps the keyboard. It is part of the options a reused
	// emulator must have been started with.
	NoHostKeys bool
	// Video overrides the video standard of the settings ("pal" or "ntsc")
	// for this start. Empty uses the setting. It is part of the options a
	// reused emulator must have been started with (it is in the VICE config).
	Video string
	// VICIIModel overrides the VIC-II model of the settings for this start
	// (a vice.VICIIModels value). Empty uses the setting. It is part of the
	// options a reused emulator must have been started with.
	VICIIModel string
	// Profile overrides the build profile ("debug" or "release"), also for
	// a Debug job (which uses the debug profile otherwise). Empty keeps the
	// default.
	Profile string
	// Defines are numeric defines for the build of the job's own target
	// (see build.Options.Defines); not for the other targets of a Rebuild All.
	Defines map[string]int64
	// Program runs a finished PRG file (an absolute path) in the emulator
	// instead of building: Target is not built, nothing is debugged. Used for
	// the program a graphics editor exports.
	Program string
	// ProgramEntry, with Program a disk image, makes VICE autostart that
	// file of the image instead of the first one, so the program can load
	// the others. It is the number VICE counts from 1 (the autostart
	// message of the binary monitor takes the file number, and 0 and 1 both
	// mean the first file); 0 starts the first file.
	ProgramEntry uint16
	// MEGA65Network says the user accepted, for this debug start, that the
	// MEGA65 debugger's port is reachable from the network: on Windows
	// Xemu binds its monitor on every interface (an exception to the
	// 127.0.0.1 rule the owner approved, with a warning at every start).
	// A MEGA65 debug job on Windows without it is refused.
	MEGA65Network bool
	// Builtin, with Debug, debugs the program on the built-in emulator's
	// machine instead of VICE (see builtinrun.go); the UI gives the attach.
	Builtin BuiltinAttach
	// BuiltinFallback, with Builtin, debugs in VICE what the built-in
	// machine cannot (BASIC, extensions, disk images) instead of refusing:
	// Debug follows the run target "builtin" only where it can.
	BuiltinFallback bool
	// Preload lists what is put into RAM after the machine's reset and
	// before the program starts, besides the targets the run target's own
	// `preload` key names (see PreloadSpecs). Needs Run.
	Preload []PreloadSpec
	// Attach, with Run, attaches the target's disk image to unit 8 and boots
	// the machine to the BASIC prompt without autostarting anything (as
	// `x64sc -8 image`). TypeAfterBoot, PETSCII key codes, is typed once the
	// prompt shows. VICE on the C64 only, no debugger; the target's output
	// has to be a disk image.
	Attach        bool
	TypeAfterBoot string
	// Disk8 and Drive8 ask for drive 8 beside the program (see DriveSpec):
	// a disk image attached, or the drive off. Either replaces the disk8
	// and drive8 keys of the target. Part of the options a reused emulator
	// must have been started with. VICE only.
	Disk8  string
	Drive8 string
}

// Kind says what the last thing that happened was. The UI turns it into a
// translated message; this package has no user-visible text of its own.
type Kind int

const (
	KindNone             Kind = iota
	KindBuilding              // Status.Target is being built
	KindBuilt                 // build succeeded, Status.Result
	KindBuildFailed           // build ran and has errors, Status.Result
	KindCancelled             // a build or launch was cancelled
	KindError                 // the build could not be attempted, Status.Err
	KindLaunching             // starting VICE
	KindRunning               // VICE is running the program
	KindStopped               // the user stopped VICE
	KindExited                // VICE ended by itself, cleanly
	KindCrashed               // VICE failed to start or ended abnormally
	KindNoVice                // the emulator program is not set
	KindSending               // sending the build to the Ultimate
	KindSent                  // the Ultimate has the program (Status.Sent says what it was)
	KindUltimateFailed        // sending failed, Status.Err
	KindNoUltimate            // ultimate.host is not set
	KindTesting               // checking the connection to the Ultimate
	KindTestOK                // the Ultimate answered, Status.Version
	KindChecking              // resetting the Ultimate and running a test program
	KindCheckOK               // the test program ran on the Ultimate, Status.Version
	KindNotC64                // the program is BASIC 3.5 or 7.0 (Status.DialectName) of another machine (Status.DialectMachine) than the project's (Status.MachineName)
	KindNoDialect             // the program needs a BASIC extension (Simons' BASIC, TSB) whose image is not set or not usable
	KindBadSIDChips           // the SID chips of the project cannot be given to VICE, Status.Err is a *music.ChipError
	KindReloaded              // Apply Changes wrote the changes into the running program, Status.Reload
	KindReloadFailed          // Apply Changes failed, Status.Err
	KindSnapshotSaved         // a VICE snapshot was saved, Status.Snapshot
	KindSnapshotRestored      // a VICE snapshot was restored, Status.Snapshot
	KindSnapshotFailed        // saving or restoring a snapshot failed, Status.Err
	KindC64Only               // the project is for another machine and asked for what only a C64 does (Status.C64Only, MachineName)
	KindHardware              // something with real hardware happened, Status.HW says what
	KindReloadRefused         // Apply Changes found the change unsafe and wrote nothing (the program runs on), Status.Reload.Reason says why
)

// What a KindC64Only status refused (Status.C64Only).
const (
	C64OnlyOpenROMs   = "openroms"    // a BASIC 65 or $2001 program with the Open-ROMs image, which runs C64 mode only
	C64OnlyDialect    = "dialect"     // a BASIC extension (Status.DialectName)
	C64OnlyBasicDebug = "basic-debug" // debugging a BASIC program
	C64OnlyUltimate   = "ultimate"    // sending to an Ultimate
	C64OnlyHardware   = "hardware"    // sending to a TeensyROM or writing a 1541 disk
	C64OnlyNotPRG     = "not-prg"     // running a disk image or cartridge in x16emu or xmega65, which take a PRG
	C64OnlyComma      = "comma"       // running in x16emu a program whose path has a comma, which -prg reads as a load address
	C64OnlyMEGA65Net  = "mega65-net"  // debugging in xmega65 on Windows without the user's consent to its network port
)

// isMachineDialect reports whether id is the BASIC of another machine
// (BASIC 3.5, 7.0), which nothing runs.
func isMachineDialect(id string) bool {
	d, ok := basic.DialectByID(id)
	return ok && d.IsMachine()
}

// dialectName is the display name of a BASIC dialect ID.
func dialectName(id string) string {
	if d, ok := basic.DialectByID(id); ok {
		return d.Name
	}
	return id
}

// Status is a snapshot of the controller. Seq grows with every change, so the
// UI redraws and refreshes the Problems panel only when it moved.
type Status struct {
	Seq  uint64
	Kind Kind

	Busy    bool // a build or launch is in progress
	Running bool // VICE is running

	Target string
	Result *build.Result // last finished build; nil before the first
	Err    error         // for KindError and KindCrashed

	// Diagnostics is the whole problem set: from the last build, plus the
	// emulator's output after a crash. DiagSeq grows when it was replaced.
	Diagnostics []toolchain.Diagnostic
	DiagSeq     uint64

	Errors, Warnings int // counts in Diagnostics

	// Debug is the state of the debug session; Debug.Active is false when
	// there is none.
	Debug DebugStatus

	// For KindNoVice: the settings key ("vice.c64") and the settings file.
	SettingsKey, SettingsPath string

	// For KindHardware: what happened (see hardware.go).
	HW HWStatus

	// For KindSent: what was sent. For KindTestOK: the API version.
	Sent    ultimate.Kind
	Version string
	// For the Ultimate kinds: where the password is kept (see
	// settings.ResolveUltimatePassword), and whether the credential store
	// failed.
	Password     settings.PasswordState
	PasswordWarn bool

	// For KindNoDialect: the dialect's name, and the reason when the image
	// is set but unusable ("" when it is not set). SettingsKey and
	// SettingsPath say where to set it ("dialects.simons").
	DialectName, DialectWhy string

	// For KindC64Only: what was refused (C64OnlyDialect, ...) and the short
	// name of the project's machine ("VIC-20").
	C64Only, MachineName string
	// For KindNotC64: the short name of the machine whose BASIC the program
	// is ("C128"); MachineName is the project's.
	DialectMachine string

	// For KindReloaded and KindReloadRefused: what Apply Changes did, or why
	// it did not.
	Reload ReloadInfo
	// For KindSnapshotSaved and KindSnapshotRestored: the name of the
	// snapshot.
	Snapshot string
	// Runtime are the stops of the BASIC program of the last plain run
	// (run time errors, BREAK, END), oldest first, at most maxRuntime;
	// RuntimeSeq grows with each.
	Runtime    []RuntimeEvent
	RuntimeSeq uint64
	// SysStart is the address a machine code program without a BASIC SYS line
	// was started at (by typing SYS), when SysStarted. NoStart is set when
	// such a program was not started and the user has to do it.
	SysStart   uint16
	SysStarted bool
	NoStart    bool
	// SysUnder is set with NoStart when the program loads where SYS cannot
	// start it (zero page, stack, ROM, I/O); SysStart is that address.
	// SysWaiting is set while PageZero waits for the program to load.
	SysUnder   bool
	SysWaiting bool
	// ReleaseFailed is set while a run starts a fresh emulator because the
	// old one's watch would not let go of it.
	ReleaseFailed bool

	// X16 is set when the last run went to x16emu (a Commander X16
	// project) rather than VICE: KindLaunching, KindRunning, KindExited,
	// KindCrashed and KindNoVice then speak of x16emu. X16Debug is set when
	// that run started x16emu's own debugger, stopped at X16DebugAt when
	// X16HasAt.
	X16, X16Debug, X16HasAt bool
	X16DebugAt              uint16
	// MEGA65 is set when the last run went to xmega65 (a MEGA65 project):
	// KindLaunching, KindRunning, KindExited, KindCrashed and KindNoVice
	// then speak of xmega65, KindNoDialect of the MEGA65 ROM, and
	// KindC64Only of what xmega65 does not do.
	MEGA65 bool
	// Builtin is set when the last debug run went to the built-in
	// emulator: KindLaunching and KindRunning then speak of it.
	Builtin bool
	// BuiltinWhy is set when a Debug that follows the run target went to
	// VICE because the built-in emulator cannot debug the program: one of the
	// ErrBuiltin errors.
	BuiltinWhy error
	// MEGA65Onboarding is set while a MEGA65 debug run waits in the
	// MEGA65's onboarding utility (a fresh Xemu setup): the program does
	// not start until the user finishes it in Xemu's window once.
	MEGA65Onboarding bool
}

// live is the running emulator and who ended it.
type live struct {
	sess  Session
	watch BasicWatcher // nil unless a BASIC program is watched
	dbg   *Debug       // nil unless debugging
	byUs  atomic.Bool  // we are stopping it on purpose
	lost  atomic.Bool  // its monitor connection broke and we closed it

	// What was started, for Apply Changes and snapshots; the fields below are
	// guarded by the controller's mutex.
	job    Job
	res    *build.Result
	img    *prgImage    // the program in memory; nil when it cannot be reloaded into
	why    ReloadReason // then why
	inject bool         // the program is injected after a loader (Restart under the debugger)
	// preload is what the run put into RAM before the program started; a
	// restart under the debugger puts it there again.
	preload []preload.Block
	// stamp fingerprints the build output the emulator was started (or last
	// patched) with, taken then; a later Build rewrites the file but does
	// not change what the emulator runs.
	stamp string

	// sig says how the emulator was started (see launchSig); a run reuses
	// the emulator only when its own signature is the same. machine is the
	// machine ID of the remembered window, empty when it is not tracked.
	sig     string
	machine string
	// drive8Off is set when drive 8 was switched off in this emulator (the
	// MCP tool drive): a run does not reuse it, it would start without
	// drive 8. Guarded by the controller's mutex.
	drive8Off bool
	lastWin   vice.Geometry // guarded by winMu
	winMu     sync.Mutex
}

func (l *live) closeWatch() {
	if l.watch != nil {
		l.watch.Close()
	}
}

// Controller runs builds and the emulator in the background, one at a time,
// and publishes what happens as Status snapshots.
type Controller struct {
	// plainNoted is set once the "password is in the settings file" note
	// has been shown.
	plainNoted atomic.Bool
	deps       Deps
	wake       func()

	mu      sync.Mutex
	stopGen uint64 // grows with every Stop and every launch; a late Stopped checks it
	runGen  uint64 // grows with every watched BASIC run (basicrun.go)
	// faultGen is the runGen of the last machine code run whose watch
	// reported an error (machinerun.go): its emulator is not reused.
	faultGen uint64
	st       Status
	busy     bool
	cancel   context.CancelFunc
	sess     *live
	// lastOut is the VICE session whose output EmulatorOutput gives: the
	// last one launched, kept after it ended so its error text can be read.
	lastOut Session
	// lastLive is the live emulator lastOut belongs to (nil after a run that
	// launched none), kept to tell how it ended (EmulatorEnd).
	lastLive *live
	shut     bool
	// ending is the emulator a Stop is still ending in the background; a
	// run waits for it before it launches (audit 52, A52-P4).
	ending Session
	// idle is closed when the job in progress finishes. Shutdown creates it
	// when it has to wait for that job (audit 52, A52-P1).
	idle chan struct{}

	// mon is held by every job that talks to a plain run's emulator through
	// the binary monitor and then lets the CPU run (Resume): live memory
	// writes and reads, the window tracking, sound, snapshots, program
	// starts, the run watches' stops and the hold of Apply Changes. Any
	// monitor command stops the CPU, so without it one job's Resume could
	// land inside another's hold. A debug session holds the CPU through its
	// own session instead. Lock order: mon before mu.
	mon sync.Mutex

	// The queue of memory writes (see WriteMemory).
	wmu  sync.Mutex
	wq   memQueue
	wrun bool
	werr error

	// Breakpoints are the breakpoints of the project session. They outlive
	// debug sessions; the UI edits them and calls SyncBreakpoints.
	Breakpoints Breakpoints
	// Bookmarks are the bookmarks of the window; the UI goroutine alone uses
	// them.
	Bookmarks Bookmarks
	// Watches are the watch expressions of the project session; DataMarks
	// the ranges the user marked as data, code or text in the disassembly.
	Watches   Watches
	DataMarks DataMarks
}

// NewController returns a Controller. wake is called (from any goroutine)
// whenever the status changed; the UI uses it to ask for a new frame. It may
// be nil.
func NewController(deps Deps, wake func()) *Controller {
	if wake == nil {
		wake = func() {}
	}
	return &Controller{deps: deps, wake: wake}
}

// Status returns the current snapshot.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st
}

// Start begins a job in a goroutine. It returns ErrBusy while another job is
// still building or launching.
func (c *Controller) Start(job Job) error {
	if job.Project == nil {
		return errors.New("ide: no project")
	}
	c.Breakpoints.SetProject(job.Project)
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	c.busy = true
	c.stopGen++ // a Stop still ending its emulator must not publish over this run
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.mu.Unlock()
	c.publish(func(st *Status) { st.Kind = KindBuilding; st.Target = job.Target }, false)
	go c.goRun(ctx, cancel, job)
	return nil
}

// Stop cancels a build or launch in progress and stops the running emulator.
// It reports whether there was anything to stop. Stopping VICE can take a
// moment, so it happens in the background and ends with KindStopped.
func (c *Controller) Stop() bool {
	c.mu.Lock()
	cancel, l := c.cancel, c.sess
	c.sess = nil
	if l != nil {
		l.byUs.Store(true)
	}
	c.stopGen++
	gen := c.stopGen
	if l != nil {
		c.ending = l.sess
	}
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if l != nil {
		go func() {
			defer recoverQuietly()
			if l.dbg != nil {
				l.dbg.Close()
			}
			c.captureWindow(l)
			l.closeWatch()
			_ = l.sess.Stop()
			// Only when nothing newer started while the emulator was ending.
			c.mu.Lock()
			if c.ending == l.sess {
				c.ending = nil
			}
			current := c.stopGen == gen && c.sess == nil
			c.mu.Unlock()
			if current {
				c.publish(func(st *Status) {
					if c.stopGen == gen {
						st.Kind = KindStopped
						st.Debug = DebugStatus{}
					}
				}, false)
			}
		}()
	}
	return cancel != nil || l != nil
}

// shutdownJobWait bounds how long Shutdown waits for the cancelled job in
// progress to finish: a launch being cancelled kills its half-started
// emulator and waits for it (up to 5 s in package vice).
var shutdownJobWait = 8 * time.Second

// Shutdown ends everything before the IDE exits: it cancels the job in
// progress, waits for it (at most shutdownJobWait, so that an emulator it
// was starting is gone) and stops the emulator, waiting for it. Nothing can
// start after.
func (c *Controller) Shutdown() {
	c.mu.Lock()
	c.shut = true
	cancel, l := c.cancel, c.sess
	c.sess = nil
	if l != nil {
		l.byUs.Store(true)
	}
	var idle chan struct{}
	if c.busy {
		if c.idle == nil {
			c.idle = make(chan struct{})
		}
		idle = c.idle
	}
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if idle != nil {
		t := time.NewTimer(shutdownJobWait)
		select {
		case <-idle:
		case <-t.C:
		}
		t.Stop()
	}
	if l != nil {
		if l.dbg != nil {
			l.dbg.Close()
		}
		c.captureWindow(l)
		l.closeWatch()
		_ = l.sess.Stop()
	}
	if c.deps.Shutdown != nil {
		_ = c.deps.Shutdown()
	}
}

func recoverQuietly() { _ = recover() }

// publish changes the status under the lock and wakes the UI. With done it
// also marks the job as finished.
func (c *Controller) publish(f func(*Status), done bool) {
	c.mu.Lock()
	if f != nil {
		f(&c.st)
		c.st.Seq++
	}
	if done {
		c.busy = false
		c.cancel = nil
		if c.idle != nil {
			close(c.idle)
			c.idle = nil
		}
	}
	c.st.Busy = c.busy
	c.st.Running = c.sess != nil
	c.mu.Unlock()
	c.wake()
}

func (c *Controller) goRun(ctx context.Context, cancel context.CancelFunc, job Job) {
	c.goDo(cancel, func() func(*Status) { return c.run(ctx, job) })
}

// goDo runs a job, which returns the last status change, and finishes it.
func (c *Controller) goDo(cancel context.CancelFunc, f func() func(*Status)) {
	var final func(*Status)
	func() {
		defer func() {
			if r := recover(); r != nil {
				final = func(st *Status) { st.Kind = KindError; st.Err = fmt.Errorf("internal error: %v", r) }
			}
		}()
		final = f()
	}()
	cancel()
	c.publish(final, true)
}

// run does the job and returns the last status change (nil: the status is
// already final).
func (c *Controller) run(ctx context.Context, job Job) func(*Status) {
	fail := func(err error) func(*Status) {
		return func(st *Status) { st.Kind = KindError; st.Err = err }
	}
	cancelled := func(st *Status) { st.Kind = KindCancelled }

	if job.Debug {
		job.Run, job.Ultimate = true, false
	}
	if job.Ultimate {
		job.Run = false
		if job.Project != nil && !job.Project.IsC64() {
			// The Ultimate 64 and the Ultimate II+ are C64 hardware.
			name := job.Project.Machine
			if m, ok := job.Project.MachineProfile(); ok {
				name = m.ShortName
			}
			return func(st *Status) { st.Kind = KindC64Only; st.C64Only = C64OnlyUltimate; st.MachineName = name }
		}
	}
	if job.Hardware != "" {
		job.Run, job.Debug, job.Ultimate = false, false, false
		if k := c.hardwareRefused(job); k != nil {
			return k
		}
	}
	set, err := c.deps.LoadSettings()
	if err != nil {
		path := ""
		if c.deps.SettingsPath != nil {
			path, _ = c.deps.SettingsPath()
		}
		return fail(&SettingsError{Path: path, Err: err})
	}
	if job.Video != "" {
		set.Emulator.Video = job.Video
	}
	buildFn := c.deps.Build
	realBuild := c.deps.Build // builds the targets a preload names, also when Program replaces buildFn
	if job.Restart {
		// Restart Program builds first (an incremental build, cheap when no
		// source changed) so it never starts a stale program, for example
		// after a refused Apply Changes. A failed build keeps the old
		// program running.
		l := c.reusable()
		if l == nil || l.res == nil {
			return fail(ErrNoSession)
		}
		job.Run, job.Debug, job.Ultimate = true, false, false
	}
	if job.Program != "" {
		prg := job.Program
		buildFn = func(context.Context, *project.Project, string, build.Options) (*build.Result, error) {
			return &build.Result{Target: job.Target, Language: project.LangASM, Output: prg, OK: true, Skipped: true}, nil
		}
		job.Run, job.Debug, job.Ultimate, job.Restart = true, false, false, false
	}
	// A second run replaces the first, unless the emulator can be reused
	// (that is decided once the build and the options are known).
	if job.Run && !job.Restart && !(set.Emulator.Reuse && !job.Debug && !job.Ultimate) {
		c.endSession()
		c.forgetLast()
	}
	c.publish(func(st *Status) { st.Kind = KindBuilding; st.Target = job.Target }, false)
	bopts := build.Options{Settings: set, Compilers: c.deps.Compilers, Trusted: job.Trusted,
		Incremental: true, Rebuild: job.Rebuild}
	if job.Debug {
		bopts.Profile = project.ProfileDebug
	}
	if job.Profile != "" {
		bopts.Profile = job.Profile
	}
	// Rebuild All builds every other target first, forced; the job's own
	// target comes last and is the result. A target that fails to build
	// fails the whole job, with the problems of all of them.
	var others []toolchain.Diagnostic
	othersFailed := false
	if job.RebuildAll {
		bopts.Rebuild = true
		for i := range job.Project.Targets {
			name := job.Project.Targets[i].Name
			if name == job.Target {
				continue
			}
			r, err := buildFn(ctx, job.Project, name, bopts)
			if ctx.Err() != nil {
				return cancelled
			}
			if err != nil {
				return fail(err)
			}
			others = append(others, r.Diagnostics...)
			othersFailed = othersFailed || !r.OK
		}
	}
	bopts.Defines = job.Defines
	preloadOpts := bopts
	preloadOpts.Defines = nil // only the target asked for gets the defines
	res, err := buildFn(ctx, job.Project, job.Target, bopts)
	if ctx.Err() != nil {
		return cancelled
	}
	if err != nil {
		return fail(err)
	}
	if len(others) > 0 || othersFailed {
		merged := *res
		merged.Diagnostics = append(append([]toolchain.Diagnostic(nil), others...), res.Diagnostics...)
		if othersFailed {
			merged.OK = false
			merged.Debug = nil
		}
		res = &merged
	}
	if res.OK {
		c.resolveBreakpoints(res)
	}
	errs, warns := count(res.Diagnostics)
	built := func(st *Status) {
		st.Kind = KindBuilt
		if !res.OK {
			st.Kind = KindBuildFailed
		}
		st.Result = res
		st.Diagnostics = res.Diagnostics
		st.DiagSeq++
		st.Errors, st.Warnings = errs, warns
	}
	if job.Hardware != "" && res.OK {
		c.publish(built, false)
		return c.sendHardware(ctx, set, job, res)
	}
	if job.Ultimate && res.OK {
		c.publish(built, false)
		return c.sendUltimate(ctx, set, res)
	}
	if !job.Run || !res.OK {
		return built
	}
	c.publish(built, false)

	mach, ok := job.Project.MachineProfile()
	if !ok {
		return fail(&RunError{Err: fmt.Errorf("unknown machine %q", job.Project.Machine)})
	}
	// A debug start that follows the run target and goes to VICE for what the
	// built-in machine refuses says why (Status.BuiltinWhy).
	var builtinWhy error
	if job.Debug && job.Builtin != nil && job.BuiltinFallback {
		builtinWhy = builtinRefusal(res, mach)
	}
	c.publish(func(st *Status) { st.BuiltinWhy = builtinWhy }, false)
	if job.Attach {
		if err := attachRefusal(job, res, mach); err != nil {
			return fail(&RunError{Err: err})
		}
	}
	var blocks []preload.Block // put into RAM before the program starts
	// A chosen program (Disk tab, graphics editor) is not the target: the
	// `preload` key of the target does not apply to it.
	preloadOf := job.Target
	if job.Program != "" {
		preloadOf = ""
	}
	if specs := PreloadSpecs(job.Project, preloadOf, job.Preload); len(specs) > 0 {
		if job.Attach {
			return fail(&RunError{Err: preload.Err("attach_preload", "boot attach cannot write a preload: the program is not started by PageZero; remove the preload")})
		}
		var err error
		blocks, err = resolveRunPreload(ctx, job.Project, job.Target, specs, realBuild, preloadOpts, res.Output)
		if err != nil {
			if ctx.Err() != nil {
				return cancelled
			}
			return fail(&RunError{Err: err})
		}
		if mach.Emulator == machine.EmulatorX16 || mach.Emulator == machine.EmulatorMEGA65 || !mach.IsC64() {
			return fail(&RunError{Err: preload.Err("preload_machine", "preload runs on the C64, on VICE or the built-in emulator; this machine cannot do it")})
		}
		if !(job.Debug && job.Builtin != nil && builtinWhy == nil) {
			// VICE puts the blocks in at BASIC's RUN: the program has to start there.
			if s, _, ok := outputRange(res.Output); ok && s != int(mach.BasicStart) {
				return fail(&RunError{Err: preload.Err("preload_vice_basic", "preload on VICE needs a program that starts with BASIC's RUN; %s loads at %s, not %s", job.Target, fmt.Sprintf("$%04X", s), fmt.Sprintf("$%04X", mach.BasicStart))})
			}
		}
	}
	// Drive 8 beside the program: a disk image, or no drive.
	var d8 Drive8
	spec := DriveSpec{Disk8: job.Disk8, Drive8: job.Drive8}
	if job.Program == "" {
		spec = EffectiveDrive(job.Project, job.Target, spec)
	}
	if spec.Any() {
		var err error
		d8, err = ResolveDrive8(ctx, job.Project, job.Target, spec, func(name string) (string, error) {
			r, err := realBuild(ctx, job.Project, name, preloadOpts)
			if err != nil {
				return "", err
			}
			if !r.OK {
				e, _ := count(r.Diagnostics)
				return "", fmt.Errorf("it does not build (%d errors)", e)
			}
			return r.Output, nil
		})
		if err == nil {
			own := ""
			if job.Attach || res.Guest != nil || project.IsDiskImageExt(filepath.Ext(res.Output)) {
				own = res.Output
				if own == "" || res.Guest != nil {
					own = "?" // a disk of the run that is not this output: any disk8 clashes
				}
			}
			err = d8.CheckOwnDrive(own)
		}
		if err == nil && (mach.Emulator == machine.EmulatorX16 || mach.Emulator == machine.EmulatorMEGA65 ||
			job.Debug && job.Builtin != nil && builtinWhy == nil) {
			err = errors.New("disk8 and drive8 work on VICE only, not on this machine or the built-in emulator")
		}
		if err != nil {
			if ctx.Err() != nil {
				return cancelled
			}
			return fail(&RunError{Err: err})
		}
	}
	if job.Debug && job.Builtin != nil && builtinWhy == nil {
		c.forgetLast()
		return c.runBuiltin(ctx, job, set, res, mach, blocks)
	}
	if !mach.IsC64() {
		// Only the C64 has the BASIC extensions and the BASIC debugger's
		// ROM hooks.
		feature := ""
		switch {
		case res.Dialect != "" && !isMachineDialect(res.Dialect):
			feature = C64OnlyDialect
		case job.Debug && isBasic(res):
			feature = C64OnlyBasicDebug
		}
		if feature != "" {
			return func(st *Status) {
				st.Kind = KindC64Only
				st.C64Only = feature
				st.DialectName = dialectName(res.Dialect)
				st.MachineName = mach.ShortName
			}
		}
	}
	exe, err := set.ViceProgram(mach.ID, mach.ViceBinary)
	if err != nil {
		path, _ := c.deps.SettingsPath()
		return func(st *Status) {
			st.Kind = KindNoVice
			st.X16 = mach.Emulator == machine.EmulatorX16
			st.MEGA65 = mach.Emulator == machine.EmulatorMEGA65
			st.SettingsKey = "vice." + mach.ID
			st.SettingsPath = path
		}
	}
	switch mach.Emulator {
	case machine.EmulatorMEGA65:
		c.forgetLast()
		return c.runMEGA65(ctx, job, set, res, mach, exe)
	case machine.EmulatorX16:
		c.forgetLast()
		return c.runX16(ctx, job, set, res, mach, exe)
	}
	// The text monitor gives the debugger the CPU history; a plain run has no use for it.
	var chips []uint16
	if mach.IsC64() {
		chips, err = ProjectSIDChips(job.Project)
		if err != nil {
			return func(st *Status) {
				st.Kind = KindBadSIDChips
				st.Err = err
			}
		}
	}
	cfg := vice.Config{Exe: exe, WarpUntilStart: set.Emulator.WarpUntilStart, Warp: res.Guest != nil && set.Emulator.FastGuestBoot && c.deps.SetWarp != nil, TextMonitor: job.Debug, SIDChips: chips,
		ConfirmOnExit: set.Emulator.ConfirmOnExit, Mute: !set.Emulator.Sound, SoundDevice: set.Emulator.ViceSoundDevice()}
	if job.SoundDevice != "" {
		cfg.SoundDevice = job.SoundDevice
	}
	cfg.NoHostKeys = job.NoHostKeys
	if mach.IsC64() {
		cfg.VICIIModel = set.Emulator.VICIIModel
		if job.VICIIModel != "" {
			cfg.VICIIModel = job.VICIIModel
		}
	}
	trackWindow := set.Emulator.RememberWindow && c.deps.ReadWindow != nil
	if trackWindow && c.deps.LoadWindow != nil {
		cfg.Window = c.deps.LoadWindow(mach.ID)
	}
	if !mach.IsC64() {
		// The emulator's own model names and the RAM expansion (xvic).
		cfg.Model = mach.ViceModelFor(set.Emulator.NTSC())
		cfg.Memory = mach.ViceMemory
		cfg.ExtraArgs = append(append([]string(nil), mach.ViceArgs...), cfg.ExtraArgs...)
	}
	// VICE runs in the project folder: what the user saves from VICE's own
	// menus under a default name lands next to the project, not in the
	// IDE's working directory. Without a root it runs in the home folder.
	if filepath.IsAbs(job.Project.Root) {
		cfg.WorkDir = job.Project.Root
	}
	loader := "" // the PRG or .d64 that installs the extension, when it is not a cartridge
	own := false // the machine's own BASIC (3.5 on the Plus/4, 7.0 on the C128)
	if d, ok := basic.DialectByID(res.Dialect); ok && d.IsMachine() {
		dm := d.Machine()
		if dm.ID != mach.ID {
			return func(st *Status) {
				st.Kind = KindNotC64
				st.DialectName = d.Name
				st.DialectMachine = dm.ShortName
				st.MachineName = mach.ShortName
			}
		}
		own = true
	}
	if res.Dialect != "" && !own {
		cart, loaderPath, miss := dialectCartridge(set, res.Dialect)
		if miss != nil {
			path, _ := c.deps.SettingsPath()
			return func(st *Status) {
				st.Kind = KindNoDialect
				st.SettingsKey = settings.DialectImageKey(res.Dialect)
				st.SettingsPath = path
				st.DialectName, st.DialectWhy = miss.name, miss.why
			}
		}
		cfg.Cartridge, loader = cart, loaderPath
	}
	if g := res.Guest; g != nil {
		// A language that runs inside the emulator: its interpreter is the
		// cartridge, the built disk is unit 8, and the keys come once it is up.
		if job.Debug {
			return fail(&NoDebugError{Name: g.Name})
		}
		img, err := set.ImageFile(g.Image)
		if err != nil {
			path, _ := c.deps.SettingsPath()
			why := ""
			var de *settings.DialectImageError
			if errors.As(err, &de) && de.Err == settings.ErrDialectImageBad {
				why = de.Why
			}
			return func(st *Status) {
				st.Kind = KindNoDialect
				st.SettingsKey = "images." + g.Image
				st.SettingsPath = path
				st.DialectName, st.DialectWhy = g.Name, why
			}
		}
		if g.ImageDisk {
			// The interpreter loads from a disk: that disk is unit 8, read
			// only, and the built disk is unit 9.
			cfg.Disk8, cfg.Disk8RO, cfg.Disk9 = img, true, res.Output
		} else {
			cfg.Cartridge = vice.Cartridge{Path: img}
			cfg.Disk8 = res.Output
		}
	}
	if job.Attach {
		cfg.Disk8 = res.Output
	}
	if d8.Any() {
		cfg.Disk8, cfg.NoDrive8 = d8.Path, d8.None
	}
	if set.Emulator.NTSC() {
		cfg.Video = vice.NTSC
	}
	c.publish(func(st *Status) {
		st.Kind = KindLaunching
		st.X16, st.MEGA65 = false, false
		st.Builtin = false
		st.Runtime = nil
		st.RuntimeSeq++
		st.SysStarted, st.NoStart, st.SysUnder, st.SysWaiting = false, false, false, false
		st.ReleaseFailed = false
		st.Debug = DebugStatus{} // the session of an earlier debug run is over
	}, false)
	sysT := sysTarget{}
	if c.deps.SysIO != nil && (job.Run || job.Debug) && !job.Attach {
		sysT = sysTargetOf(res, mach)
	}
	sysDone := false // the program was started by SYS in this run
	// A plain run of a BASIC program is watched for its run time errors:
	// VICE starts without it, the watch sets its checkpoints, and then the
	// program starts.
	// The watches know the C64's ROM and memory; on another machine a run
	// is not watched.
	watched := job.Run && !job.Debug && mach.IsC64() && isBasic(res) && c.deps.WatchBasic != nil && c.deps.StartProgram != nil && !job.Attach
	watchedMC := job.Run && !job.Debug && mach.IsC64() && isMachine(res) && loader == "" && c.deps.WatchMachine != nil && c.deps.StartProgram != nil && !job.Attach &&
		strings.EqualFold(filepath.Ext(res.Output), ".prg")
	cfg.JamMonitor = watchedMC
	// A plain run with a preload starts through the monitor too, so the
	// memory is written between the launch and the program's start.
	viaMonitor := len(blocks) > 0 && !job.Debug && !watched && !watchedMC && loader == "" && res.Guest == nil && !isCartRun(res) &&
		job.Program == "" && c.deps.StartProgram != nil && !job.Attach
	// A disk written by an IRQ loader runs code on the drive: true drive
	// emulation on, and a fresh emulator (the drive keeps its state).
	cfg.TrueDrive = res.Loader != ""
	// A watched run and a debug session start VICE without the program and
	// autostart it through the monitor once their checkpoints are set; a PRG
	// is injected then too, as at launch, not loaded from the emulated
	// drive. A disk image, a cartridge and a program behind a loader keep
	// their own way in.
	cfg.InjectPRG = (watched || watchedMC || job.Debug || d8.Any()) && loader == "" && strings.EqualFold(filepath.Ext(res.Output), ".prg")

	// A chosen file of a disk image is autostarted through the monitor, as
	// the command line cannot name it by position.
	entry := uint16(0)
	if job.Program != "" && job.ProgramEntry > 0 && c.deps.StartEntry != nil && !job.Attach && !watched && !watchedMC && loader == "" {
		entry = job.ProgramEntry
	}

	var sess Session
	var watch BasicWatcher
	// started is the live of a fresh launch, known to lastLive from the
	// launch on; a start that fails stops the process through failStart.
	var started *live
	failStart := func() {
		if started != nil {
			started.byUs.Store(true)
		}
		_ = sess.Stop()
	}
	// The emulator of the last run is reused when it is still there and was
	// started with the same options: the program is loaded and started
	// through the monitor instead.
	sig := launchSig(cfg, res, loader)
	var reused *live
	// Only the run right after a fault starts fresh; this run, watched or
	// not, ends that state.
	faulted := c.takeFault()
	if (set.Emulator.Reuse || job.Restart) && !job.Debug && !job.Attach && loader == "" && res.Loader == "" && !isCartRun(res) && res.Guest == nil && c.deps.StartProgram != nil {
		// The watch of the last run lets go of the monitor's events first;
		// when it cannot, a fresh emulator is started instead.
		if l := c.reusable(); l != nil && l.sig == sig && !faulted && !c.driveOff(l) {
			if c.releaseWatch(ctx, l) == nil {
				reused = l
			} else {
				c.publish(func(st *Status) { st.ReleaseFailed = true }, false)
			}
		}
	}
	if reused != nil {
		// This run owns the emulator now, as after a launch; it is
		// handed back to the controller at the end.
		c.mu.Lock()
		if c.sess == reused {
			c.sess = nil
		}
		reused.byUs.Store(true)
		c.mu.Unlock()
		sess = reused.sess
		reused.closeWatch()
		var err error
		c.mon.Lock()
		if c.deps.SetSound != nil {
			sctx, scancel := context.WithTimeout(ctx, callTimeout)
			_ = c.deps.SetSound(sctx, sess, set.Emulator.Sound)
			c.resume(sctx, sess)
			scancel()
		}
		if job.Restart && c.deps.ResetMachine != nil {
			rctx, rcancel := context.WithTimeout(ctx, callTimeout)
			err = c.deps.ResetMachine(rctx, sess)
			rcancel()
		}
		if err == nil && !watched && !watchedMC {
			if entry > 0 {
				err = c.deps.StartEntry(ctx, sess, res.Output, entry)
			} else {
				err = c.startProg(ctx, sess, res.Output, blocks)
			}
		}
		c.mon.Unlock()
		if err != nil {
			_ = sess.Stop()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	var slotDeadline time.Time
	for attempt := 0; reused == nil; attempt++ {
		prog := vice.Program{Path: res.Output} // the kind follows the extension: .prg or .d64
		switch {
		case job.Attach:
			prog = vice.Program{} // the disk is attached, nothing starts
		case loader != "":
			prog = vice.Program{Path: loader} // the program follows once the loader is done
		case res.Guest != nil:
			prog = vice.Program{} // the interpreter is the cartridge, the disk is attached
		case job.Debug && res.Language != project.LangCart:
			prog = vice.Program{} // the debugger sets its points first, then starts the program
		case watched, watchedMC:
			prog = vice.Program{} // the watch sets its checkpoints first
		case entry > 0:
			prog = vice.Program{} // the chosen file starts through the monitor
		case viaMonitor:
			prog = vice.Program{} // the preload goes in first
		}
		// A cartridge is attached at launch (-cartcrt) and starts by itself;
		// the debugger resets the machine once its points are set.
		if attempt == 0 {
			c.endSession() // the emulator that could not be reused
			c.forgetLast()
			// A Stop may still be ending the last emulator (a hung VICE
			// takes its StopTimeout and the kill): wait for it, as long as
			// that can take, rather than fail (audit 52, A52-P4).
			slotDeadline = time.Now().Add(cfg.EndWait())
			c.waitEnding(ctx, slotDeadline)
		}
		sess, err = c.deps.Launch(ctx, cfg, prog)
		// Another emulator of this process (a game test, a trace) may
		// still hold the slot; it is freed when its process ends.
		if !errors.Is(err, vice.ErrAlreadyRunning) || !time.Now().Before(slotDeadline) || ctx.Err() != nil {
			break
		}
		t := time.NewTimer(50 * time.Millisecond)
		select {
		case <-ctx.Done():
		case <-t.C:
		}
		t.Stop()
	}
	if err != nil {
		if ctx.Err() != nil {
			return cancelled
		}
		return c.crashed(err, err.Error())
	}
	// vice_log shows this emulator from now on, also when the start fails
	// after the process began (audit 72, R72-P2).
	c.mu.Lock()
	started = &live{sess: sess, sig: sig}
	c.lastOut = sess
	c.lastLive = started
	c.mu.Unlock()
	if loader != "" {
		wait := c.deps.WaitLoader
		if wait == nil {
			wait = func(context.Context, Session, string) error {
				return errors.New("ide: loading an extension from a PRG is not available")
			}
		}
		c.mon.Lock()
		err := wait(ctx, sess, loader)
		if err == nil && !job.Debug {
			if watched {
				watch = c.startWatch(ctx, sess, res, set)
			}
			run := c.deps.RunLoaded
			if run == nil {
				run = func(context.Context, Session, string) error {
					return errors.New("ide: loading an extension from a PRG is not available")
				}
			}
			err = run(ctx, sess, res.Output)
		}
		c.mon.Unlock()
		if err != nil {
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	if entry > 0 && reused == nil {
		c.mon.Lock()
		err := c.deps.StartEntry(ctx, sess, res.Output, entry)
		c.mon.Unlock()
		if err != nil {
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	if watched && loader == "" {
		c.mon.Lock()
		watch = c.startWatch(ctx, sess, res, set)
		err := c.startProg(ctx, sess, res.Output, blocks)
		c.mon.Unlock()
		if err != nil {
			if watch != nil {
				watch.Close()
			}
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	if viaMonitor && reused == nil {
		c.mon.Lock()
		err := c.startProg(ctx, sess, res.Output, blocks)
		c.mon.Unlock()
		if err != nil {
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	if watchedMC {
		c.mon.Lock()
		mwatch := c.startMachineWatch(ctx, sess, res)
		var err error
		if sysT.Need && c.deps.SysIO != nil {
			// The wait for the load runs without c.mon, each monitor call
			// taking it on its own.
			sysDone, err = c.startWithSys(ctx, sess, sysT, func() error { return c.startProg(ctx, sess, res.Output, blocks) })
			if errors.Is(err, errSysGone) {
				if mwatch != nil {
					mwatch.Close()
				}
				return c.goneStatus(sess)
			}
		} else {
			err = c.startProg(ctx, sess, res.Output, blocks)
			c.mon.Unlock()
		}
		if err != nil {
			if mwatch != nil {
				mwatch.Close()
			}
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
		if mwatch != nil {
			watch = mwatch
		}
	}
	if g := res.Guest; g != nil && c.deps.TypeGuest != nil {
		c.mon.Lock()
		var err error
		// The fast boot is silent: the volume goes to 0 now and back to the
		// user's value with the speed (never when the user has sound off).
		userVolume := -1
		if cfg.Warp && set.Emulator.Sound && c.deps.Volume != nil && c.deps.SetVolume != nil {
			if v, verr := c.deps.Volume(ctx, sess); verr == nil && v > 0 {
				if c.deps.SetVolume(ctx, sess, 0) == nil {
					userVolume = v
				}
			}
			c.resume(ctx, sess)
		}
		for _, st := range g.Boot {
			if err = c.deps.TypeGuest(ctx, sess, st.Ready, st.Keys, st.Timeout); err != nil {
				break
			}
		}
		if err == nil {
			err = c.deps.TypeGuest(ctx, sess, g.Ready, g.Keys, g.Timeout)
		}
		// The boot ran in warp (cfg.Warp). With a start line of its own, wait
		// until the program has been read; then back to normal speed.
		if err == nil && cfg.Warp {
			err = c.endGuestBoot(ctx, sess, g.Last != "", userVolume)
		}
		if err == nil && g.Last != "" {
			err = c.deps.TypeGuest(ctx, sess, "", g.Last, time.Millisecond)
		}
		c.mon.Unlock()
		if err != nil {
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	typeAttachFn := c.deps.TypeAttach
	if typeAttachFn == nil {
		typeAttachFn = c.deps.TypeGuest
	}
	if job.Attach && typeAttachFn != nil {
		// Wait for the BASIC prompt (also with nothing to type, so the
		// run returns with the machine at READY), then type the start line.
		c.mon.Lock()
		err := typeAttachFn(ctx, sess, attachReady, job.TypeAfterBoot, attachReadyWait)
		c.mon.Unlock()
		if err != nil {
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
	}
	job.Restart = false // Apply Changes on this run must build
	img, why := imageOf(res)
	l := reused
	if l == nil {
		l = started
		if trackWindow {
			l.machine = mach.ID
		}
	}
	stamp := stampOfResult(res)
	c.mu.Lock()
	l.watch, l.job, l.res, l.img, l.why = watch, job, res, img, why
	l.preload = blocks
	l.stamp = stamp
	l.inject = loader != ""
	c.mu.Unlock()
	if job.Debug {
		dbg, err := c.startDebug(ctx, sess, res, set, mach)
		if err != nil {
			failStart()
			if ctx.Err() != nil {
				return cancelled
			}
			return c.crashed(err, err.Error())
		}
		l.dbg = dbg
	}
	c.mu.Lock()
	if ctx.Err() != nil || c.shut { // stopped while starting
		c.mu.Unlock()
		if l.dbg != nil {
			l.dbg.Close()
		}
		failStart()
		return cancelled
	}
	c.sess = l
	c.lastOut = l.sess
	c.lastLive = l
	if reused != nil {
		l.byUs.Store(false)
		select {
		case <-l.sess.Exited():
			// The emulator ended during the reused run, while the watch of its
			// first launch stayed quiet because this run owned it: say so
			// here instead of showing "Running" for a dead session.
			c.sess = nil
			c.mu.Unlock()
			if l.dbg != nil {
				l.dbg.Close()
			}
			return c.goneStatus(l.sess)
		default:
		}
	}
	c.mu.Unlock()
	c.publish(func(st *Status) {
		st.Kind = KindRunning
		st.ReleaseFailed = false
		st.Debug = DebugStatus{}
		if l.dbg != nil {
			st.Debug = l.dbg.Status()
		}
		st.SysStart, st.SysStarted, st.SysUnder, st.SysWaiting = sysT.Addr, sysDone, sysT.Under, false
		st.NoStart = sysT.Hint || (sysT.Need && !sysDone && l.dbg == nil)
	}, false)
	if reused == nil {
		go c.watch(l)
		if l.machine != "" {
			go c.trackWindow(l)
		}
	}
	if l.dbg != nil {
		// Now the program starts: the points are in place.
		so := startOptions(res, mach)
		so.Inject = loader != ""
		so.Preload = blocks
		var err error
		if res.Language == project.LangCart {
			actx, acancel := context.WithTimeout(ctx, callTimeout)
			err = l.dbg.sess.Reset(actx, true)
			acancel()
		} else if sysT.Need {
			// No BASIC SYS line: hold the watchpoints back until the CPU
			// reaches the load address, then start it there.
			so.StartAddr, so.HasStartAddr = sysT.Addr, true
			sysDone, err = sysStart(ctx, debugSysIO{l.dbg.sess}, sysT, func() error {
				actx, acancel := context.WithTimeout(ctx, callTimeout)
				defer acancel()
				return l.dbg.sess.Autostart(actx, res.Output, so)
			}, c.sysWaiting, l.sess.Exited())
		} else {
			actx, acancel := context.WithTimeout(ctx, callTimeout)
			err = l.dbg.sess.Autostart(actx, res.Output, so)
			acancel()
		}
		if err != nil {
			c.endSession()
			if errors.Is(err, errSysGone) {
				return c.goneStatus(l.sess)
			}
			if ctx.Err() != nil {
				return cancelled
			}
			return fail(&RunError{Err: fmt.Errorf("starting the program: %w", err)})
		}
		if sysT.Need {
			c.publish(func(st *Status) {
				st.SysStart, st.SysStarted, st.NoStart, st.SysWaiting = sysT.Addr, sysDone, !sysDone, false
			}, false)
		}
	}
	return nil
}

// startProg starts the program through the monitor; with preload blocks they
// are put into RAM after the autostart's reset and before RUN.
func (c *Controller) startProg(ctx context.Context, sess Session, path string, blocks []preload.Block) error {
	if len(blocks) > 0 {
		w := c.deps.StartPreloaded
		if w == nil {
			w = startPreloaded
		}
		return w(ctx, sess, path, blocks)
	}
	return c.deps.StartProgram(ctx, sess, path)
}

// startWithSys starts a machine code program that has no BASIC SYS line:
// launch loads it, then SYS is typed (see sysStart). It reports whether it
// did; when the emulator cannot be driven, launch alone runs and the user is
// told to start the program.
func (c *Controller) startWithSys(ctx context.Context, sess Session, t sysTarget, launch func() error) (bool, error) {
	defer c.mon.Unlock() // c.mon is held on entry and not on return
	x, err := c.deps.SysIO(sess)
	if err != nil {
		return false, launch()
	}
	if err := sysArm(ctx, x, t); err != nil {
		return false, err
	}
	if err := launch(); err != nil {
		return false, err
	}
	c.mon.Unlock()
	defer c.mon.Lock()
	return sysWait(ctx, lockedSysIO{x, &c.mon}, t, c.sysWaiting, sess.Exited())
}

// goneStatus is the status change for an emulator that ended by itself while
// the program was loading: what the exit watcher publishes for it.
func (c *Controller) goneStatus(sess Session) func(*Status) {
	err := sess.ExitErr()
	if err == nil {
		return func(st *Status) { st.Kind = KindExited; st.Debug = DebugStatus{}; st.SysWaiting = false }
	}
	crashed := c.crashed(err, sess.Output())
	return func(st *Status) { crashed(st); st.Debug = DebugStatus{}; st.SysWaiting = false }
}

// sysWaiting tells the status that the program is being waited for.
func (c *Controller) sysWaiting() {
	c.publish(func(st *Status) { st.SysWaiting = true }, false)
}

// missingDialect says why a program's BASIC extension cannot be loaded.
type missingDialect struct{ name, why string }

// dialectCartridge returns the cartridge VICE needs for a program in a BASIC
// dialect, from the image named in the user's settings.
func dialectCartridge(set settings.Settings, id string) (vice.Cartridge, string, *missingDialect) {
	name := id
	if d, ok := basic.DialectByID(id); ok {
		name = d.Name
	}
	path, err := set.DialectImage(id)
	if err != nil {
		var de *settings.DialectImageError
		why := ""
		if errors.As(err, &de) && de.Err == settings.ErrDialectImageBad {
			why = de.Why
		}
		return vice.Cartridge{}, "", &missingDialect{name: name, why: why}
	}
	if basicload.IsLoader(path) {
		return vice.Cartridge{}, path, nil // a loader PRG or disk (the disk version of TSB), not a cartridge
	}
	cart := vice.Cartridge{Path: path}
	if id == basic.Simons.ID { // a raw 16 KiB dump of the cartridge is fine too
		cart.RawOption, cart.RawSize = "-cartsimon", 16384
	}
	return cart, "", nil
}

// startOptions tells the debugger where a machine code program begins (the
// SYS of its BASIC stub), so that watchpoints wait for it and the KERNAL's own
// start-up does not hit them. BASIC programs have no such address.
func startOptions(res *build.Result, mach machine.Profile) debugger.AutostartOptions {
	if res.Language == project.LangBASIC || res.Language == project.LangSBASIC {
		return debugger.AutostartOptions{}
	}
	f, err := fsutil.OpenRegular(res.Output)
	if err != nil {
		return debugger.AutostartOptions{}
	}
	defer f.Close()
	head := make([]byte, 64)
	if _, isDisk := disk.FormatForPath(res.Output); isDisk {
		// The program is the first PRG of the image, which is what the
		// built-in machine starts.
		_, prg, err := disk.ReadProgram(res.Output)
		if err != nil {
			return debugger.AutostartOptions{}
		}
		head = prg
	} else {
		n, _ := io.ReadFull(f, head)
		head = head[:n]
	}
	addr, ok := basic.SysAddressAt(head, mach.BasicStart)
	return debugger.AutostartOptions{StartAddr: addr, HasStartAddr: ok}
}

// resolveBreakpoints notes which breakpoints have code in a finished build,
// so the editor can show the others hollow.
func (c *Controller) resolveBreakpoints(res *build.Result) {
	if res.Language == project.LangBASIC || res.Language == project.LangSBASIC {
		c.Breakpoints.Resolve(NewBasicLines(res.Debug))
		return
	}
	drive := c.Breakpoints.DriveCode()
	c.Breakpoints.ResolveDrive(NewComputerLines(res.Debug, drive), NewDriveLines(res.Debug, drive))
}

// EmulatorOutput is the tail of what the last VICE this controller launched
// wrote to its stdout and stderr (a few KiB), and whether there was one.
func (c *Controller) EmulatorOutput() (string, bool) {
	c.mu.Lock()
	s := c.lastOut
	c.mu.Unlock()
	if s == nil {
		return "", false
	}
	return s.Output(), true
}

// forgetLast drops the record of the last emulator when a run replaces it, so
// a note never describes an older emulator than the one of this run.
func (c *Controller) forgetLast() {
	c.mu.Lock()
	c.lastOut, c.lastLive = nil, nil
	c.mu.Unlock()
}

// EmulatorEnd says how the last launched emulator ended. Ended is false when
// none was launched since the IDE started or it still runs. The record stays
// until the next emulator is launched.
type EmulatorEnd struct {
	Ended       bool
	Err         error // how the process ended (nil: a clean exit)
	ByUs        bool  // the IDE stopped it on purpose (Stop, a new run)
	MonitorLost bool  // the IDE closed it because its monitor connection broke
}

// EmulatorEnd reports how the last launched emulator ended.
func (c *Controller) EmulatorEnd() EmulatorEnd {
	c.mu.Lock()
	s, l := c.lastOut, c.lastLive
	c.mu.Unlock()
	if s == nil {
		return EmulatorEnd{}
	}
	select {
	case <-s.Exited():
	default:
		if l == nil || !l.lost.Load() {
			return EmulatorEnd{}
		}
	}
	e := EmulatorEnd{Ended: true}
	if l != nil {
		e.MonitorLost = l.lost.Load()
		e.ByUs = l.byUs.Load() && !e.MonitorLost
	}
	select {
	case <-s.Exited():
		if !e.MonitorLost && !e.ByUs {
			e.Err = s.ExitErr()
		}
	default:
	}
	return e
}

// Debug returns the running debug session, or nil.
func (c *Controller) Debug() *Debug {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess == nil {
		return nil
	}
	return c.sess.dbg
}

// ToggleBreakpoint adds or removes the breakpoint on a line (1-based) and
// tells the running debug session. It reports whether there is one now.
func (c *Controller) ToggleBreakpoint(file string, line int) bool {
	on := c.Breakpoints.Toggle(file, line)
	c.BreakpointsChanged()
	return on
}

// ToggleBreakpointAddr is ToggleBreakpoint for an instruction address.
func (c *Controller) ToggleBreakpointAddr(addr uint16) bool {
	on := c.Breakpoints.ToggleAddr(addr)
	c.BreakpointsChanged()
	return on
}

// BreakpointsChanged must be called after the store was changed by other
// means (an edit of a condition, a shift): it syncs the running session.
func (c *Controller) BreakpointsChanged() {
	if d := c.Debug(); d != nil {
		d.SyncBreakpoints()
	}
	c.wake()
}

// startDebug attaches the debugger to the launched emulator and puts the
// breakpoints in. The program has not been started yet.
func (c *Controller) startDebug(ctx context.Context, sess Session, res *build.Result, set settings.Settings, mach machine.Profile) (*Debug, error) {
	if c.deps.Attach == nil {
		return nil, errors.New("ide: no debugger available")
	}
	return c.startDebugWith(ctx, res, set, mach, func(ctx context.Context, opt debugger.Options) (DebugSession, error) {
		return c.deps.Attach(ctx, sess, opt)
	})
}

// startDebugWith is startDebug with the attach of the emulator's debugger.
func (c *Controller) startDebugWith(ctx context.Context, res *build.Result, set settings.Settings, mach machine.Profile,
	attach func(context.Context, debugger.Options) (DebugSession, error)) (*Debug, error) {
	basic := res.Language == project.LangBASIC || res.Language == project.LangSBASIC
	opt := debugger.Options{}
	// Rewind needs the CPU to be the program's: a guest language runs its own
	// interpreter, whose replay means nothing at the source.
	opt.Rewind = debugger.RewindOptions{Enabled: set.Debug.Rewind && res.Guest == nil, MemoryBytes: int64(set.Debug.RewindMemoryMB) << 20}
	if res.Debug != nil {
		opt.Lines = NewLines(res.Debug)
		if drive := c.Breakpoints.DriveCode(); drive != nil && !basic {
			opt.Lines = NewComputerLines(res.Debug, drive)
			opt.DriveLines = NewDriveLines(res.Debug, drive)
		}
		if !basic {
			opt.LineTable = NewLineTable(res.Debug)
		}
		if basic {
			opt.BasicLines = NewBasicLines(res.Debug)
			opt.BasicByCurLin = res.Dialect != ""
		}
	}
	actx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ds, err := attach(actx, opt)
	if err != nil {
		return nil, fmt.Errorf("attaching the debugger: %w", err)
	}
	var d *Debug
	notify := func() {
		c.publish(func(st *Status) {
			if c.sess != nil && c.sess.dbg == d {
				st.Debug = d.Status()
			}
		}, false)
	}
	d = newDebug(ds, &c.Breakpoints, res.Debug, basic, notify)
	d.watches = &c.Watches
	d.marks = &c.DataMarks
	d.SetHistoryLength(set.Debug.History())
	d.SetMeasureCalls(set.Debug.Calls())
	d.SetTimelineCaptures(set.Profiler.Captures())
	d.mach = mach
	d.guest = res.Guest != nil
	d.timing = mach.Timing(set.Emulator.NTSC())
	d.start()
	d.autoProfile()
	if basic {
		c.Breakpoints.Resolve(opt.BasicLines)
	} else {
		c.Breakpoints.ResolveDrive(opt.Lines, opt.DriveLines)
	}
	d.syncMu.Lock()
	err = d.syncLocked(actx)
	d.syncMu.Unlock()
	if err == nil && basic {
		err = ds.StopOnBasicError(actx, true)
	}
	if err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// endSession stops the emulator this controller started, waiting for it.
func (c *Controller) endSession() {
	c.mu.Lock()
	l := c.sess
	c.sess = nil
	if l != nil {
		l.byUs.Store(true)
	}
	c.mu.Unlock()
	if l != nil {
		if l.dbg != nil {
			l.dbg.Close()
		}
		c.captureWindow(l)
		l.closeWatch()
		_ = l.sess.Stop()
	}
}

// waitEnding waits until the emulator a Stop is ending has gone, ctx ends
// or the deadline passes.
func (c *Controller) waitEnding(ctx context.Context, deadline time.Time) {
	c.mu.Lock()
	e := c.ending
	c.mu.Unlock()
	if e == nil {
		return
	}
	t := time.NewTimer(time.Until(deadline))
	defer t.Stop()
	select {
	case <-e.Exited():
	case <-ctx.Done():
	case <-t.C:
	}
}

// ErrVICEMonitorLost: the monitor connection to VICE ended while VICE still
// ran; PageZero closed VICE, since nothing could reach it any more.
var ErrVICEMonitorLost = errors.New("the connection to VICE's monitor was lost; VICE was closed")

// monitorLostGrace is how long watch waits, once the monitor connection has
// ended, for VICE to end by itself (VICE closing its window closes the
// monitor first) before it treats the connection as lost.
var monitorLostGrace = time.Second

// watch reports an emulator that ends by itself (the user closed its window,
// or it crashed). The IDE is not affected either way. A VICE whose monitor
// connection breaks while it runs on is closed: every debugger and monitor
// action would fail, and Stop could not ask it to quit (audit 52, A52-P3).
func (c *Controller) watch(l *live) {
	defer recoverQuietly()
	if ln, ok := l.sess.(lostNotifier); ok {
		select {
		case <-l.sess.Exited():
		case <-ln.Lost():
			c.monitorLost(l)
		}
	}
	<-l.sess.Exited()
	c.mu.Lock()
	if c.sess == l {
		c.sess = nil
	}
	c.mu.Unlock()
	if l.dbg != nil {
		l.dbg.Close()
	}
	if l.byUs.Load() {
		return
	}
	err := l.sess.ExitErr()
	if err == nil {
		c.publish(func(st *Status) { st.Kind = KindExited; st.Debug = DebugStatus{} }, false)
		return
	}
	crashed := c.crashed(err, l.sess.Output())
	c.publish(func(st *Status) { crashed(st); st.Debug = DebugStatus{} }, false)
}

// monitorLost ends a session whose monitor connection has ended, unless
// VICE ends by itself within monitorLostGrace or the IDE is already ending
// it, and says so in the status line.
func (c *Controller) monitorLost(l *live) {
	t := time.NewTimer(monitorLostGrace)
	select {
	case <-l.sess.Exited():
		t.Stop()
		return
	case <-t.C:
	}
	if l.byUs.Swap(true) {
		return
	}
	l.lost.Store(true)
	c.mu.Lock()
	if c.sess == l {
		c.sess = nil
	}
	c.mu.Unlock()
	if l.dbg != nil {
		l.dbg.Close()
	}
	l.closeWatch()
	_ = l.sess.Stop() // kills at once: the quit cannot be sent
	c.publish(func(st *Status) {
		st.Kind = KindError
		st.Err = ErrVICEMonitorLost
		st.Debug = DebugStatus{}
		st.SysWaiting = false
	}, false)
}

// crashed returns the status change for an emulator that failed: the output
// (or the error text when it printed nothing) becomes problems of the tool
// "vice".
func (c *Controller) crashed(err error, output string) func(*Status) {
	lines := tailLines(output, 12)
	if len(lines) == 0 {
		lines = []string{cleanLine(err.Error())}
	}
	return func(st *Status) {
		st.Kind = KindCrashed
		st.Err = err
		ds := make([]toolchain.Diagnostic, 0, len(st.Diagnostics)+len(lines))
		for _, d := range st.Diagnostics {
			if d.Tool != "vice" {
				ds = append(ds, d)
			}
		}
		for _, l := range lines {
			ds = append(ds, toolchain.Diagnostic{Severity: toolchain.Error, Message: l, Tool: "vice"})
		}
		st.Diagnostics = ds
		st.DiagSeq++
		st.Errors, st.Warnings = count(ds)
	}
}

func count(ds []toolchain.Diagnostic) (errs, warns int) {
	for _, d := range ds {
		switch d.Severity {
		case toolchain.Error:
			errs++
		case toolchain.Warning:
			warns++
		}
	}
	return
}

// tailLines returns the last non-empty lines of text from an external
// process, cleaned of control characters and bounded in length.
func tailLines(s string, n int) []string {
	s = strings.ReplaceAll(s, "\r", "")
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = cleanLine(l); l != "" {
			out = append(out, l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}

func cleanLine(l string) string {
	l = strings.ToValidUTF8(l, "?")
	l = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, l)
	l = strings.TrimSpace(l)
	if len(l) > 300 {
		l = l[:300]
		for !utf8.ValidString(l) {
			l = l[:len(l)-1]
		}
	}
	return l
}

// maxUltimateRead bounds what is read for sending.
const maxUltimateRead = ultimate.MaxFileSize

// sendUltimate sends the output of a build to the Ultimate of the settings.
func (c *Controller) sendUltimate(ctx context.Context, set settings.Settings, res *build.Result) func(*Status) {
	if set.Ultimate.Host == "" {
		path, _ := c.deps.SettingsPath()
		return func(st *Status) {
			st.Kind = KindNoUltimate
			st.SettingsKey = "ultimate.host"
			st.SettingsPath = path
		}
	}
	fail := func(err error) func(*Status) {
		return func(st *Status) { st.Kind = KindUltimateFailed; st.Err = err }
	}
	data, err := readCapped(res.Output, maxUltimateRead)
	if err != nil {
		return fail(err)
	}
	c.publish(func(st *Status) { st.Kind = KindSending }, false)
	run := c.deps.UltimateRun
	if run == nil {
		run = realUltimateRun
	}
	cfg, pw, warn := c.ultimateConfig(&set)
	note := func(st *Status) { st.Password, st.PasswordWarn = pw, warn }
	k, err := run(ctx, cfg, res.Output, data)
	if ctx.Err() != nil {
		return func(st *Status) { st.Kind = KindCancelled }
	}
	if err != nil {
		return func(st *Status) { st.Kind = KindUltimateFailed; st.Err = err; note(st) }
	}
	return func(st *Status) { st.Kind = KindSent; st.Sent = k; note(st) }
}

// ultimateConfig returns the client configuration of the settings with the
// password resolved through the credential store (see
// settings.ResolveUltimatePassword): a password in the settings file is moved
// there once. warn is true when the store failed; the password is never
// logged or put in an error.
func (c *Controller) ultimateConfig(set *settings.Settings) (cfg ultimate.Config, pw settings.PasswordState, warn bool) {
	path := ""
	if c.deps.SettingsPath != nil {
		path, _ = c.deps.SettingsPath()
	}
	pw, err := set.ResolveUltimatePassword(path, c.deps.Secrets)
	// The note that the password stays in the file is shown once per session.
	if pw == settings.PasswordInFile && err == nil && c.plainNoted.Swap(true) {
		pw = settings.PasswordNone
	}
	return set.Ultimate.Config(), pw, err != nil
}

func realUltimateRun(ctx context.Context, cfg ultimate.Config, name string, data []byte) (ultimate.Kind, error) {
	cl, err := ultimate.New(cfg)
	if err != nil {
		return 0, err
	}
	return cl.Run(ctx, name, data)
}

func realUltimateCheck(ctx context.Context, cfg ultimate.Config) (string, error) {
	cl, err := ultimate.New(cfg)
	if err != nil {
		return "", err
	}
	r, err := cl.Check(ctx)
	return r.Version, err
}

func realUltimateVersion(ctx context.Context, cfg ultimate.Config) (string, error) {
	cl, err := ultimate.New(cfg)
	if err != nil {
		return "", err
	}
	return cl.Version(ctx)
}

// readCapped reads a file of at most max bytes.
func readCapped(path string, max int) ([]byte, error) {
	data, err := fsutil.ReadCapped(path, int64(max))
	if errors.Is(err, fsutil.ErrTooBig) {
		return nil, ultimate.ErrTooLarge
	}
	return data, err
}

// TestUltimate checks the connection to the Ultimate of the settings in the
// background; the result is KindTestOK or KindUltimateFailed. It returns
// ErrBusy while a job is running. Stop cancels it.
func (c *Controller) TestUltimate() error {
	return c.probeUltimate(KindTesting, c.testUltimate)
}

// CheckUltimate resets the Ultimate of the settings, runs a tiny program on
// it and checks through the API that it ran, in the background; the result is
// KindCheckOK or KindUltimateFailed. It returns ErrBusy while a job is
// running. Stop cancels it.
func (c *Controller) CheckUltimate() error {
	return c.probeUltimate(KindChecking, c.checkUltimate)
}

func (c *Controller) probeUltimate(start Kind, probe func(context.Context) func(*Status)) error {
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.mu.Unlock()
	c.publish(func(st *Status) { st.Kind = start }, false)
	go func() {
		var final func(*Status)
		func() {
			defer func() {
				if r := recover(); r != nil {
					final = func(st *Status) { st.Kind = KindUltimateFailed; st.Err = fmt.Errorf("internal error: %v", r) }
				}
			}()
			final = probe(ctx)
		}()
		cancel()
		c.publish(final, true)
	}()
	return nil
}

func (c *Controller) testUltimate(ctx context.Context) func(*Status) {
	set, err := c.deps.LoadSettings()
	if err != nil {
		return func(st *Status) { st.Kind = KindUltimateFailed; st.Err = err }
	}
	if set.Ultimate.Host == "" {
		path, _ := c.deps.SettingsPath()
		return func(st *Status) {
			st.Kind = KindNoUltimate
			st.SettingsKey = "ultimate.host"
			st.SettingsPath = path
		}
	}
	ver := c.deps.UltimateVersion
	if ver == nil {
		ver = realUltimateVersion
	}
	cfg, pw, warn := c.ultimateConfig(&set)
	v, err := ver(ctx, cfg)
	if ctx.Err() != nil {
		return func(st *Status) { st.Kind = KindCancelled }
	}
	if err != nil {
		return func(st *Status) { st.Kind = KindUltimateFailed; st.Err = err; st.Password, st.PasswordWarn = pw, warn }
	}
	return func(st *Status) { st.Kind = KindTestOK; st.Version = v; st.Password, st.PasswordWarn = pw, warn }
}

func (c *Controller) checkUltimate(ctx context.Context) func(*Status) {
	set, err := c.deps.LoadSettings()
	if err != nil {
		return func(st *Status) { st.Kind = KindUltimateFailed; st.Err = err }
	}
	if set.Ultimate.Host == "" {
		path, _ := c.deps.SettingsPath()
		return func(st *Status) {
			st.Kind = KindNoUltimate
			st.SettingsKey = "ultimate.host"
			st.SettingsPath = path
		}
	}
	check := c.deps.UltimateCheck
	if check == nil {
		check = realUltimateCheck
	}
	cfg, pw, warn := c.ultimateConfig(&set)
	v, err := check(ctx, cfg)
	if ctx.Err() != nil {
		return func(st *Status) { st.Kind = KindCancelled }
	}
	if err != nil {
		return func(st *Status) { st.Kind = KindUltimateFailed; st.Err = err; st.Password, st.PasswordWarn = pw, warn }
	}
	return func(st *Status) { st.Kind = KindCheckOK; st.Version = v; st.Password, st.PasswordWarn = pw, warn }
}

// endGuestBoot ends the fast boot of a guest language: with settle it first
// waits until the program has been read, then the speed limit goes back to
// 100 percent and, when volume is not negative (the user's volume, saved
// when the boot was muted), the sound comes back at the same moment. A
// negative volume leaves the sound alone: the user had it off.
func (c *Controller) endGuestBoot(ctx context.Context, sess Session, settle bool, volume int) error {
	if settle && c.deps.WaitSettled != nil {
		_ = c.deps.WaitSettled(ctx, sess, guestSettleMax)
	}
	if err := c.deps.SetWarp(ctx, sess, false); err != nil {
		return err
	}
	if volume >= 0 && c.deps.SetVolume != nil {
		if err := c.deps.SetVolume(ctx, sess, volume); err != nil {
			return err
		}
	}
	c.resume(ctx, sess)
	return nil
}

// resolveRunPreload builds what specs name (with build, which builds a
// target) and checks the blocks against the program output of the run.
func resolveRunPreload(ctx context.Context, p *project.Project, target string, specs []PreloadSpec, builder func(context.Context, *project.Project, string, build.Options) (*build.Result, error), bopts build.Options, output string) ([]preload.Block, error) {
	blocks, err := ResolvePreload(ctx, p, target, specs, func(name string) (string, error) {
		r, err := builder(ctx, p, name, bopts)
		if err != nil {
			return "", err
		}
		if !r.OK {
			e, _ := count(r.Diagnostics)
			return "", fmt.Errorf("it does not build (%d errors)", e)
		}
		return r.Output, nil
	})
	if err == nil {
		err = CheckPreload(blocks, output, target)
	}
	return blocks, err
}

// attachReady is the screen text (lower case) of the C64 at the BASIC prompt;
// attachReadyWait bounds the wait for it before the keys are typed anyway.
const (
	attachReady     = "ready."
	attachReadyWait = 30 * time.Second
)

// attachRefusal says why a job with Attach cannot run, or returns nil. The
// errors are keyed (attach_*, see internal/ui/preloadmsg.go).
func attachRefusal(job Job, res *build.Result, mach machine.Profile) error {
	switch {
	case job.Debug:
		return preload.Err("attach_debug", "boot attach runs without the debugger: no program is started to debug")
	case !mach.IsC64() || mach.Emulator != machine.EmulatorVICE:
		return preload.Err("attach_machine", "boot attach works on the C64 with VICE only")
	case res.Language == project.LangCart || res.Dialect != "" || res.Guest != nil || res.Loader != "":
		return preload.Err("attach_plain", "boot attach needs a plain disk image target")
	}
	if _, ok := disk.FormatForPath(res.Output); !ok {
		return preload.Err("attach_disk", "boot attach needs a target whose output is a disk image (.d64, .d71 or .d81); %s is not one", filepath.Base(res.Output))
	}
	return nil
}
