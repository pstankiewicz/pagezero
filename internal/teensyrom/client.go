// Package teensyrom sends a program to a TeensyROM cartridge over its USB
// serial port and starts it: it posts the file to the cartridge's SD card or
// USB drive and launches it, using the documented remote command protocol.
//
// Source: docs/ControlComms.md of https://github.com/SensoriumEmbedded/TeensyROM
// (MIT licence), cross-checked with Source/Teensy/FileTransfer.ino and
// SerUSBIO.ino of the same repository; see docs/hardware.md. Commands and
// fields are sent big-endian, replies come little-endian. Everything here is
// bounded: timeouts per step, a cap on the file, on texts read back and on
// the path.
package teensyrom

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// Tokens of the protocol (docs/ControlComms.md, "Tokens").
const (
	tokLaunchFile  uint16 = 0x6444
	tokVersionInfo uint16 = 0x6476
	tokFWCheck     uint16 = 0x64E0
	tokPostFile    uint16 = 0x64BB
	tokDeleteFile  uint16 = 0x64CF

	replyAck       uint16 = 0x64CC
	replyFail      uint16 = 0x9B7F
	replyFWMinimal uint16 = 0x64E1
	replyFWFull    uint16 = 0x64E2
)

// Storage is where a file goes on the cartridge ("SD_nUSB" and the drive type
// of the document: USBDrive = 0, SD = 1).
type Storage byte

const (
	StorageUSB Storage = 0
	StorageSD  Storage = 1
)

// Limits.
const (
	// MaxFileSize bounds a program that is sent (a PRG is at most 64 KB; a
	// disk image or cartridge is not sent by this client).
	MaxFileSize = 1 << 20
	// MaxPath is the longest path accepted: the firmware's MaxNamePathLength
	// is 358 bytes including the terminating zero.
	MaxPath = 357
	// maxText bounds a text read back from the device.
	maxText = 512
	// chunk is the size of one write of file data.
	chunk = 4096
)

// Errors.
var (
	ErrTooLarge  = errors.New("teensyrom: the file is too large to send")
	ErrBadPath   = errors.New("teensyrom: the path on the cartridge is not valid")
	ErrMinimal   = errors.New("teensyrom: the cartridge runs its minimal firmware")
	ErrBusy      = errors.New("teensyrom: the cartridge is busy")
	ErrNoAnswer  = errors.New("teensyrom: the cartridge did not answer")
	ErrBootWait  = errors.New("teensyrom: the cartridge menu did not finish starting")
	ErrProtocol  = errors.New("teensyrom: unexpected answer")
	ErrNoStorage = errors.New("teensyrom: unknown storage")
)

// DeviceError is a refusal of the cartridge (a FailToken); Text is what it
// said afterwards, cleaned and capped.
type DeviceError struct{ Text string }

func (e *DeviceError) Error() string {
	if e.Text == "" {
		return "teensyrom: the cartridge refused the command"
	}
	return "teensyrom: the cartridge refused the command: " + e.Text
}

// Port is a serial port: bytes in both directions with a deadline.
type Port interface {
	io.ReadWriteCloser
	SetDeadline(t time.Time) error
	SetReadDeadline(t time.Time) error
}

// Config tunes the client. The zero value is right for a real cartridge.
type Config struct {
	// Step is how long one answer may take; 0 means 3 s.
	Step time.Duration
	// Settle is how long a text is read after its last byte; 0 means 150 ms.
	Settle time.Duration
	// BootWait is the longest wait for the menu to finish starting; 0 means
	// 20 s. BootPoll is the pause between two checks; 0 means 400 ms.
	BootWait, BootPoll time.Duration
}

func (c Config) step() time.Duration   { return orDur(c.Step, 3*time.Second) }
func (c Config) settle() time.Duration { return orDur(c.Settle, 150*time.Millisecond) }

func orDur(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}

// Info is what Version learned.
type Info struct {
	// Version is the firmware version ("v0.7.2"), read up to the first space
	// or "(". Raw is the whole text of the answer, capped.
	Version string
	Raw     string
	// Minimal is true when the cartridge runs its minimal firmware (FWCheck
	// answered so, or the text says "(minimal)"); files cannot be posted then.
	Minimal bool
	// BootInProgress is true while the menu has not finished starting.
	BootInProgress bool
}

// Client talks to one cartridge. It is not safe for concurrent use.
type Client struct {
	p   Port
	cfg Config
}

// New wraps an open port.
func New(p Port, cfg Config) *Client { return &Client{p: p, cfg: cfg} }

// watch makes ctx stop the port: the pending read or write fails at once.
func (c *Client) watch(ctx context.Context) (stop func()) {
	st := context.AfterFunc(ctx, func() { _ = c.p.SetDeadline(time.Unix(1, 0)) })
	return func() { st() }
}

