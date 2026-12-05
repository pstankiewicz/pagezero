package music

// The generated player code, run in a real VICE: each assembler's raster
// interrupt snippet (and the cc65 C and Prog8 ones) starts the test tune and
// the tune's play routine must run once per frame, which is seen through the
// binary monitor. The test tune (tuneCode) keeps a counter in $0341, stores
// the song number minus one in $0340 and writes the counter to SID register
// $D401 in its play routine, so:
//
//   - $0340 holds the song the player asked for,
//   - at every stop on the play routine $D401 is one more than at the
//     previous one (the register changes once per frame, as the model says),
//   - the cycles between two stops are one PAL frame (312 lines of 63 cycles).
//
// The tests open an emulator window, so they run only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/music -run RealVICE -v
//
// The assemblers and compilers that are not on PATH are skipped (KickAss and
// Prog8 need PAGEZERO_KICKASS_JAR and PAGEZERO_PROG8C_JAR, and a Java).
// VICE runs with -sounddev dummy and the monitors on 127.0.0.1.

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/vice"
	"pagezero/internal/zpasm"
)

const palFrameCycles = 312 * 63

// viceStubProgram is the player behind a two-instruction main at $0810: call
// music_start, then wait.
func viceStubProgram(in *Info, d Dialect, rel string) string {
	var b strings.Builder
	switch d {
	case ACME, Tass64:
		b.WriteString("* = $0810\n")
	case KickAss:
		b.WriteString("*=$0810\n")
	case CA65:
		b.WriteString(".segment \"CODE\"\n")
	}
	b.WriteString("        jsr music_start\n")
	if styleOf(d).colon {
		b.WriteString("music_idle:\n")
	} else {
		b.WriteString("music_idle\n")
	}
	b.WriteString("        jmp music_idle\n")
	b.WriteString(in.Player(d, PlayerOptions{Song: 2, Line: 0}))
	b.WriteString("\n")
	b.WriteString(in.Include(d, rel))
	return b.String()
}

// withBasicStub turns a PRG loaded at $0810 into one loaded at $0801 that
// begins with 10 SYS2064.
func withBasicStub(prg []byte) []byte {
	out := []byte{0x01, 0x08,
		0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00,
		0, 0, 0}
	return append(out, prg[2:]...)
}

type playerBuild struct {
	name  string
	build func(t *testing.T, in *Info, tune []byte) []byte
}

func lookTool(t *testing.T, name string) string {
	t.Helper()
	exe, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("no %s", name)
	}
	return exe
}

func javaAndJar(t *testing.T, env string) (java, jar string) {
	t.Helper()
	jar = os.Getenv(env)
	java = os.Getenv("PAGEZERO_JAVA")
	if java == "" {
		java, _ = exec.LookPath("java")
	}
	if jar == "" || java == "" || exec.Command(java, "-version").Run() != nil {
		t.Skipf("set %s and have a working java (or PAGEZERO_JAVA)", env)
	}
	return java, jar
}

func viceBuilds() []playerBuild {
	zp := func(d Dialect, zd zpasm.Dialect) playerBuild {
		return playerBuild{"zpasm-" + string(d), func(t *testing.T, in *Info, tune []byte) []byte {
			res := zpasm.Assemble(zpasm.Options{
				Dialect: zd, Entry: "src/main.asm",
				Files: zpasm.MapSource{
					"src/main.asm":   viceStubProgram(in, d, "../music/test.sid"),
					"music/test.sid": string(tune),
				},
			})
			if !res.OK() {
				t.Fatalf("zpasm: %v", res.Diagnostics)
			}
			return withBasicStub(res.PRG())
		}}
	}
	fileBuild := func(d Dialect, tool string, cmd func(t *testing.T, exe, dir string)) func(t *testing.T, in *Info, tune []byte) []byte {
		return func(t *testing.T, in *Info, tune []byte) []byte {
			exe := lookTool(t, tool)
			dir := writeProject(t, tune, viceStubProgram(in, d, "music/test.sid"))
			cmd(t, exe, dir)
			prg, err := os.ReadFile(filepath.Join(dir, "out.prg"))
			if err != nil {
				t.Fatal(err)
			}
			return withBasicStub(prg)
		}
	}
	return []playerBuild{
		zp(ACME, zpasm.ACME),
		zp(Tass64, zpasm.Tass64),
		{"acme", fileBuild(ACME, "acme", func(t *testing.T, exe, dir string) {
			run(t, dir, exe, "-f", "cbm", "-o", "out.prg", "main.asm")
		})},
		{"64tass", fileBuild(Tass64, "64tass", func(t *testing.T, exe, dir string) {
			run(t, dir, exe, "-a", "-o", "out.prg", "main.asm")
		})},
		{"kickass", func(t *testing.T, in *Info, tune []byte) []byte {
			java, jar := javaAndJar(t, "PAGEZERO_KICKASS_JAR")
			dir := writeProject(t, tune, viceStubProgram(in, KickAss, "music/test.sid"))
			run(t, dir, java, "-jar", jar, "main.asm", "-o", "out.prg")
			prg, err := os.ReadFile(filepath.Join(dir, "out.prg"))
			if err != nil {
				t.Fatal(err)
			}
			return withBasicStub(prg)
		}},
		{"ca65", func(t *testing.T, in *Info, tune []byte) []byte {
			ca, ld := lookTool(t, "ca65"), lookTool(t, "ld65")
			dir := writeProject(t, tune, viceStubProgram(in, CA65, "music/test.sid"))
			cfg := "MEMORY { MAIN: file = %O, start = $0810, size = $0A00, fill = yes; }\n" +
				"SEGMENTS { CODE: load = MAIN, type = rw; MUSIC: load = MAIN, type = rw, start = $1000; }\n"
			if err := os.WriteFile(filepath.Join(dir, "t.cfg"), []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, dir, ca, "-o", "main.o", "main.asm")
			run(t, dir, ld, "-C", "t.cfg", "-o", "out.bin", "main.o")
			bin, err := os.ReadFile(filepath.Join(dir, "out.bin"))
			if err != nil {
				t.Fatal(err)
			}
			return withBasicStub(append([]byte{0x10, 0x08}, bin...))
		}},
		{"cc65-c", func(t *testing.T, in *Info, tune []byte) []byte {
			cl := lookTool(t, "cl65")
			src := in.Player(CC65, PlayerOptions{Song: 2}) + "\nint main(void) { music_start(); for (;;) { } return 0; }\n"
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "m.c"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, dir, cl, "-t", "c64", "-o", "m.prg", "m.c")
			prg, err := os.ReadFile(filepath.Join(dir, "m.prg"))
			if err != nil {
				t.Fatal(err)
			}
			// The C snippet brings no tune (the tune comes with a link
			// configuration, which the ca65 test covers): put its bytes at
			// the tune's address after the program.
			return appendTune(t, prg, in, tune)
		}},
		{"prog8", func(t *testing.T, in *Info, tune []byte) []byte {
			java, jar := javaAndJar(t, "PAGEZERO_PROG8C_JAR")
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.sid"), tune, 0o644); err != nil {
				t.Fatal(err)
			}
			player := strings.TrimSuffix(in.Player(Prog8, PlayerOptions{Song: 2}), "}\n")
			src := "%import syslib\n%zeropage basicsafe\n\n" + in.Include(Prog8, "a.sid") + "\n" +
				player + "\n    sub start() {\n        music_start()\n        repeat {\n        }\n    }\n}\n"
			if err := os.WriteFile(filepath.Join(dir, "t.p8"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, dir, java, "-jar", jar, "-target", "c64", "t.p8")
			prg, err := os.ReadFile(filepath.Join(dir, "t.prg"))
			if err != nil {
				t.Fatal(err)
			}
			return prg
		}},
	}
}

