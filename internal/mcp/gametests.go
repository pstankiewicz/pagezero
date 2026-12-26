package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/fsutil"
	"pagezero/internal/gametest"
	"pagezero/internal/ide"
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
	MS      int64         `json:"duration_ms"`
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

var toolGameTest = &tool{
	name: "game_test", title: "Run the game tests",
	description: "Build the target and replay the recorded-input game tests (tests/*.gametest.toml) in VICE, one after the " +
		"other, as Run 6502 Tests does in the IDE (same replay, caps and results): C64 programs only, VICE from the settings, " +
		"no sound. Returns passed and failed counts and one row per file with the frames, assertions and each failed " +
		"assertion (frame, what, got, want). A program must not be running (call stop first). Takes a few seconds a test; the whole call stops after 10 minutes with timed_out true and the rows done so far.",
	schema: obj(map[string]any{
		"target":  strProp("Target name. Default: the first target.", 100),
		"pattern": strProp("Run only the files whose name contains this text (any case).", 200),
		"profile": profileProp,
	}),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Target  string `json:"target"`
			Pattern string `json:"pattern"`
			Profile string `json:"profile"`
		}
		if r := decode(args, &a); r != nil {
			return r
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
		doc := ws.Build(false)
		if ctx.Err() != nil {
			return errResult("Cancelled.")
		}
		if !doc.OK {
			res := okResult(map[string]any{"built": false, "problems": doc.Problems})
			res.isError = true
			return res
		}
		if !strings.EqualFold(filepath.Ext(doc.Output), ".prg") {
			return errResult("Game tests need a PRG program; this target builds " + filepath.Ext(doc.Output) + ".")
		}
		_, prgAbs, err := projectPath(p.Root, doc.Output)
		if err != nil {
			return errResult("The program is not in the project folder.")
		}
		prg, err := fsutil.ReadCapped(prgAbs, maxGamePRG)
		if err != nil {
			return errResult("Cannot read the program: " + cli.OneLine(err.Error(), 200))
		}
		env.WorkDir = p.Root
		rows := make([]gameRow, 0, len(files))
		pass, fail := 0, 0
		tctx, cancel := context.WithTimeout(ctx, gameTestLimit)
		defer cancel()
		timedOut := false
		for _, rel := range files {
			if ctx.Err() != nil {
				return errResult("Cancelled.")
			}
			if tctx.Err() != nil {
				timedOut = true // the rows so far are the answer
				break
			}
			row := runGameFile(tctx, env, p.Root, rel, prg, caps.Frames(), caps.FileBytes())
			if row.Passed {
				pass++
			} else {
				fail++
			}
			rows = append(rows, row)
		}
		out := map[string]any{"passed": pass, "failed": fail, "tests": rows}
		if timedOut || ctx.Err() == nil && tctx.Err() != nil {
			out["timed_out"] = true
			out["message"] = "The game tests ran out of time (" + gameTestLimit.String() + "); the rows are the files done so far."
		}
		return okResult(out)
	},
}

// runGameFile replays one test file.
func runGameFile(ctx context.Context, env gametest.Env, root, rel string, prg []byte, maxFrames, maxBytes int) gameRow {
	row := gameRow{File: rel, Name: strings.TrimSuffix(filepath.Base(rel), gametest.Suffix)}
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
		row.Error = cli.OneLine(err.Error(), 300)
		return row
	}
	if t.Name != "" {
		row.Name = cli.OneLine(t.Name, 100)
	}
	if t.Snapshot != "" {
		sp, err := snapshotPath(root, t.Snapshot)
		if err != nil {
			row.Error = err.Error()
			return row
		}
		t.Snapshot = sp
	}
	res, err := gametest.Run(ctx, env, prg, t, maxFrames)
	if err == nil {
		err = res.Err
	}
	if err != nil {
		row.Error = cli.OneLine(err.Error(), 300)
		return row
	}
	row.Frames, row.Asserts = res.Frames, res.Asserts
	for _, f := range res.Failures {
		row.Fails = append(row.Fails, gameFailure{Frame: f.Frame, What: cli.OneLine(f.What, 200), Got: cli.OneLine(f.Got, 300), Want: cli.OneLine(f.Want, 300)})
	}
	row.Passed = len(res.Failures) == 0
	return row
}
