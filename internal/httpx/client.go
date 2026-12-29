// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package httpx sends requests to one API with shared authentication, TLS and
// retry settings. It knows nothing about Terraform.
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultTimeout  = 30 * time.Second
	maxResponseSize = 64 << 20
	maxRedirects    = 10
)

// Config describes how to reach an API.
type Config struct {
	BaseURL       string
	Headers       map[string]string
	Timeout       time.Duration // per attempt; 0 means 30 seconds
	MaxConcurrent int           // 0 means no limit
	Auth          Auth
	TLS           TLS
	Proxy         *Proxy // nil means the proxy environment variables
	Retry         Retry
	UserAgent     string
	// OnAttempt, when set, is called after every attempt.
	OnAttempt func(context.Context, AttemptLog)
}

// Request is one API call. Safe marks calls that can be repeated without harm.
type Request struct {
	Method, Path   string
	Query, Headers map[string]string
	Payload        Payload
	Safe           bool
	ResponseFormat string        // "text" or "base64"; anything else means JSON
	Timeout        time.Duration // overrides Config.Timeout when set
	Retry          *Retry        // overrides Config.Retry when set

	// Link replaces Path. It is a URL or an absolute path on the host of the base URL.
	Link string

	target *url.URL // set by Follow, in place of Path and Query
}

// Response is a received answer, whatever its status. Header names are lower case.
type Response struct {
	Status  int
	Headers map[string]string
	Body    any // decoded JSON; nil when empty or when JSON is false
	Raw     []byte
	JSON    bool // the body was empty or valid JSON
}

// TransportError reports that no response was received.
type TransportError struct {
	// Sent is true when the request may have reached the API.
	Sent bool
	Err  error

	permanent bool
}

func (e *TransportError) Error() string { return e.Err.Error() }
func (e *TransportError) Unwrap() error { return e.Err }

var errRedirect = errors.New("redirect refused")

// Client sends requests to one API. It is safe for concurrent use.
type Client struct {
	cfg  Config
	base string
	http *http.Client
	auth authenticator
	slot chan struct{}

	now   func() time.Time
	sleep func(context.Context, time.Duration) error

	mu      sync.Mutex
	learned map[string][]string
}

// New checks cfg and returns a client. It sends nothing.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.BaseURL)
	switch {
	case err != nil:
		return nil, errors.New("base URL is not a valid URL")
	case u.Scheme != "http" && u.Scheme != "https", u.Host == "":
		return nil, errors.New("base URL must start with http:// or https:// and name a host")
	case u.User != nil:
		return nil, errors.New("base URL must not contain credentials; use basic authentication instead")
	case u.RawQuery != "" || u.Fragment != "":
		return nil, errors.New("base URL must not contain a query or fragment")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	}
	transport, err := newTransport(cfg)
	if err != nil {
		return nil, err
	}
	c := &Client{cfg: cfg, base: strings.TrimRight(cfg.BaseURL, "/"), now: time.Now, sleep: Sleep}
	c.http = &http.Client{Transport: transport, CheckRedirect: checkRedirect}
	if d := cfg.Auth.Digest; d != nil {
		c.http.Transport = newDigest(*d, u.Host, transport)
	}
	if c.auth, err = c.newAuthenticator(transport); err != nil {
		return nil, err
	}
	if cfg.MaxConcurrent > 0 {
		c.slot = make(chan struct{}, cfg.MaxConcurrent)
	}
	return c, nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	first, last := via[0], via[len(via)-1]
	if len(via) >= maxRedirects {
		return fmt.Errorf("%w: more than %d redirects", errRedirect, maxRedirects)
	}
	if status := req.Response.StatusCode; req.Method != last.Method && status != http.StatusSeeOther {
		return fmt.Errorf("%w: the API answered %s with a %d redirect, which would turn it into %s; correct the URL",
			errRedirect, last.Method, status, req.Method)
	}
	downgrade := first.URL.Scheme == "https" && req.URL.Scheme == "http"
	if req.URL.Host == first.URL.Host && !downgrade {
		return nil
	}
	if req.Body != nil && req.Body != http.NoBody {
		return fmt.Errorf("%w: it would send the request body to another host (%s)", errRedirect, req.URL.Host)
	}
	// Only headers that hold no secrets follow to another host.
	req.Header = http.Header{"Accept": first.Header["Accept"], "User-Agent": first.Header["User-Agent"]} //nolint:gosec // see above
	return nil
}

// Do sends r, repeating it when that is safe, and returns the last response. Any status is a response, not an error.
func (c *Client) Do(ctx context.Context, r Request) (Response, error) {
	target, err := c.url(r)
	if err != nil {
		return Response{}, err
	}
	retry := c.cfg.Retry
	if r.Retry != nil {
		retry = *r.Retry
	}
	retry = retry.withDefaults()
	for n := 1; ; n++ {
		start := c.now()
		resp, err := c.attempt(ctx, r, target)
		if c.cfg.OnAttempt != nil {
			c.cfg.OnAttempt(ctx, AttemptLog{Method: r.Method, Host: target.Host, Path: target.Path,
				Status: resp.Status, Attempt: n, Duration: c.now().Sub(start)})
		}
		again, wait := c.again(r, retry, resp, err, n)
		if !again || ctx.Err() != nil {
			return resp, err
		}
		if err := c.sleep(ctx, wait); err != nil {
			return Response{}, &TransportError{Sent: false, Err: err}
		}
	}
}

