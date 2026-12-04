package ultimate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type rec struct {
	Method, Path, Query, Type, Password string
	Body                                []byte
}

type fake struct {
	mu   sync.Mutex
	reqs []rec
}

func (f *fake) got() []rec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]rec(nil), f.reqs...)
}

func newFake(t *testing.T, h http.HandlerFunc) (*fake, *Client) {
	t.Helper()
	f := &fake{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Content-Type"), r.Header.Get("X-Password"), b})
		f.mu.Unlock()
		if h != nil {
			h(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"errors":[]}`)
	}))
	t.Cleanup(srv.Close)
	c, err := New(Config{Host: strings.TrimPrefix(srv.URL, "http://"), Password: "secret", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return f, c
}

func TestVersion(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"version":"0.1","errors":[]}`)
	})
	v, err := c.Version(context.Background())
	if err != nil || v != "0.1" {
		t.Fatalf("got %q, %v", v, err)
	}
	r := f.got()[0]
	if r.Method != "GET" || r.Path != "/v1/version" || r.Password != "secret" {
		t.Fatalf("request %+v", r)
	}
}

func TestNoPasswordNoHeader(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Values("X-Password")
		_, _ = io.WriteString(w, `{"version":"1"}`)
	}))
	defer srv.Close()
	c, _ := New(Config{Host: strings.TrimPrefix(srv.URL, "http://")})
	if _, err := c.Version(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 0 {
		t.Fatalf("header sent: %v", seen)
	}
}

func TestRunPRG(t *testing.T) {
	f, c := newFake(t, nil)
	data := []byte{1, 8, 0xde, 0xad}
	k, err := c.Run(context.Background(), "out/Game.PRG", data)
	if err != nil || k != KindPRG {
		t.Fatal(k, err)
	}
	r := f.got()
	if len(r) != 1 || r[0].Method != "POST" || r[0].Path != "/v1/runners:run_prg" || r[0].Type != "application/octet-stream" ||
		string(r[0].Body) != string(data) || r[0].Password != "secret" {
		t.Fatalf("%+v", r)
	}
}

func TestRunCRT(t *testing.T) {
	f, c := newFake(t, nil)
	if k, err := c.Run(context.Background(), "a.crt", []byte("CRT")); err != nil || k != KindCRT {
		t.Fatal(k, err)
	}
	if r := f.got(); len(r) != 1 || r[0].Path != "/v1/runners:run_crt" || r[0].Method != "POST" {
		t.Fatalf("%+v", r)
	}
}

func TestRunDisk(t *testing.T) {
	f, c := newFake(t, nil)
	if k, err := c.Run(context.Background(), "a.d64", []byte("DISK")); err != nil || k != KindDisk {
		t.Fatal(k, err)
	}
	r := f.got()
	if len(r) != 2 {
		t.Fatalf("%+v", r)
	}
	if r[0].Method != "POST" || r[0].Path != "/v1/drives/a:mount" || r[0].Query != "mode=readonly&type=d64" || string(r[0].Body) != "DISK" {
		t.Fatalf("mount %+v", r[0])
	}
	if r[1].Method != "PUT" || r[1].Path != "/v1/machine:reset" {
		t.Fatalf("reset %+v", r[1])
	}
}

func TestRunDiskMountFailsNoReset(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	})
	if _, err := c.Run(context.Background(), "a.d64", []byte("x")); err == nil {
		t.Fatal("want error")
	}
	if n := len(f.got()); n != 1 {
		t.Fatalf("%d requests", n)
	}
}

