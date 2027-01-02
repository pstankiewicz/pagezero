package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/gametest"
	"pagezero/internal/ide"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/vice"
)

// The game_test tool replays the recorded-input game tests
// (tests/*.gametest.toml) in VICE, as Run 6502 Tests does in the IDE: the
// same replay code, caps and rules, so the results are the IDE's.

// Limits of the game test tool (the IDE's).
const (
	gameTestDir      = "tests"
	maxGameTestFiles = 200
	maxGamePRG       = 0x10002
)

// gameRow is the result of one test file.
type gameRow struct {
	File    string        `json:"file"`
	Name    string        `json:"name"`
	Passed  bool          `json:"passed"`
	Frames  int           `json:"frames,omitempty"`
	Asserts int           `json:"asserts,omitempty"`
	Error   string        `json:"error,omitempty"`
	Fails   []gameFailure `json:"failures,omitempty"`
	// FailedAsserts counts all failed assertions; FailuresTruncated is set
	// when the failures list was cut.
	FailedAsserts     int        `json:"failed_asserts,omitempty"`
	FailuresTruncated bool       `json:"failures_truncated,omitempty"`
	Reads             []gameRead `json:"reads,omitempty"`
	Shots             []gameShot `json:"screenshots,omitempty"`
	MS                int64      `json:"duration_ms"`
}

// gameShot is a picture a [[screenshot]] step saved.
type gameShot struct {
	Frame int    `json:"frame"`
	Path  string `json:"path"`
}

type gameRead struct {
	Frame   int    `json:"frame"`
	Mem     string `json:"mem"`
	Address string `json:"address"`
	Hex     string `json:"hex"`
	Word    *int   `json:"word,omitempty"`
}

type gameFailure struct {
	Frame int    `json:"frame"`
	What  string `json:"what"`
	Got   string `json:"got"`
	Want  string `json:"want"`
}

// gameTestFiles lists the test files of the project, in name order.
func gameTestFiles(root, pattern string) []string {
	ents, err := os.ReadDir(filepath.Join(root, gameTestDir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), gametest.Suffix) || len(out) >= maxGameTestFiles {
			continue
		}
		if pattern != "" && !strings.Contains(strings.ToLower(e.Name()), strings.ToLower(pattern)) {
			continue
		}
		out = append(out, gameTestDir+"/"+e.Name())
	}
	sort.Strings(out)
	return out
}

// snapshotPath resolves the snapshot a test names inside the project.
func snapshotPath(root, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, ":") {
		return "", errors.New("the path must be inside the project")
	}
	_, abs, err := projectPath(root, rel)
	if err != nil {
		return "", errors.New("the path must be inside the project")
	}
	return abs, nil
}

// gameTestLimit is how long one game_test call may run in all: the files
// run one after the other and the call has no timeout argument.
var gameTestLimit = 10 * time.Minute

// Longer tests (max_frames above the default) get more time: each frame past
// gametest.DefaultMaxFrames adds gameTestPerFrame, and the whole call never
// runs longer than gameTestCeiling. VICE in warp does far more than the 200
// frames a second this allows for.
const (
	gameTestPerFrame = 5 * time.Millisecond
	gameTestCeiling  = time.Hour
)

// gameTestDeadline is the time the call may take for these files: gameTestLimit
// plus the extra time of the long ones (a file that does not parse adds none).
func gameTestDeadline(root string, files []string, maxBytes int) time.Duration {
	d := gameTestLimit
	for _, rel := range files {
		_, abs, err := projectPath(root, rel)
		if err != nil {
			continue
		}
		data, err := fsutil.ReadCapped(abs, int64(maxBytes))
		if err != nil {
			continue
		}
		t, err := gametest.ParseMax(data, maxBytes)
		if err != nil {
			continue
		}
		if over := t.LastFrame() - gametest.DefaultMaxFrames; over > 0 {
			d += time.Duration(over) * gameTestPerFrame
		}
	}
	return min(d, max(gameTestCeiling, gameTestLimit))
}