var absolute = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*:)?//`)

// Follow returns r aimed at link, which may be relative to r. The link must
// point to the same host, because r carries credentials.
func (c *Client) Follow(r Request, link string) (Request, error) {
	from, err := c.url(r)
	if err != nil {
		return r, err
	}
	to, err := sameHost(from, link)
	if err != nil {
		return r, err
	}
	r.target, r.Path, r.Query = to, to.EscapedPath(), nil
	return r, nil
}

func sameHost(from *url.URL, link string) (*url.URL, error) {
	to, err := from.Parse(link)
	if err != nil {
		return nil, errors.New("the link is not a valid URL")
	}
	if to.Scheme != from.Scheme || to.Host != from.Host {
		return nil, fmt.Errorf("the link points to another host (%s)", to.Host)
	}
	to.User, to.Fragment, to.RawFragment = nil, "", ""
	return to, nil
}

func addQuery(u *url.URL, query map[string]string) {
	if len(query) == 0 {
		return
	}
	q := u.Query()
	for k, v := range query {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
}

func (c *Client) url(r Request) (*url.URL, error) {
	if r.target != nil {
		return r.target, nil
	}
	if r.Link != "" {
		base, err := url.Parse(c.base)
		if err != nil {
			return nil, errors.New("base_url is not a valid URL")
		}
		u, err := sameHost(base, r.Link)
		if err != nil {
			return nil, err
		}
		if strings.Trim(u.Path, "/") == "" {
			return nil, errors.New("the link does not name an object")
		}
		addQuery(u, r.Query)
		return u, nil
	}
	if absolute.MatchString(r.Path) {
		return nil, fmt.Errorf("path %q must be relative to the base URL", r.Path)
	}
	if strings.Contains(r.Path, "#") {
		return nil, fmt.Errorf("path %q must not contain #; write %%23", r.Path)
	}
	s := c.base
	if r.Path != "" {
		s += "/" + strings.TrimLeft(r.Path, "/")
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("path %q is not valid in a URL", r.Path)
	}
	addQuery(u, r.Query)
	return u, nil
}

func (c *Client) attempt(ctx context.Context, r Request, target *url.URL) (Response, error) {
	if c.slot != nil {
		select {
		case c.slot <- struct{}{}:
			defer func() { <-c.slot }()
		case <-ctx.Done():
			return Response{}, &TransportError{Err: ctx.Err()}
		}
	}
	timeout := c.cfg.Timeout
	if r.Timeout > 0 {
		timeout = r.Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var sent atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }})

	body, contentType, err := r.Payload.encode()
	if err != nil {
		return Response{}, err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, target.String(), reader)
	if err != nil {
		return Response{}, err
	}
	plain := r.ResponseFormat == "text" || r.ResponseFormat == "base64"
	req.Header.Set("Accept", "application/json")
	if plain {
		req.Header.Set("Accept", "*/*")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	}
	for _, headers := range []map[string]string{c.cfg.Headers, r.Headers} {
		for k, v := range headers {
			req.Header.Set(k, v)
			if strings.EqualFold(k, "Host") {
				req.Host = v
			}
		}
	}
	if !hasHeader(r.Headers, "Authorization") {
		if err := c.auth.authorize(req, body); err != nil {
			return Response{}, &TransportError{Err: err, permanent: true}
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Response{}, &TransportError{Sent: sent.Load(), Err: cleanError(err), permanent: permanent(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return Response{}, &TransportError{Sent: true, Err: fmt.Errorf("reading the response: %w", err)}
	}
	if len(raw) > maxResponseSize {
		return Response{}, &TransportError{Sent: true, permanent: true, Err: fmt.Errorf("the response is larger than %d MiB", maxResponseSize>>20)}
	}
	out := newResponse(resp, raw)
	if plain {
		out.Body, out.JSON = decodeAs(r.ResponseFormat, raw), true
	}
	return out, nil
}

func hasHeader(headers map[string]string, name string) bool {
	for k := range headers {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// cleanError drops the URL that net/http adds, because its query may hold secrets.
func cleanError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func newResponse(resp *http.Response, raw []byte) Response {
	out := Response{Status: resp.StatusCode, Headers: make(map[string]string, len(resp.Header)), Raw: raw}
	for k, v := range resp.Header {
		out.Headers[strings.ToLower(k)] = strings.Join(v, ", ")
	}
	text := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\ufeff")))
	if len(text) == 0 {
		out.JSON = true
		return out
	}
	d := json.NewDecoder(bytes.NewReader(text))
	d.UseNumber()
	var body any
	if d.Decode(&body) != nil {
		return out
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return out
	}
	out.Body, out.JSON = body, true
	return out
}
