// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var ctx = context.Background()

func get(path string) Request { return Request{Method: "GET", Path: path, Safe: true} }

func newClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// serve starts a server and returns its URL.
func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL
}

func do(t *testing.T, c *Client, r Request) Response {
	t.Helper()
	resp, err := c.Do(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestURLJoining(t *testing.T) {
	var got string
	url := serve(t, func(_ http.ResponseWriter, r *http.Request) { got = r.URL.RequestURI() })
	for _, c := range []struct{ base, path, want string }{
		{"/api/", "/v1/x", "/api/v1/x"},
		{"/api", "v1/x", "/api/v1/x"},
		{"", "/v1/x", "/v1/x"},
		{"/", "/v1/x/", "/v1/x/"},
		{"/api", "", "/api"},
		{"", "/d/a%2Fb%20c", "/d/a%2Fb%20c"},
		{"", "/d/a:b", "/d/a:b"},
		{"", "/x?a=1", "/x?a=1&q=1+2%26"},
	} {
		r := get(c.path)
		if strings.Contains(c.want, "q=") {
			r.Query = map[string]string{"q": "1 2&"}
		}
		do(t, newClient(t, Config{BaseURL: url + c.base}), r)
		if got != c.want {
			t.Errorf("%q + %q = %q, want %q", c.base, c.path, got, c.want)
		}
	}
}

func TestRejectedPaths(t *testing.T) {
	c := newClient(t, Config{BaseURL: "http://127.0.0.1:1"})
	for _, p := range []string{"https://evil.example/x", "//evil.example/x", "/x#frag"} {
		if _, err := c.Do(ctx, get(p)); err == nil || !strings.Contains(err.Error(), "path") {
			t.Errorf("%q: want a path error, got %v", p, err)
		}
	}
}

func TestInvalidConfig(t *testing.T) {
	for name, cfg := range map[string]Config{
		"no scheme":        {BaseURL: "example.com"},
		"other scheme":     {BaseURL: "ftp://example.com"},
		"credentials":      {BaseURL: "https://u:p@example.com"},
		"query":            {BaseURL: "https://example.com?a=b"},
		"two auth methods": {BaseURL: "https://example.com", Auth: Auth{BearerToken: "x", Basic: &Basic{}}},
		"bad CA":           {BaseURL: "https://example.com", TLS: TLS{CACertPEM: "nope"}},
		"cert without key": {BaseURL: "https://example.com", TLS: TLS{ClientCertPEM: "x"}},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestHeadersAndBody(t *testing.T) {
	var h http.Header
	var body, method string
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h, body, method = r.Header, string(b), r.Method
		w.Header().Set("Location", "/d/1")
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":9007199254740993}`))
	})
	c := newClient(t, Config{BaseURL: url, UserAgent: "ua/1", Headers: map[string]string{"X-A": "provider", "X-B": "provider"}})
	resp := do(t, c, Request{Method: "POST", Path: "/", Headers: map[string]string{"x-a": "request"},
		Payload: Payload{JSON: map[string]any{"a": json.Number("1")}}})
	if method != "POST" || body != `{"a":1}` {
		t.Errorf("%s %s", method, body)
	}
	for k, want := range map[string]string{"X-A": "request", "X-B": "provider", "User-Agent": "ua/1",
		"Content-Type": "application/json", "Accept": "application/json"} {
		if h.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, h.Get(k), want)
		}
	}
	if resp.Status != 201 || !resp.JSON || resp.Headers["location"] != "/d/1" ||
		!reflect.DeepEqual(resp.Body, map[string]any{"id": json.Number("9007199254740993")}) {
		t.Errorf("%+v", resp)
	}
	do(t, c, Request{Method: "POST", Path: "/", Headers: map[string]string{"Content-Type": "application/merge-patch+json"}, Payload: Payload{JSON: "x"}})
	if h.Get("Content-Type") != "application/merge-patch+json" {
		t.Error("Content-Type was not overridden")
	}
	do(t, c, get("/"))
	if h.Get("Content-Type") != "" {
		t.Error("Content-Type sent without a body")
	}
}

func TestResponseBodies(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		json   bool
		want   any
	}{
		"204":           {204, "", true, nil},
		"empty 200":     {200, "", true, nil},
		"white space":   {200, " \n", true, nil},
		"BOM":           {200, "\ufeff{}", true, map[string]any{}},
		"html":          {502, "<html>", false, nil},
		"trailing data": {200, `{} x`, false, nil},
	} {
		url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		})
		resp := do(t, newClient(t, Config{BaseURL: url, Retry: Retry{MaxAttempts: 1}}), get("/"))
		if resp.JSON != c.json || !reflect.DeepEqual(resp.Body, c.want) || string(resp.Raw) != c.body {
			t.Errorf("%s: %+v", name, resp)
		}
	}
}

