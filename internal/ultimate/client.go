// Package ultimate talks to an Ultimate 64 or a 1541 Ultimate II+ over its
// REST API (firmware 3.x) on the local network: it checks the connection and
// sends a program, cartridge or disk image to the machine. It does not debug;
// the device only runs what it is given.
//
// Every call is bounded: a timeout, a cap on the size of what is sent and of
// what is read back, no redirects, no proxy, and only local network
// addresses. See docs/ultimate.md for the endpoints and how they were
// checked.
package ultimate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Limits.
const (
	// MaxFileSize is the largest file that is sent (an .d81 image is 800 KB).
	MaxFileSize = 4 << 20
	// MaxResponse is the most that is read from an answer.
	MaxResponse = 64 << 10
	// DefaultTimeout is used when the configuration has none.
	DefaultTimeout = 10 * time.Second
	// MaxTimeout is the longest timeout accepted.
	MaxTimeout = 120 * time.Second
	// maxMessage bounds one error text from the device.
	maxMessage = 200
)

// Errors.
var (
	ErrTooLarge   = errors.New("ultimate: the file is too large to send")
	ErrBadFile    = errors.New("ultimate: unsupported file type (need .prg, .crt or a disk image)")
	ErrNoAddress  = errors.New("ultimate: no address set")
	ErrUnauth     = errors.New("ultimate: the device refused the password")
	ErrBigAnswer  = errors.New("ultimate: the answer of the device is too large")
	ErrRedirected = errors.New("ultimate: the device answered with a redirect")
)

// Config says where the device is.
type Config struct {
	Host     string        // "host" or "host:port", see ParseAddress
	Password string        // sent as X-Password when not empty
	Timeout  time.Duration // for one request; 0 means DefaultTimeout
}

// Client is a connection to one device. It is safe for concurrent use.
type Client struct {
	base     string // http://host:port
	password string
	timeout  time.Duration
	hc       *http.Client

	// poll is the pause between two reads of the screen while waiting for
	// the READY prompt; prompt bounds each such wait. Tests shorten both.
	poll, prompt time.Duration
}

// New checks cfg and returns a client.
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, ErrNoAddress
	}
	addr, err := ParseAddress(cfg.Host)
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(cfg.Password, "\x00\r\n") || len(cfg.Password) > 256 {
		return nil, errors.New("ultimate: bad password")
	}
	to := cfg.Timeout
	if to <= 0 {
		to = DefaultTimeout
	}
	to = min(to, MaxTimeout)
	d := &net.Dialer{Timeout: to, Control: lanOnly}
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            d.DialContext,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 16 << 10,
	}
	return &Client{
		base:     "http://" + addr,
		password: cfg.Password,
		timeout:  to,
		poll:     250 * time.Millisecond,
		prompt:   20 * time.Second,
		hc: &http.Client{
			Transport:     tr,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// lanOnly refuses to connect to an address outside the local network.
func lanOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	a, err := netip.ParseAddr(host)
	if err != nil || !lanAddr(a) {
		return errors.New("refusing to connect outside the local network")
	}
	return nil
}

// Version asks the device for its API version: the connection check.
func (c *Client) Version(ctx context.Context) (string, error) {
	body, err := c.do(ctx, http.MethodGet, "/v1/version", nil, nil, "")
	if err != nil {
		return "", err
	}
	var v struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return "", errors.New("ultimate: the answer is not what an Ultimate sends")
	}
	return clean(v.Version), nil
}

// Kind is what a file is, by its extension.
type Kind int

// The kinds of file Run accepts.
const (
	KindPRG  Kind = iota // runs at once
	KindCRT              // cartridge, runs at once
	KindDisk             // disk image: mounted in drive A, the machine is reset
)

// KindOf classifies a file name by its extension.
func KindOf(name string) (Kind, error) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".prg":
		return KindPRG, nil
	case ".crt":
		return KindCRT, nil
	case ".d64", ".g64", ".d71", ".g71", ".d81":
		return KindDisk, nil
	}
	return 0, ErrBadFile
}

