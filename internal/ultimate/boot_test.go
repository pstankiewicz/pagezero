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

func TestRunPRG(t *testing.T) {
	f, c := newFake(t, nil)
	data := []byte{1, 8, 0xde, 0xad}
	k, err := c.Run(context.Background(), "out/Game.PRG", data)
	if err != nil || k != KindPRG {
		t.Fatal(k, err)
	}
	r := f.got()
	if len(r) != 1 || r[0].Method != "POST" || r[0].Path != "/v1/runners:run_prg" || r[0].Query != "" || r[0].Password != "secret" ||
		r[0].Type != "application/octet-stream" || string(r[0].Body) != string(data) {
		t.Fatalf("%+v", r)
	}
}

func TestRunCRT(t *testing.T) {
	f, c := newFake(t, nil)
	if k, err := c.Run(context.Background(), "a.crt", []byte("CRT")); err != nil || k != KindCRT {
		t.Fatal(k, err)
	}
	r := f.got()
	if len(r) != 1 || r[0].Path != "/v1/runners:run_crt" || r[0].Method != "POST" || r[0].Type != "application/octet-stream" || string(r[0].Body) != "CRT" {
		t.Fatalf("%+v", r)
	}
}

// c64 is a fake machine behind the REST API: a screen, a keyboard buffer
// and a BASIC that answers LOAD and RUN.
type c64 struct {
	mu      sync.Mutex
	reqs    []rec
	screen  [1000]byte
	keybuf  [10]byte
	count   byte
	typed   string
	chunks  []string
	phase   int // 0 off, 1 booting, 2 at READY, 3 loading, 4 loaded
	reads   int
	mounted []byte
	resets  int
	ran     bool
	// noReady keeps the machine from ever showing READY.
	noReady bool
	// badWrite makes a write to the keyboard buffer while it is not empty fail the test.
	t *testing.T
}

func (m *c64) put(row int, text string) {
	for i, r := range text {
		m.screen[row*40+i] = byte(map[rune]byte{'R': 0x12, 'E': 5, 'A': 1, 'D': 4, 'Y': 0x19, '.': 0x2e}[r])
	}
}