func TestAuthentication(t *testing.T) {
	var tokens atomic.Int32
	var got string
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokens.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"oauth-token","token_type":"Bearer","expires_in":3600}`)
			return
		}
		got = r.Header.Get("Authorization")
	})
	for name, c := range map[string]struct {
		auth Auth
		want string
	}{
		"none":   {Auth{}, ""},
		"bearer": {Auth{BearerToken: "abc"}, "Bearer abc"},
		"basic":  {Auth{Basic: &Basic{"u", "p"}}, "Basic dTpw"},
		"oauth2": {Auth{OAuth2: &OAuth2{TokenURL: url + "/token", ClientID: "i", ClientSecret: "s"}}, "Bearer oauth-token"},
	} {
		client := newClient(t, Config{BaseURL: url, Auth: c.auth})
		do(t, client, get("/"))
		do(t, client, get("/"))
		if got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
		r := get("/")
		r.Headers = map[string]string{"authorization": "Custom"}
		do(t, client, r)
		if got != "Custom" {
			t.Errorf("%s: request header must win, got %q", name, got)
		}
	}
	if tokens.Load() != 1 {
		t.Errorf("token requested %d times, want 1", tokens.Load())
	}
}

func TestOAuth2Failure(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) })
	c := newClient(t, Config{BaseURL: url, Auth: Auth{OAuth2: &OAuth2{TokenURL: url + "/token", ClientID: "i", ClientSecret: "s"}}})
	if _, err := c.Do(ctx, get("/")); err == nil || !strings.Contains(err.Error(), "OAuth2") {
		t.Errorf("got %v", err)
	}
}

func TestMutualTLS(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "client"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))

	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%q", r.TLS.PeerCertificates[0].Subject.CommonName)
	}))
	s.Config.ErrorLog = discardLog()
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(certPEM))
	s.TLS = &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	s.StartTLS()
	defer s.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}))

	resp := do(t, newClient(t, Config{BaseURL: s.URL, TLS: TLS{CACertPEM: ca, ClientCertPEM: certPEM, ClientKeyPEM: keyPEM}}), get("/"))
	if resp.Body != "client" {
		t.Errorf("%+v", resp)
	}
	do(t, newClient(t, Config{BaseURL: s.URL, TLS: TLS{InsecureSkipVerify: true, ClientCertPEM: certPEM, ClientKeyPEM: keyPEM}}), get("/"))
	if _, err := newClient(t, Config{BaseURL: s.URL}).Do(ctx, get("/")); err == nil {
		t.Error("an untrusted certificate was accepted")
	}
}

func TestProxyEnvironment(t *testing.T) {
	proxy := serve(t, func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprintf(w, "%q", r.URL.Host) })
	t.Setenv("HTTP_PROXY", proxy)
	t.Setenv("NO_PROXY", "")
	if resp := do(t, newClient(t, Config{BaseURL: "http://api.invalid"}), get("/")); resp.Body != "api.invalid" {
		t.Errorf("%+v", resp)
	}
}

func TestMaxConcurrent(t *testing.T) {
	var now, peak atomic.Int32
	url := serve(t, func(http.ResponseWriter, *http.Request) {
		if n := now.Add(1); n > peak.Load() {
			peak.Store(n)
		}
		time.Sleep(20 * time.Millisecond)
		now.Add(-1)
	})
	c := newClient(t, Config{BaseURL: url, MaxConcurrent: 1})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { _, _ = c.Do(ctx, get("/")) })
	}
	wg.Wait()
	if peak.Load() != 1 {
		t.Errorf("%d requests ran at once", peak.Load())
	}
}

func TestTimeout(t *testing.T) {
	url := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	start := time.Now()
	_, err := newClient(t, Config{BaseURL: url, Timeout: 50 * time.Millisecond, Retry: Retry{MaxAttempts: 1}}).Do(ctx, get("/"))
	if err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("err %v after %s", err, time.Since(start))
	}
}

func TestRedirects(t *testing.T) {
	var h http.Header
	var hits atomic.Int32
	other := serve(t, func(_ http.ResponseWriter, r *http.Request) { h = r.Header; hits.Add(1) })
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other+"/", http.StatusFound)
		case "/away307":
			http.Redirect(w, r, other+"/", http.StatusTemporaryRedirect)
		case "/home":
			http.Redirect(w, r, "/end", http.StatusFound)
		case "/other":
			http.Redirect(w, r, "/end", http.StatusSeeOther)
		default:
			h = r.Header
		}
	})
	c := newClient(t, Config{BaseURL: url, Auth: Auth{BearerToken: "secret"}, Headers: map[string]string{"X-Api-Key": "secret"}})
	r := get("/away")
	r.Headers = map[string]string{"X-Request": "secret"}
	do(t, c, r)
	for k, v := range h {
		if strings.Contains(strings.Join(v, ""), "secret") {
			t.Errorf("%s was sent to another host", k)
		}
	}
	do(t, c, get("/home"))
	if h.Get("Authorization") != "Bearer secret" || h.Get("X-Api-Key") != "secret" {
		t.Error("same-host redirect lost its headers")
	}
	// 303 is the normal answer to a successful POST.
	do(t, c, Request{Method: "POST", Path: "/other", Payload: Payload{JSON: "x"}})
	hits.Store(0)
	// A body must not leave the host, and a write must not quietly become a GET.
	for _, path := range []string{"/away307", "/home"} {
		if _, err := c.Do(ctx, Request{Method: "POST", Path: path, Payload: Payload{JSON: "x"}}); err == nil || !strings.Contains(err.Error(), "redirect") {
			t.Errorf("%s: want a redirect error, got %v", path, err)
		}
	}
	if hits.Load() != 0 {
		t.Error("the body was sent to another host")
	}
}

func TestInsecureNeedsNoOtherTLSSetting(t *testing.T) {
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%q", r.Host)
	}))
	s.Config.ErrorLog = discardLog()
	s.StartTLS()
	defer s.Close()
	for _, insecure := range []bool{false, true} {
		c, err := New(Config{BaseURL: s.URL, TLS: TLS{InsecureSkipVerify: insecure}, Retry: Retry{MaxAttempts: 1}})
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Do(t.Context(), Request{Method: "GET", Path: "/", Headers: map[string]string{"host": "other.example"}})
		if (err == nil) != insecure {
			t.Errorf("insecure %v: %v", insecure, err)
		}
		if insecure && resp.Body != "other.example" {
			t.Errorf("the Host header was not replaced: %v", resp.Body)
		}
	}
}
