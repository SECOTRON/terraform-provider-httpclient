// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// noWait makes retries immediate and records the waits.
func noWait(c *Client) *[]time.Duration {
	var waits []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	return &waits
}

func reset(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		panic(err)
	}
	_ = conn.(*net.TCPConn).SetLinger(0)
	_ = conn.Close()
}

func TestRetries(t *testing.T) {
	for _, c := range []struct {
		name string
		safe bool
		fail int // status, 0 for a connection reset, -1 for connection refused
		want int
	}{
		{"safe 503", true, 503, 4}, {"safe 500", true, 500, 4}, {"safe 408", true, 408, 4}, {"safe 429", true, 429, 4},
		{"safe reset", true, 0, 4}, {"safe 404", true, 404, 1}, {"safe 403", true, 403, 1},
		{"unsafe 503", false, 503, 1}, {"unsafe 408", false, 408, 1}, {"unsafe 429", false, 429, 4},
		{"unsafe refused", false, -1, 4}, {"unsafe reset", false, 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				if c.fail == 0 {
					reset(w)
					return
				}
				w.WriteHeader(c.fail)
			})
			if c.fail == -1 {
				l, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				url = "http://" + l.Addr().String()
				_ = l.Close()
			}
			attempts := 0
			client := newClient(t, Config{BaseURL: url, OnAttempt: func(context.Context, AttemptLog) { attempts++ }})
			noWait(client)
			resp, err := client.Do(ctx, Request{Method: "POST", Path: "/", Payload: Payload{JSON: "x"}, Safe: c.safe})
			if attempts != c.want {
				t.Errorf("%d attempts, want %d", attempts, c.want)
			}
			var te *TransportError
			switch {
			case c.fail > 0 && (err != nil || resp.Status != c.fail):
				t.Errorf("%+v, %v", resp, err)
			case c.fail <= 0 && (!errors.As(err, &te) || te.Sent != (c.fail == 0)):
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestRetryRecovers(t *testing.T) {
	var n atomic.Int32
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(503)
		}
	})
	c := newClient(t, Config{BaseURL: url})
	waits := noWait(c)
	if resp := do(t, c, get("/")); resp.Status != 200 || n.Load() != 3 {
		t.Errorf("status %d after %d requests", resp.Status, n.Load())
	}
	if w := *waits; len(w) != 2 || w[0] < 500*time.Millisecond || w[0] > time.Second || w[1] < time.Second || w[1] > 2*time.Second {
		t.Errorf("waits %v", w)
	}
}

func TestCertificateErrorIsNotRetried(t *testing.T) {
	s := httptest.NewUnstartedServer(http.NotFoundHandler())
	s.Config.ErrorLog = discardLog()
	s.StartTLS()
	defer s.Close()
	attempts := 0
	c := newClient(t, Config{BaseURL: s.URL, OnAttempt: func(context.Context, AttemptLog) { attempts++ }})
	noWait(c)
	if _, err := c.Do(ctx, get("/")); err == nil || attempts != 1 {
		t.Errorf("%d attempts, %v", attempts, err)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		header string
		want   time.Duration
	}{
		{"2", 2 * time.Second},
		{now.Add(5 * time.Second).Format(http.TimeFormat), 5 * time.Second},
		{"3600", 30 * time.Second}, // never longer than MaxWait
	} {
		url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", c.header)
			w.WriteHeader(429)
		})
		client := newClient(t, Config{BaseURL: url, Retry: Retry{MaxAttempts: 2}})
		client.now = func() time.Time { return now }
		waits := noWait(client)
		do(t, client, get("/"))
		if w := *waits; len(w) != 1 || w[0] != c.want {
			t.Errorf("%s: waits %v, want %s", c.header, w, c.want)
		}
	}
}

func TestCancelDuringWait(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	c := newClient(t, Config{BaseURL: url, Retry: Retry{MinWait: time.Minute, MaxWait: time.Minute}})
	ctx, cancel := context.WithCancel(ctx)
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := c.Do(ctx, get("/"))
	if !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Errorf("%v after %s", err, time.Since(start))
	}
}

func TestAttemptLogHoldsNoSecrets(t *testing.T) {
	var logs []AttemptLog
	url := serve(t, func(http.ResponseWriter, *http.Request) {})
	c := newClient(t, Config{BaseURL: url, OnAttempt: func(_ context.Context, l AttemptLog) { logs = append(logs, l) }})
	r := get("/d?key=secret")
	r.Query = map[string]string{"token": "secret"}
	do(t, c, r)
	l := logs[0]
	if l.Method != "GET" || l.Path != "/d" || l.Status != 200 || l.Attempt != 1 || "http://"+l.Host != url {
		t.Errorf("%+v", l)
	}
}

func TestRedact(t *testing.T) {
	c := newClient(t, Config{BaseURL: "https://h", Headers: map[string]string{"X-Key": "key-value", "X-Auth": "Token inner-value", "X-S": "abc", "Accept": "application/json"},
		Auth: Auth{Basic: &Basic{"user", `p"ss wörd`}}})
	in := `key-value inner-value abc application/json p"ss wörd p\"ss wörd p%22ss+w%C3%B6rd p%22ss%20w%C3%B6rd dXNlcjpwInNzIHfDtnJk extra-1 extra-1-longer`
	got := c.Redact(in, "extra-1", "extra-1-longer")
	for _, s := range []string{"key-value", "inner-value", "ss w", "%22", "dXNl", "extra", "longer"} {
		if strings.Contains(got, s) {
			t.Errorf("%q left in %q", s, got)
		}
	}
	if !strings.Contains(got, "abc application/json") {
		t.Errorf("short or harmless values were masked: %q", got)
	}
	if b := newClient(t, Config{BaseURL: "https://h", Auth: Auth{BearerToken: "bearer-token"}}); b.Redact("x bearer-token") != "x ***" {
		t.Error("bearer token not masked")
	}
	// Truncation must not cut a secret in half and leave a piece behind.
	long := strings.Repeat("é", 1023) + "extra-secret"
	if got := c.Redact(long, "extra-secret"); len(got) > maxShown+len("…") || strings.Contains(got, "ext") || !strings.HasSuffix(got, "…") {
		t.Errorf("length %d, end %q", len(got), got[len(got)-20:])
	}
}

func TestRedactOAuth2Token(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"oauth-token","token_type":"Bearer","expires_in":3600}`))
	})
	c := newClient(t, Config{BaseURL: url, Auth: Auth{OAuth2: &OAuth2{TokenURL: url + "/t", ClientID: "i", ClientSecret: "client-secret"}}})
	do(t, c, get("/"))
	if got := c.Redact("oauth-token client-secret"); got != "*** ***" {
		t.Error(got)
	}
}
