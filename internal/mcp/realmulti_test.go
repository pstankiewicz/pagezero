package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/vice"
)

// procServer is one `pagezero mcp` process driven over its stdin and stdout.
type procServer struct {
	t    *testing.T
	name string
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	next int
}

func (p *procServer) call(method string, params any) (json.RawMessage, error) {
	p.next++
	b, _ := json.Marshal(params)
	line := `{"jsonrpc":"2.0","id":` + strconv.Itoa(p.next) + `,"method":"` + method + `","params":` + string(b) + "}\n"
	if _, err := io.WriteString(p.in, line); err != nil {
		return nil, err
	}
	type answer struct {
		line []byte
		err  error
	}
	ch := make(chan answer, 1)
	go func() {
		l, err := p.out.ReadBytes('\n')
		ch <- answer{l, err}
	}()
	select {
	case a := <-ch:
		if a.err != nil {
			return nil, a.err
		}
		var x resp
		if err := json.Unmarshal(a.line, &x); err != nil {
			return nil, fmt.Errorf("bad output %q", a.line)
		}
		if x.Error != nil {
			return nil, fmt.Errorf("%s: protocol error %+v", method, x.Error)
		}
		return x.Result, nil
	case <-time.After(3 * time.Minute):
		return nil, fmt.Errorf("%s: no answer", method)
	}
}

