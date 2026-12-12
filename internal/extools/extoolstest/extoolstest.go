// Package extoolstest gives tests a downloader on net/http for a local TLS
// server (httptest). Only tests import it: the program downloads with the
// system's curl (extools.Curl), so its binary carries no TLS stack.
package extoolstest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// ErrNotHTTPS is what a redirect to a non-https address fails with.
var ErrNotHTTPS = errors.New("only https addresses are used")

// Getter returns a function with the shape of extools.Getter that follows
// the rules extools.CurlArgs gives curl: https only, also for redirects, at
// most ten of them, and an error for any status but 200.
func Getter(base *http.Client) func(ctx context.Context, rawURL string, max int64) (io.ReadCloser, error) {
	c := &http.Client{Transport: base.Transport}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return ErrNotHTTPS
		}
		return nil
	}
	return func(ctx context.Context, rawURL string, max int64) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("the server answered %s", resp.Status)
		}
		return resp.Body, nil
	}
}
