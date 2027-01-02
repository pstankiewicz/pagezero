package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"pagezero/internal/gametest"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice/binmon"
)

// The recorded-input game tests (package gametest). Run 6502 Tests also
// replays every tests/*.gametest.toml of the project in VICE and lists one
// row per test in the Problems panel (passed: info; failed: one error row per
// failed assertion, with the frame and the difference). Record Game starts
// the built program in VICE and records the play until Stop Recording, then
// writes the test file.

// gameTestState is the state of the game tests.
type gameTestState struct {
	probs   []problems.Problem // the last results
	running bool
	cancel  context.CancelFunc
	rec     *gameRec // the recording in progress
	// recBuild: Record Game is waiting for its build, which started after
	// the status number recSeq.
	recBuild bool
	recSeq   uint64
	// probe is passed to the recording (gametest.Env.Probe); tests only.
	probe func(ctx context.Context, c *binmon.Client, frame int)
}

// gameRec is a recording in progress.
type gameRec struct {
	stop    chan struct{}
	capture chan struct{}
	once    sync.Once
}

func (r *gameRec) end() { r.once.Do(func() { close(r.stop) }) }

// gameTestDir is the folder of the test files, in the project.
const gameTestDir = "tests"

func (s *state) registerGameTestCommands() {
	s.disp.On(ide.CmdGameTestRecord, s.recordGame)
	s.disp.On(ide.CmdGameTestStop, func() {
		if s.gt.rec != nil {
			s.gt.rec.end()
			s.status = s.tr.T("gt_rec_stopping")
		}
	})
	s.disp.On(ide.CmdGameTestAddAssert, func() {
		if s.gt.rec == nil {
			return
		}
		select {
		case s.gt.rec.capture <- struct{}{}:
		default: // one is already waiting for the next frame
		}
		s.status = s.tr.T("gt_assert_added")
	})
}

