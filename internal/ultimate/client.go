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
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// HTTP methods used. The client speaks just enough HTTP/1.1 for the device
// (see roundTrip); linking net/http would add its TLS and HTTP/2 stacks to a
// binary that never needs them.
const (
	methodGet  = "GET"
	methodPost = "POST"
	methodPut  = "PUT"
)

// Limits.
const (
	// maxHeader bounds the status line and headers of an answer.
	maxHeader = 16 << 10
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

	// Kinds of connection failure, wrapped by transportErr.
	ErrRefused = errors.New("ultimate: the connection was refused")
	ErrNoHost  = errors.New("ultimate: the host name was not found")
	ErrNetwork = errors.New("ultimate: the connection failed")
	// ErrNotLocal is an address outside the local network (typed in, or
	// found by a host name lookup).
	ErrNotLocal = errors.New("ultimate: the address is not on the local network")
	// ErrBadPort is a port that is not a number from 1 to 65535.
	ErrBadPort = errors.New("ultimate: bad port")
	// ErrBadAddress is any other address that cannot be used.
	ErrBadAddress = errors.New("ultimate: bad address")
)

// Config says where the device is.
type Config struct {
	Host     string        // "host" or "host:port", see ParseAddress
	Password string        // sent as X-Password when not empty
	Timeout  time.Duration // for one request; 0 means DefaultTimeout
}

// Client is a connection to one device. It is safe for concurrent use.
type Client struct {
	addr     string // host:port
	password string
	timeout  time.Duration
	dialer   *net.Dialer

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
	return &Client{
		addr:     addr,
		password: cfg.Password,
		timeout:  to,
		poll:     250 * time.Millisecond,
		prompt:   20 * time.Second,
		dialer:   d,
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
		return ErrNotLocal
	}
	return nil
}

// Version asks the device for its API version: the connection check.
func (c *Client) Version(ctx context.Context) (string, error) {
	body, err := c.do(ctx, methodGet, "/v1/version", nil, nil, "")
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
		_, err = c.upload(ctx, "/v1/runners:run_prg", nil, data)
	case KindCRT:
		_, err = c.upload(ctx, "/v1/runners:run_crt", nil, data)
	case KindDisk:
		typ := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		q := url.Values{"type": {typ}, "mode": {"readonly"}}
		if _, err = c.upload(ctx, "/v1/drives/a:mount", q, data); err == nil {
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
	target := path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	status, ans, err := c.roundTrip(ctx, method, target, body, ctype)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctxErr(ctx)
		}
		if errors.Is(err, ErrBigAnswer) {
			return nil, err
		}
		return nil, transportErr(err)
	}
	switch {
	case status >= 300 && status < 400:
		return nil, ErrRedirected
	case status == 403 || status == 401:
		return nil, ErrUnauth
	case status < 200 || status >= 300:
		return nil, &StatusError{Code: status, Text: deviceErrors(ans)}
	}
	if t := deviceErrors(ans); t != "" {
		return nil, &StatusError{Code: status, Text: t}
	}
	return ans, nil
}

// roundTrip sends one HTTP/1.1 request on a fresh connection (no keep-alive,
// no redirects, no proxy) and reads the status and the body, which is capped
// at MaxResponse. The deadline of ctx bounds the whole exchange.
func (c *Client) roundTrip(ctx context.Context, method, target string, body []byte, ctype string) (int, []byte, error) {
	conn, err := c.dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return 0, nil, err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	var h bytes.Buffer
	fmt.Fprintf(&h, "%s %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: PageZero\r\nConnection: close\r\n", method, target, c.addr)
	if ctype != "" {
		fmt.Fprintf(&h, "Content-Type: %s\r\n", ctype)
	}
	if c.password != "" {
		fmt.Fprintf(&h, "X-Password: %s\r\n", c.password)
	}
	if body != nil {
		fmt.Fprintf(&h, "Content-Length: %d\r\n", len(body))
	}
	h.WriteString("\r\n")
	if _, err := conn.Write(h.Bytes()); err != nil {
		return 0, nil, err
	}
	if len(body) > 0 {
		if _, err := conn.Write(body); err != nil {
			return 0, nil, err
		}
	}

	tp := textproto.NewReader(bufio.NewReaderSize(io.LimitReader(conn, maxHeader+MaxResponse+1<<10), 4096))
	line, err := tp.ReadLine()
	if err != nil {
		return 0, nil, err
	}
	proto, rest, ok := strings.Cut(line, " ")
	if !ok || !strings.HasPrefix(proto, "HTTP/1.") || len(rest) < 3 {
		return 0, nil, errors.New("not an HTTP answer")
	}
	status, err := strconv.Atoi(rest[:3])
	if err != nil {
		return 0, nil, errors.New("not an HTTP answer")
	}
	hdr, err := tp.ReadMIMEHeader()
	if err != nil {
		return 0, nil, err
	}
	if status < 200 && status >= 100 {
		return 0, nil, errors.New("unexpected interim answer")
	}
	br := tp.R
	var ans []byte
	switch {
	case strings.EqualFold(hdr.Get("Transfer-Encoding"), "chunked"):
		ans, err = readChunked(br)
	case hdr.Get("Content-Length") != "":
		n, perr := strconv.ParseInt(strings.TrimSpace(hdr.Get("Content-Length")), 10, 64)
		if perr != nil || n < 0 {
			return 0, nil, errors.New("bad Content-Length")
		}
		if n > MaxResponse {
			return 0, nil, ErrBigAnswer
		}
		ans = make([]byte, n)
		_, err = io.ReadFull(br, ans)
	default: // until the device closes the connection
		ans, err = io.ReadAll(io.LimitReader(br, MaxResponse+1))
	}
	if err != nil {
		return 0, nil, err
	}
	if len(ans) > MaxResponse {
		return 0, nil, ErrBigAnswer
	}
	return status, ans, nil
}

// readChunked reads a chunked body, giving up with ErrBigAnswer past
// MaxResponse bytes.
func readChunked(br *bufio.Reader) ([]byte, error) {
	var out []byte
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		sz, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, err := strconv.ParseInt(sz, 16, 32)
		if err != nil || n < 0 {
			return nil, errors.New("bad chunk")
		}
		if n == 0 {
			return out, nil // trailers are ignored
		}
		if int64(len(out))+n > MaxResponse {
			return nil, ErrBigAnswer
		}
		start := len(out)
		out = append(out, make([]byte, n)...)
		if _, err := io.ReadFull(br, out[start:]); err != nil {
			return nil, err
		}
		if _, err := br.Discard(2); err != nil { // CRLF after the chunk
			return nil, err
		}
	}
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
	kind := ErrNetwork
	var de *net.DNSError
	switch {
	case errors.Is(err, ErrNotLocal):
		kind = ErrNotLocal
	case errors.As(err, &de):
		kind = ErrNoHost
	case errors.Is(err, syscall.ECONNREFUSED), isWinRefused(err):
		kind = ErrRefused
	}
	return fmt.Errorf("%w (%s)", kind, cleanErr(err))
}

// isWinRefused is the Windows form of "connection refused" (WSAECONNREFUSED),
// which Go does not map to syscall.ECONNREFUSED there.
func isWinRefused(err error) bool {
	var en syscall.Errno
	return errors.As(err, &en) && en == 10061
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

// TransportErrForTest exposes transportErr to the tests of other packages.
func TransportErrForTest(err error) error { return transportErr(err) }