func TestBadFileAndSize(t *testing.T) {
	f, c := newFake(t, nil)
	if _, err := c.Run(context.Background(), "a.txt", nil); !errors.Is(err, ErrBadFile) {
		t.Fatal(err)
	}
	if _, err := c.Run(context.Background(), "noext", nil); !errors.Is(err, ErrBadFile) {
		t.Fatal(err)
	}
	if _, err := c.Run(context.Background(), "a.prg", make([]byte, MaxFileSize+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if len(f.got()) != 0 {
		t.Fatal("nothing should be sent")
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name string
		h    http.HandlerFunc
		is   error
		code int
		text string
	}{
		{"404", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }, nil, 404, ""},
		{"500 with text", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
			_, _ = io.WriteString(w, "{\"errors\":[\"bad\\r\\nfile\\u001b[31m\"]}")
		}, nil, 500, "bad  file [31m"},
		{"200 with errors", func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"errors":["No such file"]}`)
		}, nil, 200, "No such file"},
		{"403", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }, ErrUnauth, 0, ""},
		{"401", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }, ErrUnauth, 0, ""},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://203.0.113.9/x", http.StatusFound)
		}, ErrRedirected, 0, ""},
		{"huge body", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", MaxResponse+10)))
		}, ErrBigAnswer, 0, ""},
		{"huge chunked", func(w http.ResponseWriter, r *http.Request) {
			w.(http.Flusher).Flush()
			for range 3 {
				_, _ = w.Write([]byte(strings.Repeat("a", MaxResponse)))
			}
		}, ErrBigAnswer, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, c := newFake(t, tc.h)
			_, err := c.Run(context.Background(), "a.prg", []byte("x"))
			if err == nil {
				t.Fatal("want error")
			}
			if tc.is != nil {
				if !errors.Is(err, tc.is) {
					t.Fatalf("got %v", err)
				}
				return
			}
			var se *StatusError
			if !errors.As(err, &se) || se.Code != tc.code || se.Text != tc.text {
				t.Fatalf("got %#v (%v)", se, err)
			}
		})
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	hit := make(chan struct{}, 1)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit <- struct{}{} }))
	defer other.Close()
	_, c := newFake(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 307) })
	if _, err := c.Version(context.Background()); !errors.Is(err, ErrRedirected) {
		t.Fatal(err)
	}
	select {
	case <-hit:
		t.Fatal("redirect was followed")
	default:
	}
}

func TestTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	c, _ := New(Config{Host: strings.TrimPrefix(srv.URL, "http://"), Timeout: 150 * time.Millisecond})
	start := time.Now()
	_, err := c.Version(context.Background())
	if !errors.Is(err, ErrTimeout) {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("too slow")
	}
}

func TestCancel(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	c, _ := New(Config{Host: strings.TrimPrefix(srv.URL, "http://"), Timeout: 30 * time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := c.Run(ctx, "a.prg", []byte("x"))
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("too slow")
	}
}

func TestConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	host := strings.TrimPrefix(srv.URL, "http://")
	srv.Close()
	c, _ := New(Config{Host: host, Timeout: time.Second})
	if _, err := c.Version(context.Background()); err == nil || strings.Contains(err.Error(), "http://") {
		t.Fatalf("got %v", err)
	}
}

func TestBadAnswerVersion(t *testing.T) {
	_, c := newFake(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "<html>") })
	if _, err := c.Version(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

func TestParseAddress(t *testing.T) {
	ok := map[string]string{
		"192.168.1.64":             "192.168.1.64:80",
		" 192.168.1.64 ":           "192.168.1.64:80",
		"192.168.1.64:8080":        "192.168.1.64:8080",
		"http://192.168.1.64":      "192.168.1.64:80",
		"HTTP://u64.local":         "u64.local:80",
		"u64":                      "u64:80",
		"u64\r\n":                  "u64:80",
		"ultimate-64.fritz.box:81": "ultimate-64.fritz.box:81",
		"10.0.0.2":                 "10.0.0.2:80",
		"127.0.0.1:1234":           "127.0.0.1:1234",
		"[fe80::1]:8080":           "[fe80::1]:8080",
		"[::1]":                    "[::1]:80",
		"u64.local.":               "u64.local.:80",
	}
	for in, want := range ok {
		got, err := ParseAddress(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "   ", "https://192.168.1.64", "ftp://x", "user:pw@192.168.1.64", "http://user@host", "192.168.1.64/", "192.168.1.64/v1/version",
		"host?x=1", "host#frag", "ho st", "host\r\nX-Evil: 1", "ho\nst", "host\x00", "192.168.1.64:", "192.168.1.64:0", "192.168.1.64:65536",
		"192.168.1.64:abc", "192.168.1.64:-1", ":80", "8.8.8.8", "93.184.216.34:80", "fe80::1", "[fe80::1", "[8.8.8.8]", "-bad.local",
		"a..b", ".local", "host%20x", "hôst", `C:\dir`, "host\\x", strings.Repeat("a", 300), strings.Repeat("a", 64) + ".local", "http://",
		"1.2.3.4.5:80x", "[::1]x", "[::ffff:8.8.8.8]",
	}
	for _, in := range bad {
		if got, err := ParseAddress(in); err == nil {
			t.Errorf("%q: accepted as %q", in, got)
		}
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := New(Config{}); !errors.Is(err, ErrNoAddress) {
		t.Fatal(err)
	}
	if _, err := New(Config{Host: "8.8.8.8"}); err == nil {
		t.Fatal("public address accepted")
	}
	if _, err := New(Config{Host: "10.0.0.1", Password: "a\r\nX: y"}); err == nil {
		t.Fatal("bad password accepted")
	}
}

func TestLanOnly(t *testing.T) {
	for _, a := range []string{"10.1.2.3:80", "127.0.0.1:80", "[fe80::1]:80", "192.168.0.1:80"} {
		if err := lanOnly("tcp", a, nil); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	for _, a := range []string{"8.8.8.8:80", "[2001:db8::1]:80", "nonsense", "example.com:80"} {
		if err := lanOnly("tcp", a, nil); err == nil {
			t.Errorf("%s accepted", a)
		}
	}
}

func TestKindOf(t *testing.T) {
	for n, want := range map[string]Kind{"a.prg": KindPRG, "A.CRT": KindCRT, "x.d64": KindDisk, "x.D81": KindDisk, "x.g64": KindDisk} {
		if k, err := KindOf(n); err != nil || k != want {
			t.Errorf("%s: %v %v", n, k, err)
		}
	}
	if _, err := KindOf("x.sid"); err == nil {
		t.Error("sid accepted")
	}
}

// TestRealDevice only calls /v1/version, and only when PAGEZERO_ULTIMATE_HOST
// names a device (PAGEZERO_ULTIMATE_PASSWORD is optional).
func TestRealDevice(t *testing.T) {
	host := os.Getenv("PAGEZERO_ULTIMATE_HOST")
	if host == "" {
		t.Skip("PAGEZERO_ULTIMATE_HOST is not set")
	}
	c, err := New(Config{Host: host, Password: os.Getenv("PAGEZERO_ULTIMATE_PASSWORD"), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	v, err := c.Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("API version %q", v)
}