// fail returns ctx's error when the context is what broke the step.
func fail(ctx context.Context, err error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return err
}

// Version checks the connection: it asks for the firmware type and the
// version text (both work while the cartridge is busy).
func (c *Client) Version(ctx context.Context) (Info, error) {
	defer c.watch(ctx)()
	var info Info
	if err := c.drain(ctx); err != nil {
		return info, err
	}
	if err := c.sendU16(ctx, tokFWCheck); err != nil {
		return info, err
	}
	fw, err := c.readU16(ctx, c.cfg.step())
	if err != nil {
		return info, fail(ctx, ErrNoAnswer)
	}
	switch fw {
	case replyFWMinimal:
		info.Minimal = true
	case replyFWFull:
	default:
		return info, fmt.Errorf("%w: 0x%04X", ErrProtocol, fw)
	}
	if err := c.sendU16(ctx, tokVersionInfo); err != nil {
		return info, err
	}
	if err := c.expectAck(ctx); err != nil {
		return info, err
	}
	text := c.readText(ctx, maxText, c.cfg.step())
	parseVersion(text, &info)
	return info, nil
}

// parseVersion reads the labelled lines of the version text ("FW: ...",
// "Boot: ..."); the document says to find a line by its label.
func parseVersion(text string, info *Info) {
	info.Raw = text
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "FW:"):
			rest := strings.TrimSpace(line[3:])
			if strings.Contains(rest, "(minimal)") {
				info.Minimal = true
			}
			// "TeensyROM+ v0.7.2" or "TeensyROM v0.7.2(minimal)".
			if i := strings.LastIndexByte(rest, 'v'); i >= 0 {
				v := rest[i:]
				if j := strings.IndexAny(v, " ("); j >= 0 {
					v = v[:j]
				}
				info.Version = v
			}
		case strings.HasPrefix(line, "Boot:"):
			info.BootInProgress = strings.Contains(line, "in progress")
		}
	}
}

// SendRequest is a program to put on the cartridge and start.
type SendRequest struct {
	Storage Storage
	// Path is the file on the cartridge, with a leading slash
	// ("/PageZero/game.prg"); see RemotePath.
	Path string
	Data []byte
}

// Progress is called with the bytes of the file sent so far and its size.
type Progress func(done, total int)

// Send posts the file and launches it. An existing file at Path (one of an
// earlier send) is deleted first, because the firmware refuses to overwrite.
func (c *Client) Send(ctx context.Context, req SendRequest, progress Progress) error {
	if err := ValidateRemotePath(req.Path); err != nil {
		return err
	}
	if len(req.Data) == 0 || len(req.Data) > MaxFileSize {
		return ErrTooLarge
	}
	if req.Storage != StorageSD && req.Storage != StorageUSB {
		return ErrNoStorage
	}
	if err := c.waitMenu(ctx); err != nil {
		return err
	}
	defer c.watch(ctx)()
	err := c.post(ctx, req, progress)
	var de *DeviceError
	if errors.As(err, &de) && strings.Contains(strings.ToLower(de.Text), "already exists") {
		if err := c.remove(ctx, req.Storage, req.Path); err != nil {
			return err
		}
		err = c.post(ctx, req, progress)
	}
	if err != nil {
		return err
	}
	return c.launch(ctx, req.Storage, req.Path)
}

// waitMenu checks the firmware and waits until the menu has started.
func (c *Client) waitMenu(ctx context.Context) error {
	deadline := time.Now().Add(orDur(c.cfg.BootWait, 20*time.Second))
	poll := orDur(c.cfg.BootPoll, 400*time.Millisecond)
	for {
		info, err := c.Version(ctx)
		if err != nil {
			return err
		}
		if info.Minimal {
			return ErrMinimal
		}
		if !info.BootInProgress {
			return nil
		}
		if time.Now().After(deadline) {
			return ErrBootWait
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(poll):
		}
	}
}