// appendTune puts the tune's bytes into a PRG at the tune's load address,
// which must be after the end of the program.
func appendTune(t *testing.T, prg []byte, in *Info, tune []byte) []byte {
	t.Helper()
	load := int(prg[0]) | int(prg[1])<<8
	if end := load + len(prg) - 2; end > int(in.Load) {
		t.Fatalf("the program ends at $%04X, past the tune at $%04X", end, in.Load)
	}
	out := append([]byte{}, prg...)
	for len(out)-2+load < int(in.Load) {
		out = append(out, 0)
	}
	return append(out, tune[in.Skip:in.Skip+in.Size]...)
}

func TestRealVICEPlayers(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	in, tune := tuneInfo(t)
	for _, b := range viceBuilds() {
		t.Run(b.name, func(t *testing.T) {
			prg := b.build(t, in, tune)
			checkInVICE(t, exe, prg, in)
		})
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// checkInVICE runs the PRG and checks the tune's play routine through the
// monitor.
func checkInVICE(t *testing.T, exe string, prg []byte, in *Info) {
	t.Helper()
	addr := freeAddr(t)
	tm, err := debugger.NewTextMonitor(addr)
	if err != nil {
		t.Fatal(err)
	}
	cfg := vice.Config{
		Exe: exe, SoundDevice: "dummy",
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second,
		ExtraArgs: []string{"-remotemonitor", "-remotemonitoraddress", "ip4://" + addr},
	}
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dbg, err := debugger.Attach(ctx, vs.Client(), debugger.Options{Clock: tm, History: tm})
	if err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	defer func() {
		dbg.Close()
		if err := vs.Stop(); err != nil {
			t.Errorf("stop: %v", err)
		}
	}()
	path := filepath.Join(t.TempDir(), "player.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := dbg.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: uint16(in.Play)}); err != nil {
		t.Fatal(err)
	}
	if err := dbg.Autostart(ctx, path, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	const hits = 8
	var last byte
	for k := 1; k <= hits; k++ {
		wctx, wcancel := context.WithTimeout(ctx, 20*time.Second)
		st, err := dbg.WaitStopped(wctx)
		wcancel()
		if err != nil {
			t.Fatalf("hit %d: %v", k, err)
		}
		if st.PC != uint16(in.Play) || st.Reason != debugger.ReasonBreakpoint {
			t.Fatalf("hit %d: stopped at $%04X for %v, want the play routine $%04X", k, st.PC, st.Reason, in.Play)
		}
		sid, err := dbg.ReadMemory(ctx, debugger.BankIO, 0xD401, 1)
		if err != nil {
			t.Fatal(err)
		}
		ram, err := dbg.ReadMemory(ctx, debugger.BankCPU, 0x0340, 2)
		if err != nil {
			t.Fatal(err)
		}
		if ram.Data[0] != 1 {
			t.Errorf("hit %d: init got song %d, want 1 (song 2)", k, ram.Data[0])
		}
		if k >= 2 {
			// The play routine ran once since the last stop and wrote the
			// counter to the register.
			if sid.Data[0] != last+1 || ram.Data[1] != sid.Data[0] {
				t.Errorf("hit %d: $D401 = %d and counter %d, want %d (one play call per stop)", k, sid.Data[0], ram.Data[1], last+1)
			}
		}
		if k >= 3 {
			if !st.HasSince || st.CyclesSince < palFrameCycles-40 || st.CyclesSince > palFrameCycles+40 {
				t.Errorf("hit %d: %d cycles since the last stop (has %v), want one frame, %d", k, st.CyclesSince, st.HasSince, palFrameCycles)
			}
		}
		last = sid.Data[0]
		if k < hits {
			if err := dbg.Continue(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
}
