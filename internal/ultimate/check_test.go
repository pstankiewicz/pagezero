package ultimate

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// checkFake is a fake machine for Check: a screen, one RAM cell at $C000 and
// a reset. runs says whether a PRG sent to run_prg sets the cell.
type checkFake struct {
	mu       sync.Mutex
	paths    []string
	reads    int
	cell     byte
	prg      []byte
	runs     bool
	noReady  bool
	badBody  bool
	password string
}

func (m *checkFake) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.paths = append(m.paths, r.Method+" "+r.URL.Path)
	m.password = r.Header.Get("X-Password")
	q := r.URL.Query()
	ok := func() { _, _ = io.WriteString(w, `{"errors":[]}`) }
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/version":
		_, _ = io.WriteString(w, `{"version":"0.1\u0001","errors":[]}`)
	case "PUT /v1/machine:reset":
		m.reads = 0
		ok()
	case "PUT /v1/machine:writemem":
		data, _ := hex.DecodeString(q.Get("data"))
		if q.Get("address") == "C000" && len(data) == 1 {
			m.cell = data[0]
		}
		ok()
	case "POST /v1/runners:run_prg":
		m.prg = body
		if m.runs {
			m.cell = checkMagic
		}
		ok()
	case "GET /v1/machine:readmem":
		addr, _ := strconv.ParseUint(q.Get("address"), 16, 32)
		n, _ := strconv.Atoi(q.Get("length"))
		switch addr {
		case 0x0400:
			m.reads++
			scr := make([]byte, n)
			if m.reads >= 2 && !m.noReady {
				copy(scr[40:], []byte{0x12, 0x05, 0x01, 0x04, 0x19, 0x2e})
			}
			scr[0] = 0x20
			_, _ = w.Write(scr)
		case checkAddr:
			if m.badBody {
				_, _ = w.Write([]byte{1, 2})
				return
			}
			_, _ = w.Write([]byte{m.cell})
		default:
			w.WriteHeader(400)
		}
	default:
		w.WriteHeader(404)
	}
}

func newCheckFake(t *testing.T) (*checkFake, *Client) {
	t.Helper()
	m := &checkFake{runs: true}
	srv := httptest.NewServer(http.HandlerFunc(m.handler))
	t.Cleanup(srv.Close)
	c, err := New(Config{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "secret", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	c.poll, c.prompt = time.Millisecond, 100*time.Millisecond
	return m, c
}

func TestCheckOK(t *testing.T) {
	m, c := newCheckFake(t)
	res, err := c.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != "0.1" {
		t.Fatalf("version %q", res.Version)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	want := []string{"GET /v1/version", "PUT /v1/machine:writemem", "PUT /v1/machine:reset"}
	for i, w := range want {
		if m.paths[i] != w {
			t.Fatalf("call %d is %s, want %s (%v)", i, m.paths[i], w, m.paths)
		}
	}
	if string(m.prg) != string(checkPRG) || m.password != "secret" {
		t.Fatalf("prg %x password %q", m.prg, m.password)
	}
	if checkPRG[0] != 1 || checkPRG[1] != 8 {
		t.Fatal("the test program must load at $0801")
	}
}

func TestCheckProgramDidNotRun(t *testing.T) {
	m, c := newCheckFake(t)
	m.runs = false
	if _, err := c.Check(context.Background()); !errors.Is(err, ErrCheckFailed) {
		t.Fatalf("got %v", err)
	}
}

func TestCheckNoPrompt(t *testing.T) {
	m, c := newCheckFake(t)
	m.noReady = true
	if _, err := c.Check(context.Background()); !errors.Is(err, ErrNoPrompt) {
		t.Fatalf("got %v", err)
	}
	for _, p := range m.paths {
		if strings.Contains(p, "run_prg") {
			t.Fatal("a program was sent to a machine that did not come back")
		}
	}
}

func TestCheckBadAnswer(t *testing.T) {
	m, c := newCheckFake(t)
	m.badBody = true
	if _, err := c.Check(context.Background()); err == nil || errors.Is(err, ErrCheckFailed) {
		t.Fatalf("got %v", err)
	}
}

func TestCheckRefusedPassword(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	t.Cleanup(srv.Close)
	c, err := New(Config{Host: strings.TrimPrefix(srv.URL, "http://"), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Check(context.Background()); !errors.Is(err, ErrUnauth) {
		t.Fatalf("got %v", err)
	}
}

func TestCheckCancelled(t *testing.T) {
	m, c := newCheckFake(t)
	m.noReady = true
	c.prompt = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := c.Check(ctx); err == nil {
		t.Fatal("no error")
	}
}