func (c *Client) post(ctx context.Context, req SendRequest, progress Progress) error {
	if err := c.drain(ctx); err != nil {
		return err
	}
	if err := c.sendU16(ctx, tokPostFile); err != nil {
		return err
	}
	if err := c.expectAck(ctx); err != nil {
		return err
	}
	// Length (4), Checksum (2), SD_nUSB (1), path with its zero.
	hdr := make([]byte, 0, 7+len(req.Path)+1)
	n := uint32(len(req.Data))
	hdr = append(hdr, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	sum := Checksum(req.Data)
	hdr = append(hdr, byte(sum>>8), byte(sum), byte(req.Storage))
	hdr = append(hdr, req.Path...)
	hdr = append(hdr, 0)
	if err := c.write(ctx, hdr); err != nil {
		return err
	}
	if err := c.expectAck(ctx); err != nil {
		return err
	}
	for off := 0; off < len(req.Data); {
		end := min(off+chunk, len(req.Data))
		if err := c.write(ctx, req.Data[off:end]); err != nil {
			return err
		}
		off = end
		if progress != nil {
			progress(off, len(req.Data))
		}
	}
	// The cartridge writes to its card as the bytes arrive; allow it time.
	return c.expectAckWithin(ctx, 4*c.cfg.step())
}

func (c *Client) remove(ctx context.Context, st Storage, path string) error {
	if err := c.drain(ctx); err != nil {
		return err
	}
	if err := c.sendU16(ctx, tokDeleteFile); err != nil {
		return err
	}
	if err := c.expectAck(ctx); err != nil {
		return err
	}
	b := append([]byte{byte(st)}, path...)
	b = append(b, 0)
	if err := c.write(ctx, b); err != nil {
		return err
	}
	return c.expectAck(ctx)
}

func (c *Client) launch(ctx context.Context, st Storage, path string) error {
	if err := c.drain(ctx); err != nil {
		return err
	}
	if err := c.sendU16(ctx, tokLaunchFile); err != nil {
		return err
	}
	if err := c.expectAck(ctx); err != nil {
		return err
	}
	b := append([]byte{byte(st)}, path...)
	b = append(b, 0)
	if err := c.write(ctx, b); err != nil {
		return err
	}
	return c.expectAck(ctx)
}

// Checksum is the sum of all bytes, masked to 16 bits.
func Checksum(data []byte) uint16 {
	var s uint32
	for _, b := range data {
		s += uint32(b)
	}
	return uint16(s)
}

// ---- wire helpers ----

func (c *Client) write(ctx context.Context, b []byte) error {
	_ = c.p.SetDeadline(time.Now().Add(4 * c.cfg.step()))
	if _, err := c.p.Write(b); err != nil {
		return fail(ctx, fmt.Errorf("teensyrom: write: %w", err))
	}
	return nil
}

// sendU16 sends a token, big-endian.
func (c *Client) sendU16(ctx context.Context, v uint16) error {
	return c.write(ctx, []byte{byte(v >> 8), byte(v)})
}

// readU16 reads a reply, little-endian.
func (c *Client) readU16(ctx context.Context, d time.Duration) (uint16, error) {
	var b [2]byte
	_ = c.p.SetReadDeadline(time.Now().Add(d))
	if _, err := io.ReadFull(c.p, b[:]); err != nil {
		return 0, fail(ctx, err)
	}
	return uint16(b[0]) | uint16(b[1])<<8, nil
}

func (c *Client) expectAck(ctx context.Context) error {
	return c.expectAckWithin(ctx, c.cfg.step())
}

func (c *Client) expectAckWithin(ctx context.Context, d time.Duration) error {
	v, err := c.readU16(ctx, d)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrNoAnswer
	}
	switch v {
	case replyAck:
		return nil
	case replyFail:
		text := c.readText(ctx, maxText, c.cfg.settle())
		if strings.HasPrefix(text, "Busy!") {
			return ErrBusy
		}
		return &DeviceError{Text: text}
	}
	return fmt.Errorf("%w: 0x%04X", ErrProtocol, v)
}

// readText reads what the device writes as text: until a pause of settle
// after the last byte, but it waits first for up to first for the first one.
// The text is capped, cleaned of control characters and trimmed.
func (c *Client) readText(ctx context.Context, max int, first time.Duration) string {
	var buf []byte
	one := make([]byte, 64)
	wait := first
	for len(buf) < max {
		_ = c.p.SetReadDeadline(time.Now().Add(wait))
		n, err := c.p.Read(one)
		buf = append(buf, one[:n]...)
		if err != nil || ctx.Err() != nil {
			break
		}
		if n > 0 {
			wait = c.cfg.settle()
		}
	}
	if len(buf) > max {
		buf = buf[:max]
	}
	return cleanText(string(buf))
}

// drain throws away what is waiting (a late text, an asynchronous token) so
// the next answer is the one that was asked for.
func (c *Client) drain(ctx context.Context) error {
	one := make([]byte, 256)
	for total := 0; total < 64<<10; {
		_ = c.p.SetReadDeadline(time.Now().Add(15 * time.Millisecond))
		n, err := c.p.Read(one)
		total += n
		if err != nil || n == 0 {
			break
		}
	}
	return ctx.Err()
}

// cleanText keeps printable characters and line breaks, and trims.
func cleanText(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "?")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\r':
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}