var toolGameTest = &tool{
	name: "game_test", title: "Run the game tests",
	description: "Build the target and replay the recorded-input game tests (tests/*.gametest.toml) in VICE, one after the " +
		"other, as Run 6502 Tests does in the IDE (same replay, caps and results): C64 PRG or cartridge (.crt) targets (a cartridge: frames count from the reset), VICE from the settings, " +
		"no sound. Returns passed and failed counts and one row per file with the frames, assertions, failed_asserts (all failed; failures lists the first 256 and failures_truncated says it was cut) and each failed " +
		"assertion (frame, what, got, want). Each file is run on the target it names with `target` (built once per target), " +
		"else on the target of the call or the first. Assertions compare mem (an address or a label) with eq, ne, ge, le or between, " +
		"size 1, 2 or 4 bytes; [[poke]] steps write memory before a frame's assertions, [[read]] steps (frame, mem, length) return bytes as reads (address, hex, and word for 2 bytes); " +
		"[[input]] steps set joy1, joy2, type or drive8 = \"off\"/\"on\" (switch drive 8 off or back on at the frame, to test a load that breaks off); " +
		"[[screenshot]] steps (frame, path) save the display as a PNG at the frame, in a path below build/ (default build/gametest/NAME-fFRAME.png) and return it as screenshots (frame, path). " +
		"A test runs 60000 frames at most (20 minutes of PAL) unless its file sets max_frames = N at the top (up to 216000, one hour of NTSC; a 30 minute soak is 90225 frames PAL, 107687 NTSC). " +
		"A program must not be running (call stop first). Takes a few seconds a test; the whole call stops after 10 minutes (plus 5 ms for each frame beyond 60000 in the files, at most 1 hour) with timed_out true and the rows done so far.",
	schema: obj(map[string]any{
		"target":      strProp("Target name. Default: the target each test file names with `target`, else the first target. A file that names another target is an error row.", 100),
		"pattern":     strProp("Run only the files whose name contains this text (any case).", 200),
		"profile":     profileProp,
		"vicii_model": viciiModelProp,
		"disk8":       strProp(disk8Doc+" In a game test the disk is a fresh copy for every test file, so a program that writes to it does not change the project's image or the next test.", project.MaxDisk8Len),
		"drive8":      enumProp("\"none\" starts the machine without drive 8. Replaces the targets' disk8 and drive8 keys, as disk8 does; cannot go with disk8.", "none"),
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target     string `json:"target"`
			Pattern    string `json:"pattern"`
			Profile    string `json:"profile"`
			VICIIModel string `json:"vicii_model"`
			Disk8      string `json:"disk8"`
			Drive8     string `json:"drive8"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		drive8, err := ide.ParseDrive8(a.Drive8)
		if err != nil {
			return errResult(err.Error())
		}
		if a.Disk8 != "" && drive8 != "" {
			return errResult(`disk8 and drive8 "none" exclude each other.`)
		}
		ask := ide.DriveSpec{Disk8: a.Disk8, Drive8: drive8}
		model, _, msg := parseVICIIModel(a.VICIIModel, "")
		if msg != "" {
			return errResult(msg)
		}
		ws, r := s.openWith(ctx, a.Target)
		if r != nil {
			return r
		}
		if r := setProfile(ws, a.Profile); r != nil {
			return r
		}
		ctl := s.controller()
		if st := ctl.Status(); st.Busy || st.Running {
			return errResult("A program is running or being built. Call stop first: the game tests start VICE themselves.")
		}
		p := ws.Project()
		files := gameTestFiles(p.Root, a.Pattern)
		if len(files) == 0 {
			return okResult(map[string]any{"passed": 0, "failed": 0, "tests": []gameRow{}, "message": "No tests/*.gametest.toml files (record one in PageZero with Build > Record Game Test)."})
		}
		mach, ok := p.MachineProfile()
		if !ok {
			return errResult("The project names no machine PageZero knows.")
		}
		env, caps, err := ctl.GameTestEnv(mach)
		if err != nil {
			if errors.Is(err, ide.ErrGameTestMachine) {
				return errResult("Game tests run on the C64 only.")
			}
			return errResult("Cannot start VICE for the game tests: " + cli.OneLine(err.Error(), 300))
		}
		env.WorkDir = p.Root
		env.NoHostKeys = true // a tool's replay takes no keys from the person at the keyboard
		if model != "" {
			env.VICIIModel = model
			env.NTSC = vice.VICIIModelNTSC(model)
		}
		// Each target is built once, when the first file that needs it comes.
		// A file's own `target` picks its target; a file without one gets the
		// target of the call (the first one when the call names none).
		progs := map[string]*gameProg{}
		var buildFail *toolResult
		var buildInfo map[string]any // set with buildFail when a target does not build
		prog := func(target string) (*gameProg, string) {
			if g, ok := progs[target]; ok {
				return g, ""
			}
			w := ws
			if target != ws.Target() {
				var r *toolResult
				if w, r = s.openWith(ctx, target); r != nil {
					return nil, "Cannot use target " + target + ": " + cli.OneLine(r.text, 300)
				}
			}
			doc := w.Build(false)
			if ctx.Err() != nil {
				buildFail = errResult("Cancelled.")
				return nil, ""
			}
			if !doc.OK {
				buildInfo = map[string]any{"built": false, "target": target, "problems": doc.Problems}
				buildFail = okResult(buildInfo)
				buildFail.isError = true
				return nil, ""
			}
			ext := strings.ToLower(filepath.Ext(doc.Output))
			if ext != ".prg" && ext != ".crt" {
				return nil, "Game tests need a PRG or a cartridge (.crt); target " + target + " builds " + filepath.Ext(doc.Output) + "."
			}
			_, progAbs, err := projectPath(p.Root, doc.Output)
			if err != nil {
				return nil, "The program of target " + target + " is not in the project folder."
			}
			g := &gameProg{labels: gametest.InfoLabels(doc.Debug)}
			if ext == ".crt" {
				if len(ide.PreloadSpecs(p, target, nil)) > 0 {
					return nil, "Target " + target + ": preload does not apply to a cartridge."
				}
				st, err := os.Stat(progAbs)
				if err != nil || !st.Mode().IsRegular() {
					return nil, "Cannot read the cartridge of target " + target + "."
				}
				g.cart = progAbs
			} else {
				prg, err := fsutil.ReadCapped(progAbs, maxGamePRG)
				if err != nil {
					return nil, "Cannot read the program of target " + target + ": " + cli.OneLine(err.Error(), 200)
				}
				blocks, pr := s.targetPreload(ctx, p, target, doc.Output)
				if pr != nil {
					return nil, "Target " + target + ": " + pr.text
				}
				g.prg, g.preload = prg, blocks
			}
			d8, dr := s.targetDrive8(ctx, p, target, ask, doc.Output)
			if dr != nil {
				return nil, "Target " + target + ": " + dr.text
			}
			g.drive = d8
			progs[target] = g
			return g, ""
		}
		rows := make([]gameRow, 0, len(files))
		pass, fail := 0, 0
		deadline := gameTestDeadline(p.Root, files, caps.FileBytes())
		tctx, cancel := context.WithTimeout(ctx, deadline)
		defer cancel()
		timedOut := false
		began := time.Now()
		for _, rel := range files {
			if ctx.Err() != nil {
				return errResult("Cancelled.")
			}
			if tctx.Err() != nil {
				timedOut = true // the rows so far are the answer
				break
			}
			row := runGameFile(tctx, env, p.Root, rel, ws.Target(), a.Target, prog, caps.Frames(), caps.FileBytes())
			if buildFail != nil {
				if buildInfo == nil || len(rows) == 0 {
					return buildFail
				}
				// keep the rows already run, and add the failed build as a row
				row.Error = cli.OneLine(rel+": target "+strconv.Quote(fmt.Sprint(buildInfo["target"]))+" does not build; see problems.", 300)
				rows = append(rows, row)
				out := map[string]any{"passed": pass, "failed": fail + 1, "tests": rows,
					"built": false, "target": buildInfo["target"], "problems": buildInfo["problems"],
					"duration_ms": time.Since(began).Milliseconds()}
				r := okResult(out)
				r.isError = true
				return r
			}
			if row.Passed {
				pass++
			} else {
				fail++
			}
			rows = append(rows, row)
		}
		out := map[string]any{"passed": pass, "failed": fail, "tests": rows, "duration_ms": time.Since(began).Milliseconds()}
		if timedOut || ctx.Err() == nil && tctx.Err() != nil {
			out["timed_out"] = true
			out["message"] = "The game tests ran out of time (" + deadline.String() + "); the rows are the files done so far."
		}
		return okResult(out)
	},
}

// gameProg is a built target: its program and its labels.
type gameProg struct {
	prg []byte
	// cart is the absolute path of the .crt of a cartridge target (prg is
	// nil then); drive is the disk8 and drive8 of the run.
	cart   string
	drive  ide.Drive8
	labels gametest.Labels
	// preload is what the target's `preload` key puts into RAM before the
	// program is loaded.
	preload []preload.Block
}

// runGameFile replays one test file.
// def is the target of the project's workspace (the call's, or the first); asked is the target
// the call named ("" for none). A file's `target` is built and used; one that
// differs from a target the call named is an error row, not a silent switch.
func runGameFile(ctx context.Context, env gametest.Env, root, rel, def, asked string, prog func(target string) (*gameProg, string), maxFrames, maxBytes int) (row gameRow) {
	row = gameRow{File: rel, Name: strings.TrimSuffix(filepath.Base(rel), gametest.Suffix)}
	start := time.Now()
	defer func() { row.MS = time.Since(start).Milliseconds() }()
	_, abs, err := projectPath(root, rel)
	var data []byte
	if err == nil {
		data, err = fsutil.ReadCapped(abs, int64(maxBytes))
	}
	var t *gametest.Test
	if err == nil {
		t, err = gametest.ParseMax(data, maxBytes)
	}
	if err != nil {
		row.Error = cli.OneLine(rel+": "+err.Error(), 300)
		return row
	}
	if t.Name != "" {
		row.Name = cli.OneLine(t.Name, 100)
	}
	target := def
	if t.Target != "" {
		if asked != "" && t.Target != asked {
			row.Error = cli.OneLine(rel+": target "+strconv.Quote(t.Target)+" differs from the target of the call, "+strconv.Quote(asked)+". Leave out `target` in the call to build each file's own target.", 300)
			return row
		}
		target = t.Target
	}
	g, why := prog(target)
	if g == nil {
		row.Error = why
		return row
	}
	if err := t.Resolve(g.labels); err != nil {
		row.Error = cli.OneLine(rel+": "+err.Error(), 300)
		return row
	}
	if t.Snapshot != "" {
		sp, err := snapshotPath(root, t.Snapshot)
		if err != nil {
			row.Error = err.Error()
			return row
		}
		t.Snapshot = sp
	}
	env.Preload = g.preload
	env.Cartridge, env.NoDrive8 = g.cart, g.drive.None
	if g.drive.Path != "" {
		dst, cleanup, err := copyDisk(g.drive.Path)
		if err != nil {
			row.Error = cli.OneLine(rel+": cannot copy the disk of disk8: "+err.Error(), 300)
			return row
		}
		defer cleanup()
		env.Disk8 = dst
	}
	t.ShotRoot, t.ShotName = root, gametest.ShotNameOf(rel)
	res, err := gametest.Run(ctx, env, g.prg, t, maxFrames)
	for _, sh := range res.Shots {
		row.Shots = append(row.Shots, gameShot{Frame: sh.Frame, Path: sh.Path})
	}
	if err == nil {
		err = res.Err
	}
	if err != nil {
		row.Error = cli.OneLine(err.Error(), 300)
		return row
	}
	row.Frames, row.Asserts = res.Frames, res.Asserts
	for _, r := range res.Reads {
		g := gameRead{Frame: r.Frame, Mem: r.Mem, Address: fmt.Sprintf("$%04X", r.Addr), Hex: r.Hex}
		if r.Word >= 0 {
			w := r.Word
			g.Word = &w
		}
		row.Reads = append(row.Reads, g)
	}
	row.addFailures(res)
	return row
}

// addFailures copies the failures of a replay into the row.
func (row *gameRow) addFailures(res gametest.Result) {
	for _, f := range res.Failures {
		row.Fails = append(row.Fails, gameFailure{Frame: f.Frame, What: cli.OneLine(f.What, 200), Got: cli.OneLine(f.Got, 300), Want: cli.OneLine(f.Want, 300)})
	}
	row.FailedAsserts, row.FailuresTruncated = res.Failed, res.Truncated()
	row.Passed = res.OK()
}