// Run sends data, the content of the file name, to the device: a PRG or a
// cartridge is started; a disk image is mounted in drive A, the machine is
// reset and LOAD"*",8,1 and RUN are typed in (see bootDisk). When the disk
// is mounted and the machine reset but the typing failed (ErrNoPrompt, or a
// call error), the kind is still KindDisk. It returns the kind it sent.
func (c *Client) Run(ctx context.Context, name string, data []byte) (Kind, error) {
	k, err := KindOf(name)
	if err != nil {
		return 0, err
	}
	if len(data) > MaxFileSize {
		return 0, ErrTooLarge
	}
	switch k {
	case KindPRG:
		_, err = c.upload(ctx, "/v1/runners:run_prg", nil, name, data)
	case KindCRT:
		_, err = c.upload(ctx, "/v1/runners:run_crt", nil, name, data)
	case KindDisk:
		typ := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		q := url.Values{"type": {typ}, "mode": {"readonly"}}
		if _, err = c.upload(ctx, "/v1/drives/a:mount", q, name, data); err == nil {
			err = c.bootDisk(ctx)
		}
	}
	return k, err
}

// do sends one request and returns the (capped) answer body. A status other
// than 2xx, or an "errors" list in the answer, is an error.
func (c *Client) do(ctx context.Context, method, path string, q url.Values, body []byte, ctype string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, fmt.Errorf("ultimate: %w", err)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if c.password != "" {
		req.Header.Set("X-Password", c.password)
	}
	req.Header.Set("User-Agent", "PageZero")
	resp, err := c.hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctxErr(ctx)
		}
		return nil, transportErr(err)
	}
	defer resp.Body.Close()
	if resp.ContentLength > MaxResponse {
		return nil, ErrBigAnswer
	}
	ans, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponse+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctxErr(ctx)
		}
		return nil, transportErr(err)
	}
	if len(ans) > MaxResponse {
		return nil, ErrBigAnswer
	}
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return nil, ErrRedirected
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrUnauth
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, &StatusError{Code: resp.StatusCode, Text: deviceErrors(ans)}
	}
	if t := deviceErrors(ans); t != "" {
		return nil, &StatusError{Code: resp.StatusCode, Text: t}
	}
	return ans, nil
}

// ctxErr is context.Canceled for a cancelled call, and a timeout error for a
// call that ran out of time.
func ctxErr(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimeout
	}
	return ctx.Err()
}

// ErrTimeout is returned when the device did not answer in time.
var ErrTimeout = errors.New("ultimate: the device did not answer in time")

// StatusError is an answer that says the request failed.
type StatusError struct {
	Code int
	Text string // what the device said, cleaned and bounded; may be empty
}

func (e *StatusError) Error() string {
	if e.Text == "" {
		return fmt.Sprintf("ultimate: the device answered %d", e.Code)
	}
	return fmt.Sprintf("ultimate: the device answered %d: %s", e.Code, e.Text)
}

// deviceErrors returns the "errors" of a JSON answer, joined; empty when the
// body is not such an answer or lists none.
func deviceErrors(body []byte) string {
	var v struct {
		Errors []any `json:"errors"`
	}
	if json.Unmarshal(body, &v) != nil || len(v.Errors) == 0 {
		return ""
	}
	parts := make([]string, 0, 5)
	for i, e := range v.Errors {
		if i == 5 {
			break
		}
		s, ok := e.(string)
		if !ok {
			s = "error"
		}
		parts = append(parts, clean(s))
	}
	return strings.Join(parts, "; ")
}

// clean makes text from the device safe to show: printable ASCII only and
// bounded.
func clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r < 0x7f {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
		if b.Len() >= maxMessage {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// transportErr turns an error of the connection into ours: a timeout is
// ErrTimeout, anything else a short reason without the URL.
func transportErr(err error) error {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return ErrTimeout
	}
	return fmt.Errorf("ultimate: %s", cleanErr(err))
}

// cleanErr gives the reason of a transport error without the URL.
func cleanErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	return clean(err.Error())
}
