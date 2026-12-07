package ultimate

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoPrompt is returned when a disk image was mounted and the machine
// reset, but the BASIC READY prompt did not show up in time, so LOAD and RUN
// were not typed in. The user can type them.
var ErrNoPrompt = errors.New("ultimate: the machine did not reach the READY prompt")

// C64 memory used to type into the machine.
const (
	screenAddr  = 0x0400 // screen RAM, 1000 bytes
	screenSize  = 1000
	keyBufAddr  = 0x0277 // KERNAL keyboard buffer
	keyCountPtr = 0x00C6 // number of characters in it
	keyBufMax   = 10
)

// readyText is "READY." in screen codes.
var readyText = []byte{0x12, 0x05, 0x01, 0x04, 0x19, 0x2e}

// marker is put in the first screen cell before the reset: the KERNAL
// clears the screen when it starts, so its absence proves the reset
// happened and that a READY found afterwards is the new one.
const marker = 0xAA

// upload sends a file as the raw request body with Content-Type
// application/octet-stream. The firmware reads an attached file either raw or
// as multipart/form-data (software/api/route_runners.cc, route_drives.cc and
// the body parser in MicroHttpServer c-version/lib/multipart.c); raw is the
// direct path there. See docs/ultimate.md.
func (c *Client) upload(ctx context.Context, path string, q url.Values, data []byte) ([]byte, error) {
	return c.do(ctx, http.MethodPost, path, q, data, "application/octet-stream")
}

// writeMem writes up to 128 bytes (the documented limit) to C64 memory.
func (c *Client) writeMem(ctx context.Context, addr int, data []byte) error {
	if len(data) == 0 || len(data) > 128 || addr < 0 || addr+len(data) > 0x10000 {
		return errors.New("ultimate: bad memory write")
	}
	q := url.Values{"address": {fmt.Sprintf("%04X", addr)}, "data": {strings.ToUpper(hex.EncodeToString(data))}}
	_, err := c.do(ctx, http.MethodPut, "/v1/machine:writemem", q, nil, "")
	return err
}

// readMem reads n bytes of C64 memory; the answer is a binary attachment.
func (c *Client) readMem(ctx context.Context, addr, n int) ([]byte, error) {
	if n < 1 || n > 4096 || addr < 0 || addr+n > 0x10000 {
		return nil, errors.New("ultimate: bad memory read")
	}
	q := url.Values{"address": {fmt.Sprintf("%04X", addr)}, "length": {fmt.Sprint(n)}}
	b, err := c.do(ctx, http.MethodGet, "/v1/machine:readmem", q, nil, "")
	if err != nil {
		return nil, err
	}
	if len(b) != n {
		return nil, errors.New("ultimate: the device returned the wrong amount of memory")
	}
	return b, nil
}

// sleep waits d or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctxErr(ctx)
	case <-t.C:
		return nil
	}
}

// waitReady waits until the screen shows at least n times "READY.", after
// the marker (when set) is gone from the first cell. It reads the screen
// every c.poll and gives up after c.prompt.
func (c *Client) waitReady(ctx context.Context, n int, needNoMarker bool) error {
	deadline := time.Now().Add(c.prompt)
	for {
		scr, err := c.readMem(ctx, screenAddr, screenSize)
		if err != nil {
			return err
		}
		if !(needNoMarker && scr[0] == marker) && bytes.Count(scr, readyText) >= n {
			return nil
		}
		if time.Now().Add(c.poll).After(deadline) {
			return ErrNoPrompt
		}
		if err := sleep(ctx, c.poll); err != nil {
			return err
		}
	}
}

// typeKeys puts text in the keyboard buffer, at most ten characters at a
// time, and returns when the KERNAL has taken them all. text is
// ASCII, "\r" is RETURN; letters are the unshifted (upper case) ones.
func (c *Client) typeKeys(ctx context.Context, text string) error {
	for len(text) > 0 {
		n := min(len(text), keyBufMax)
		piece := []byte(text[:n])
		text = text[n:]
		// The characters first, then the count: the KERNAL sees the count.
		if err := c.writeMem(ctx, keyBufAddr, piece); err != nil {
			return err
		}
		if err := c.writeMem(ctx, keyCountPtr, []byte{byte(n)}); err != nil {
			return err
		}
		deadline := time.Now().Add(c.prompt)
		for {
			if err := sleep(ctx, c.poll); err != nil {
				return err
			}
			cnt, err := c.readMem(ctx, keyCountPtr, 1)
			if err != nil {
				return err
			}
			if cnt[0] == 0 {
				break
			}
			if time.Now().After(deadline) {
				return ErrNoPrompt
			}
		}
	}
	return nil
}

// bootDisk resets the machine after a mount and starts the first program of
// the disk the way a user would: wait for READY, type LOAD"*",8,1, wait for
// READY again, type RUN. The REST API has no runner for disk images, so this
// goes through the documented memory calls. A failure after the reset leaves
// the disk mounted.
func (c *Client) bootDisk(ctx context.Context) error {
	if err := c.writeMem(ctx, screenAddr, []byte{marker}); err != nil {
		return err
	}
	if _, err := c.do(ctx, http.MethodPut, "/v1/machine:reset", nil, nil, ""); err != nil {
		return err
	}
	if err := c.waitReady(ctx, 1, true); err != nil {
		return err
	}
	if err := c.typeKeys(ctx, "LOAD\"*\",8,1\r"); err != nil {
		return err
	}
	// The screen now has the first prompt, the LOAD line and the second one.
	if err := c.waitReady(ctx, 2, false); err != nil {
		return err
	}
	return c.typeKeys(ctx, "RUN\r")
}