func (m *c64) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reqs = append(m.reqs, rec{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Content-Type"), r.Header.Get("X-Password"), body})
	q := r.URL.Query()
	ok := func() { _, _ = io.WriteString(w, `{"errors":[]}`) }
	switch r.Method + " " + r.URL.Path {
	case "POST /v1/drives/a:mount":
		m.mounted = body
		ok()
	case "PUT /v1/machine:reset":
		m.resets++
		for i := range m.screen {
			m.screen[i] = 0x20
		}
		m.phase, m.reads, m.count, m.typed, m.ran = 1, 0, 0, "", false
		ok()
	case "PUT /v1/machine:writemem":
		addr, _ := strconv.ParseUint(q.Get("address"), 16, 32)
		data, err := hex.DecodeString(q.Get("data"))
		if err != nil || len(data) > 128 {
			w.WriteHeader(400)
			return
		}
		switch addr {
		case 0x0400:
			m.screen[0] = data[0]
		case 0x0277:
			if m.count != 0 {
				m.t.Errorf("keyboard buffer written while it holds %d characters", m.count)
			}
			if len(data) > 10 {
				m.t.Errorf("%d characters in the keyboard buffer", len(data))
			}
			copy(m.keybuf[:], data)
		case 0x00C6:
			m.count = data[0]
			s := string(m.keybuf[:m.count])
			m.chunks = append(m.chunks, s)
			m.typed += s
		default:
			m.t.Errorf("write to %04X", addr)
		}
		ok()
	case "GET /v1/machine:readmem":
		addr, _ := strconv.ParseUint(q.Get("address"), 16, 32)
		n, _ := strconv.Atoi(q.Get("length"))
		switch addr {
		case 0x0400:
			m.reads++
			if m.phase == 1 && m.reads >= 3 && !m.noReady {
				m.put(5, "READY.")
				m.phase = 2
			}
			if m.phase == 2 && strings.HasSuffix(m.typed, "LOAD\"*\",8,1\r") {
				m.phase, m.reads = 3, 0
			}
			if m.phase == 3 && m.reads >= 2 {
				m.put(9, "READY.")
				m.phase = 4
			}
			_, _ = w.Write(m.screen[:n])
		case 0x00C6:
			c := m.count
			m.count = 0 // the KERNAL takes the characters
			if strings.HasSuffix(m.typed, "RUN\r") && m.phase == 4 {
				m.ran = true
			}
			_, _ = w.Write([]byte{c})
		default:
			w.WriteHeader(400)
		}
	default:
		w.WriteHeader(404)
	}
}

func newC64(t *testing.T) (*c64, *Client) {
	t.Helper()
	m := &c64{t: t}
	srv := httptest.NewServer(http.HandlerFunc(m.handler))
	t.Cleanup(srv.Close)
	c, err := New(Config{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "secret", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	c.poll, c.prompt = time.Millisecond, 2*time.Second
	return m, c
}

func TestRunDiskTypesLoadAndRun(t *testing.T) {
	m, c := newC64(t)
	k, err := c.Run(context.Background(), "out/a.D64", []byte("DISK"))
	if err != nil || k != KindDisk {
		t.Fatal(k, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if string(m.mounted) == "" || m.resets != 1 {
		t.Fatalf("mounted %d bytes, %d resets", len(m.mounted), m.resets)
	}
	mount := m.reqs[0]
	if mount.Method != "POST" || mount.Path != "/v1/drives/a:mount" || mount.Query != "mode=readonly&type=d64" || mount.Password != "secret" {
		t.Fatalf("mount %+v", mount)
	}
	if mount.Type != "application/octet-stream" || string(mount.Body) != "DISK" {
		t.Fatalf("mount body %q (%s)", mount.Body, mount.Type)
	}
	// The order: mount, marker, reset, then only memory calls.
	if m.reqs[1].Path != "/v1/machine:writemem" || m.reqs[1].Query != "address=0400&data=AA" || m.reqs[2].Path != "/v1/machine:reset" {
		t.Fatalf("%+v %+v", m.reqs[1], m.reqs[2])
	}
	if m.typed != "LOAD\"*\",8,1\rRUN\r" || !m.ran {
		t.Fatalf("typed %q, ran %v", m.typed, m.ran)
	}
	want := []string{"LOAD\"*\",8,", "1\r", "RUN\r"}
	if strings.Join(m.chunks, "|") != strings.Join(want, "|") {
		t.Fatalf("chunks %q", m.chunks)
	}
	for _, r := range m.reqs {
		if r.Password != "secret" {
			t.Fatalf("no password on %+v", r)
		}
	}
}

func TestRunDiskNoPrompt(t *testing.T) {
	m, c := newC64(t)
	m.noReady = true
	c.prompt = 50 * time.Millisecond
	k, err := c.Run(context.Background(), "a.d64", []byte("DISK"))
	if k != KindDisk || !errors.Is(err, ErrNoPrompt) {
		t.Fatal(k, err)
	}
	if m.typed != "" || m.resets != 1 {
		t.Fatalf("typed %q", m.typed)
	}
}

func TestRunDiskCancelWhileWaiting(t *testing.T) {
	m, c := newC64(t)
	m.noReady = true
	c.poll = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	start := time.Now()
	if _, err := c.Run(ctx, "a.d64", []byte("DISK")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("too slow")
	}
}

func TestRunDiskReadMemWrongSize(t *testing.T) {
	_, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/machine:readmem" {
			_, _ = w.Write([]byte{1, 2, 3})
			return
		}
		_, _ = io.WriteString(w, `{"errors":[]}`)
	})
	c.poll = time.Millisecond
	if _, err := c.Run(context.Background(), "a.d64", []byte("x")); err == nil || errors.Is(err, ErrNoPrompt) {
		t.Fatalf("got %v", err)
	}
}