// tool calls a tool; a tool error comes back as an error with its text.
func (p *procServer) tool(name string, args any) (map[string]any, error) {
	raw, err := p.call("tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	var m struct {
		Content           []struct{ Text string } `json:"content"`
		StructuredContent map[string]any          `json:"structuredContent"`
		IsError           bool                    `json:"isError"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Content) != 1 {
		return nil, fmt.Errorf("%s: bad result %s", name, raw)
	}
	if m.IsError {
		return m.StructuredContent, fmt.Errorf("%s: %s", name, m.Content[0].Text)
	}
	return m.StructuredContent, nil
}

// TestRealMultiServerPauseRead is the beta report: several `pagezero mcp`
// servers on the same project folder, each running its own target in a warp
// VICE, drive pause, read_memory and resume at the same time. The warp
// emulators are the load. Every read after a pause must work in every
// server: before the fix a monitor call that started after its deadline
// closed the monitor connection, and the server closed its VICE ("no
// emulator is running"), and a pause could be taken before a resume still on
// its way.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/mcp/ -run TestRealMultiServer -v
func TestRealMultiServerPauseRead(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	if testing.Short() {
		t.Skip("builds the program")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the settings folder is moved through HOME")
	}
	viceExe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	viceExe, _ = filepath.Abs(viceExe)
	servers, rounds := 4, 30
	if n, err := strconv.Atoi(os.Getenv("PAGEZERO_MULTI_SERVERS")); err == nil && n >= 2 && n <= 8 {
		servers = n
	}
	if n, err := strconv.Atoi(os.Getenv("PAGEZERO_MULTI_ROUNDS")); err == nil && n >= 1 && n <= 1000 {
		rounds = n
	}

	// PAGEZERO_MULTI_EXE runs another build (an older one, to see the bug).
	exe := os.Getenv("PAGEZERO_MULTI_EXE")
	if exe == "" {
		exe = filepath.Join(t.TempDir(), "pagezero")
		if out, err := exec.Command("go", "build", "-o", exe, "pagezero/cmd/pagezero").CombinedOutput(); err != nil {
			t.Skipf("the program does not build here: %v\n%s", err, out)
		}
	}

	// One project, one target per server.
	var toml strings.Builder
	toml.WriteString("name = \"multi\"\n")
	files := map[string]string{}
	// Half BASIC, half machine code that spends its time in the KERNAL: the
	// stop reports of both read memory (the ROM routine, the BASIC line).
	for i := range servers {
		if i%2 == 0 {
			fmt.Fprintf(&toml, "[[targets]]\nname = \"t%d\"\nsources = [\"src/t%d.bas\"]\n", i, i)
			files[fmt.Sprintf("src/t%d.bas", i)] = fmt.Sprintf("10 poke 49152,%d\n20 a=a+1:goto 20\n", i+1)
			continue
		}
		fmt.Fprintf(&toml, "[[targets]]\nname = \"t%d\"\nsources = [\"src/t%d.asm\"]\n", i, i)
		files[fmt.Sprintf("src/t%d.asm", i)] = fmt.Sprintf(`* = $0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
        lda #%d
        sta $c000
loop    inc $c001
        jsr $ffe4
        jmp loop
`, i+1)
	}
	files["pagezero.toml"] = toml.String()
	root := mkProject(t, files)
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}

	// A private HOME holds the settings: the project is trusted and VICE is
	// the one on PATH. The user's own settings are never read.
	home := t.TempDir()
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	userHome, _ := os.UserHomeDir()
	rel, err := filepath.Rel(userHome, cfgDir)
	if err != nil || strings.HasPrefix(rel, "..") {
		t.Skip("the config folder is not under HOME")
	}
	setPath := filepath.Join(home, rel, "pagezero", "settings.toml")
	if err := os.MkdirAll(filepath.Dir(setPath), 0o755); err != nil {
		t.Fatal(err)
	}
	set := fmt.Sprintf("[trust]\nfolders = [%q]\n[vice]\nc64 = %q\n", root, viceExe)
	if err := os.WriteFile(setPath, []byte(set), 0o644); err != nil {
		t.Fatal(err)
	}

	procs := make([]*procServer, servers)
	for i := range procs {
		cmd := exec.Command(exe, "mcp", root)
		env := []string{"HOME=" + home}
		for _, e := range os.Environ() {
			if !strings.HasPrefix(e, "HOME=") {
				env = append(env, e)
			}
		}
		cmd.Env = env
		var stderr strings.Builder
		cmd.Stderr = &lockedWriter{w: &stderr}
		in, _ := cmd.StdinPipe()
		out, _ := cmd.StdoutPipe()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		p := &procServer{t: t, name: fmt.Sprintf("t%d", i), cmd: cmd, in: in, out: bufio.NewReader(out)}
		procs[i] = p
		t.Cleanup(func() {
			in.Close() // the server ends and closes its VICE
			done := make(chan struct{})
			go func() { _ = cmd.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(30 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				t.Errorf("server %s did not end; stderr:\n%s", p.name, stderr.String())
			}
		})
		if _, err := p.call("initialize", map[string]any{"protocolVersion": "2025-06-18"}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(in, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"); err != nil {
			t.Fatal(err)
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, servers)
	slowest := make([]time.Duration, servers)
	for i, p := range procs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slowest[i], errs[i] = drivePauseRead(p, i, rounds)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		t.Logf("server %d: slowest pause and read %v", i, slowest[i])
		if err != nil {
			t.Errorf("server %d: %v", i, err)
		}
	}
}

// drivePauseRead runs the target of server i in a warp VICE and does rounds
// of pause, read_memory and resume. It returns the longest pause and read.
func drivePauseRead(p *procServer, i, rounds int) (slowest time.Duration, err error) {
	run, err := p.tool("run", map[string]any{"target": p.name, "warp": true, "sound": false})
	if err != nil {
		return 0, err
	}
	if run["started"] != true {
		return 0, fmt.Errorf("run %v", run)
	}
	want := fmt.Sprintf("%02x", i+1)
	// The program stores its mark once it runs; wait for it.
	for k := 0; ; k++ {
		if _, err := p.tool("pause", map[string]any{}); err != nil {
			return 0, fmt.Errorf("start: %w", err)
		}
		mem, err := p.tool("read_memory", map[string]any{"address": "$C000", "length": 1})
		if err != nil {
			return 0, fmt.Errorf("start: %w", err)
		}
		if _, err := p.tool("resume", map[string]any{}); err != nil {
			return 0, fmt.Errorf("start: %w", err)
		}
		if mem["hex"] == want {
			break
		}
		if k == 100 {
			return 0, fmt.Errorf("the program never stored its mark: $C000 is %v", mem["hex"])
		}
		time.Sleep(200 * time.Millisecond)
	}
	for k := range rounds {
		t0 := time.Now()
		st, err := p.tool("pause", map[string]any{})
		if err != nil {
			return slowest, fmt.Errorf("round %d: %w", k, err)
		}
		if st["state"] != "stopped" {
			return slowest, fmt.Errorf("round %d: pause answered %v", k, st)
		}
		mem, err := p.tool("read_memory", map[string]any{"address": "$C000", "length": 1})
		if err != nil {
			return slowest, fmt.Errorf("round %d: %w", k, err)
		}
		slowest = max(slowest, time.Since(t0))
		if mem["hex"] != want {
			return slowest, fmt.Errorf("round %d: $C000 is %v, want %s", k, mem["hex"], want)
		}
		if _, err := p.tool("resume", map[string]any{}); err != nil {
			return slowest, fmt.Errorf("round %d: %w", k, err)
		}
	}
	_, err = p.tool("stop", map[string]any{})
	return slowest, err
}

// lockedWriter guards a writer that the process's output copier and the
// test both use.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(b)
}