// gameTestFiles lists the test files of a project folder, in name order.
func gameTestFiles(root string) []string {
	ents, err := os.ReadDir(filepath.Join(root, gameTestDir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), gametest.Suffix) && len(out) < 200 {
			out = append(out, gameTestDir+"/"+e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// gameProgram returns the PRG of the last successful build.
func (s *state) gameProgram() (path string, ok bool) {
	res := s.ctl.Status().Result
	if res == nil || !res.OK || res.Output == "" || !strings.EqualFold(filepath.Ext(res.Output), ".prg") {
		return "", false
	}
	return res.Output, true
}

// runGameTests replays the game tests of the project in the background.
// Nothing happens (and nothing is said) for a project without test files.
func (s *state) runGameTests() {
	p := s.ws.Project
	if p == nil || s.gt.running {
		return
	}
	files := gameTestFiles(p.Root)
	if len(files) == 0 {
		return
	}
	mach, ok := p.MachineProfile()
	if !ok {
		return
	}
	env, caps, err := s.ctl.GameTestEnv(mach)
	if err != nil {
		s.gt.probs = []problems.Problem{gameProblem("", toolchain.Error, "gt_err", "", s.osErrText(err))}
		s.lspRefreshDiags()
		return
	}
	prgPath, ok := s.gameProgram()
	built := gameBuilt{}
	if res := s.ctl.Status().Result; ok && res != nil {
		built = gameBuilt{target: res.Target, labels: gametest.InfoLabels(res.Debug)}
	}
	if !ok {
		s.status = s.tr.T("gt_build_first")
		return
	}
	env.WorkDir = p.Root
	ctx, cancel := context.WithCancel(context.Background())
	s.gt.running, s.gt.cancel = true, cancel
	root := p.Root
	// The job runs off the UI goroutine; it gets a copy that only knows the
	// language of this moment.
	cp := &state{tr: s.tr}
	errText := cp.preloadErrText
	ctl := s.ctl
	s.bg(func() func() {
		// The `preload` key of the target applies to its game tests too.
		blocks, err := ctl.GamePreload(ctx, p, built.target, prgPath)
		if err != nil {
			return func() {
				cancel()
				s.gt.running, s.gt.cancel = false, nil
				s.gt.probs = []problems.Problem{gameProblem("", toolchain.Error, "gt_err", "", errText(err))}
				s.tut.testFails++
				s.lspRefreshDiags()
				s.panel.visible = true
				s.status = s.tr.TF("gt_done", map[string]any{"Pass": 0, "Fail": 1})
			}
		}
		env.Preload = blocks
		probs, pass, fail := runGameTestJob(ctx, env, root, prgPath, files, caps.Frames(), caps.FileBytes(), errText, built)
		return func() {
			cancel()
			s.gt.running, s.gt.cancel = false, nil
			s.gt.probs = probs
			if fail > 0 {
				s.tut.testFails++
			} else if pass > 0 {
				s.tut.testPasses++
			}
			s.lspRefreshDiags()
			s.panel.visible = true
			s.status = s.tr.TF("gt_done", map[string]any{"Pass": pass, "Fail": fail})
		}
	})
}

// gameBuilt describes the build the tests run on: its target (a test that
// names another target is refused) and its labels (for mem = "label").
type gameBuilt struct {
	target string
	labels gametest.Labels
}

// runGameTestJob replays the files one after the other. errText gives the
// reason of a failure in the UI language (it is called from the job).
func runGameTestJob(ctx context.Context, env gametest.Env, root, prgPath string, files []string, maxFrames, maxBytes int, errText func(error) string, built gameBuilt) (probs []problems.Problem, pass, fail int) {
	prg, err := readCapped(prgPath, maxTestPRG)
	if err != nil {
		return []problems.Problem{gameProblem("", toolchain.Error, "gt_err", "", errText(err))}, 0, 1
	}
	for _, rel := range files {
		if ctx.Err() != nil {
			break
		}
		data, err := readCapped(filepath.Join(root, filepath.FromSlash(rel)), int64(maxBytes))
		var t *gametest.Test
		if err == nil {
			t, err = gametest.ParseMax(data, maxBytes)
		}
		if err != nil {
			probs = append(probs, gameProblem(rel, toolchain.Error, "gt_err", rel, errText(err)))
			fail++
			continue
		}
		name := t.Name
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(rel), gametest.Suffix)
		}
		if t.Target != "" && built.target != "" && t.Target != built.target {
			probs = append(probs, gameProblem(rel, toolchain.Error, "gt_target", name, t.Target, built.target))
			fail++
			continue
		}
		if err := t.Resolve(built.labels); err != nil {
			probs = append(probs, gameProblem(rel, toolchain.Error, "gt_err", name, errText(err)))
			fail++
			continue
		}
		if t.Snapshot != "" {
			// A snapshot is a file of the project; the path never leaves it.
			sp, err := safeProjectPath(root, t.Snapshot)
			if err != nil {
				probs = append(probs, gameProblem(rel, toolchain.Error, "gt_err", name, errText(err)))
				fail++
				continue
			}
			t.Snapshot = sp
		}
		start := time.Now()
		t.ShotRoot, t.ShotName = root, gametest.ShotNameOf(rel)
		res, err := gametest.Run(ctx, env, prg, t, maxFrames)
		for _, sh := range res.Shots {
			probs = append(probs, gameProblem(rel, toolchain.Info, "gt_shot", name, strconv.Itoa(sh.Frame), sh.Path))
		}
		if err == nil {
			err = res.Err
		}
		switch {
		case err != nil:
			probs = append(probs, gameProblem(rel, toolchain.Error, "gt_err", name, errText(err)))
			fail++
		case res.Failed > 0 || len(res.Failures) > 0:
			fail++
			for _, f := range res.Failures {
				probs = append(probs, gameProblem(rel, toolchain.Error, "gt_fail", name,
					strconv.Itoa(f.Frame), f.What, f.Got, f.Want))
			}
			if res.Truncated() {
				probs = append(probs, gameProblem(rel, toolchain.Error, "gt_more", name, strconv.Itoa(res.Failed-len(res.Failures))))
			}
		default:
			pass++
			probs = append(probs, gameProblem(rel, toolchain.Info, "gt_pass", name,
				strconv.Itoa(res.Frames), strconv.Itoa(res.Asserts), time.Since(start).Round(time.Millisecond).String()))
		}
	}
	return probs, pass, fail
}

// safeProjectPath resolves a path written in a test file inside the project.
func safeProjectPath(root, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, ":") {
		return "", errors.New("the path must be inside the project")
	}
	p := filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(rel, `\`, "/")))
	back, err := filepath.Rel(root, p)
	if err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", errors.New("the path must be inside the project")
	}
	return p, nil
}

// gameProblem makes a row; Message is the English text for logs and tests.
func gameProblem(file string, sev toolchain.Severity, key string, args ...string) problems.Problem {
	p := problems.Problem{File: file, Line: 1, Col: 1, Severity: sev, Tool: "game test", Key: key, Arg: toolchain.PackArgs(args)}
	p.Message = "game test " + key + ": " + strings.Join(args, " ")
	return p
}

// gameTestMessage translates a game test row; ok is false for other rows.
func (s *state) gameTestMessage(p problems.Problem) (string, bool) {
	if !strings.HasPrefix(p.Key, "gt_") {
		return "", false
	}
	a := p.ArgList()
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	switch p.Key {
	case "gt_pass":
		return s.tr.TF("gt_pass", map[string]any{"Name": arg(0), "Frames": arg(1), "Asserts": arg(2), "Time": arg(3)}), true
	case "gt_fail":
		return s.tr.TF("gt_fail", map[string]any{"Name": arg(0), "Frame": arg(1), "What": arg(2), "Got": arg(3), "Want": arg(4)}), true
	case "gt_more":
		return s.tr.TF("gt_more", map[string]any{"Name": arg(0), "More": arg(1)}), true
	case "gt_err":
		return s.tr.TF("gt_err", map[string]any{"Name": arg(0), "Err": arg(1)}), true
	case "gt_shot":
		return s.tr.TF("gt_shot", map[string]any{"Name": arg(0), "Frame": arg(1), "Path": arg(2)}), true
	case "gt_target":
		return s.tr.TF("gt_target", map[string]any{"Name": arg(0), "Target": arg(1), "Built": arg(2)}), true
	}
	return "", false
}

// recordGame builds the project, as Run does, and then starts the program
// in VICE and records the play (startRecording, from gameTestPoll once the
// build is done). Every refusal says why in the status bar.
func (s *state) recordGame() {
	p := s.ws.Project
	switch {
	case p == nil:
		s.status = s.tr.T("gt_no_project")
		return
	case s.gt.rec != nil:
		s.status = s.tr.T("gt_recording")
		return
	case s.gt.recBuild:
		s.status = s.tr.T("gt_rec_building")
		return
	case s.gt.running:
		s.status = s.tr.T("t65_running")
		return
	}
	mach, ok := p.MachineProfile()
	if !ok || !mach.IsC64() {
		s.status = s.tr.T("gt_c64_only")
		return
	}
	// The build's outcome is the first status after this one that is not
	// busy (gameTestPoll); a build that did not start left the status as
	// it was and said why.
	before := s.ctl.Status().Seq
	s.gt.recBuild, s.gt.recSeq = true, before
	s.startJob(jobBuild)
	if s.gt.recBuild && s.ctl.Status().Seq == before {
		s.gt.recBuild = false
	}
}

// gameTestPoll follows the controller for the game tests; poll calls it
// after it put the controller's status into the status bar.
func (s *state) gameTestPoll(st ide.Status) {
	switch {
	case s.gt.recBuild:
		if st.Busy || st.Seq <= s.gt.recSeq {
			return
		}
		switch st.Kind {
		case ide.KindBuilt:
			s.gt.recBuild = false
			s.startRecording()
		case ide.KindBuildFailed, ide.KindError, ide.KindCancelled:
			// The status bar and the Problems panel show the build's errors.
			s.gt.recBuild = false
			s.status = s.tr.TF("gt_rec_build_failed", map[string]any{"Status": s.status})
		}
	case s.gt.rec != nil && st.Kind == ide.KindStopped:
		// The IDE's emulator was stopped for the recording.
		s.status = s.tr.T("gt_recording")
	}
}

// startRecording starts the program of the build that just finished in
// VICE and records the play until Stop Recording.
func (s *state) startRecording() {
	p := s.ws.Project
	if p == nil {
		return
	}
	mach, ok := p.MachineProfile()
	if !ok {
		s.status = s.tr.T("gt_c64_only")
		return
	}
	env, caps, err := s.ctl.GameTestEnv(mach)
	if err != nil {
		if errors.Is(err, ide.ErrGameTestMachine) {
			s.status = s.tr.T("gt_c64_only")
		} else {
			s.status = s.tr.TF("gt_cannot", map[string]any{"Err": s.errText(err)})
		}
		return
	}
	prgPath, ok := s.gameProgram()
	if !ok {
		s.status = s.tr.T("gt_need_prg")
		return
	}
	prg, err := readCapped(prgPath, maxTestPRG)
	if err != nil {
		s.status = s.tr.TF("gt_cannot", map[string]any{"Err": s.errText(err)})
		return
	}
	// The recording needs an emulator of its own: one the IDE started (a
	// run kept for reuse, a debug session) is stopped first; the launch
	// waits for it to end.
	if s.ctl.SessionRunning() {
		s.ctl.Stop()
	}
	env.WorkDir, env.Probe = p.Root, s.gt.probe
	rec := &gameRec{stop: make(chan struct{}), capture: make(chan struct{}, 1)}
	s.gt.rec = rec
	s.status = s.tr.T("gt_recording")
	root, target := p.Root, s.ctl.Status().Target
	ctl, cp := s.ctl, &state{tr: s.tr}
	s.bg(func() func() {
		ctx := context.Background()
		// Record on what a replay has: the target's `preload` key too.
		blocks, err := ctl.GamePreload(ctx, p, target, prgPath)
		var t *gametest.Test
		if err == nil {
			env.Preload = blocks
			t, err = gametest.RecordSession(ctx, env, prg, gametest.Test{Target: target}, caps.Frames(), rec.stop, rec.capture, nil)
		}
		rec.end()
		var rel string
		if t != nil && (err == nil || len(t.Inputs) > 0) {
			var werr error
			if rel, werr = writeRecordedTest(root, t); werr != nil && err == nil {
				err = werr
			}
		}
		return func() {
			s.gt.rec = nil
			switch {
			case rel == "":
				s.status = s.tr.TF("gt_cannot", map[string]any{"Err": cp.preloadErrText(err)})
			default:
				s.status = s.tr.TF("gt_recorded", map[string]any{"Path": rel, "Frames": t.Frames})
				s.openPath(filepath.Join(root, filepath.FromSlash(rel)))
				s.notifyWritten(filepath.Join(root, filepath.FromSlash(rel)), true)
			}
		}
	})
}

// writeRecordedTest writes the test as tests/play.gametest.toml, or play-2,
// play-3 and so on when the name is taken. It returns the path in the
// project.
func writeRecordedTest(root string, t *gametest.Test) (string, error) {
	data, err := t.Write()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, gameTestDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for i := 1; i < 1000; i++ {
		name := "play"
		if i > 1 {
			name = fmt.Sprintf("play-%d", i)
		}
		f, err := os.OpenFile(filepath.Join(dir, name+gametest.Suffix), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		return gameTestDir + "/" + name + gametest.Suffix, werr
	}
	return "", errors.New("too many recorded tests")
}

// preloadErrText is the reason a game test could not run, in the UI's
// language: a preload error of the target is worded by PageZero.
func (s *state) preloadErrText(err error) string {
	var k *toolchain.Keyed
	if errors.As(err, &k) {
		if m, ok := s.preloadMessage(k.Key, strings.Split(k.Arg, toolchain.ArgSep)); ok {
			return m
		}
	}
	return s.osErrText(err)
}
