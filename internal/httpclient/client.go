// Package httpclient provides a shared, retrying HTTP client used to
// talk to upstream registries. It deliberately keeps configuration
// minimal: transport-level timeouts plus a small retry loop.
package httpclient

import (
	"net"
	"net/http"
	"runtime"
	"time"

	"github.com/ArefShojaei/Rango/internal/version"
)

// Options configures the Client.
type Options struct {
	// ResponseHeaderTimeout bounds the time waiting for upstream
	// response headers. Body streaming is not bounded.
	ResponseHeaderTimeout time.Duration
	Retries               int
	UserAgent             string
}

// Client wraps *http.Client with retries.
type Client struct {
	hc   *http.Client
	opts Options
}

// New builds a Client with sane transport defaults.
func New(opts Options) *Client {
	if opts.ResponseHeaderTimeout <= 0 {
		opts.ResponseHeaderTimeout = 30 * time.Second
	}
	if opts.UserAgent == "" {
		opts.UserAgent = version.UserAgent
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: opts.ResponseHeaderTimeout,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   runtime.GOMAXPROCS(0) * 4,
		IdleConnTimeout:       90 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &Client{
		hc:   &http.Client{Transport: transport},
		opts: opts,
	}
}

// Do executes req, retrying transient failures (network errors, 502,
// 503, 504) up to opts.Retries extra times. The response body is
// untouched, so the caller must close it.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", c.opts.UserAgent)
	}
	attempts := c.opts.Retries + 1
	var resp *http.Response
	var err error
	for attempt := 0; attempt < attempts; attempt++ {
		resp, err = c.hc.Do(req)
		if err == nil {
			if !retryableStatus(resp.StatusCode) || attempt == attempts-1 {
				return resp, nil
			}
			drainClose(resp)
		}
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(time.Duration(attempt+1) * 400 * time.Millisecond):
		}
	}
	return nil, err
}

func retryableStatus(code int) bool {
	return code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout ||
		code == http.StatusInternalServerError
}

func drainClose(resp *http.Response) {
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
}
