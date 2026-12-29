// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/icholy/digest"
)

func TestDigest(t *testing.T) {
	for _, algorithm := range []string{"MD5", "SHA-256"} {
		var body string
		url := serve(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			cred, err := digest.ParseCredentials(r.Header.Get("Authorization"))
			if err != nil {
				w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Digest realm="r", nonce="n", qop="auth", algorithm=%s`, algorithm))
				w.WriteHeader(401)
				return
			}
			want, err := digest.Digest(&digest.Challenge{Realm: "r", Nonce: "n", QOP: []string{"auth"}, Algorithm: algorithm},
				digest.Options{Method: r.Method, URI: r.URL.RequestURI(), Username: "u", Password: "p", Cnonce: cred.Cnonce, Count: cred.Nc})
			if err != nil || want.Response != cred.Response {
				w.WriteHeader(403)
				return
			}
			body = string(b)
		})
		c := newClient(t, Config{BaseURL: url, Auth: Auth{Digest: &Digest{"u", "p"}}})
		resp := do(t, c, Request{Method: "POST", Path: "/x?y=1", Payload: Payload{Text: ptr("hello")}})
		if resp.Status != 200 || body != "hello" {
			t.Errorf("%s: status %d, body %q", algorithm, resp.Status, body)
		}
	}
}

func TestDigestStaysOnHost(t *testing.T) {
	answered := false
	other := serve(t, func(w http.ResponseWriter, r *http.Request) {
		answered = answered || r.Header.Get("Authorization") != ""
		w.Header().Set("WWW-Authenticate", `Digest realm="r", nonce="n", qop="auth"`)
		w.WriteHeader(401)
	})
	url := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other, http.StatusFound) })
	do(t, newClient(t, Config{BaseURL: url, Auth: Auth{Digest: &Digest{"u", "p"}}}), get("/"))
	if answered {
		t.Error("another host's challenge was answered")
	}
}

func TestSigV4(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var got []*http.Request
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if got = append(got, r); len(got) == 1 {
			w.WriteHeader(429)
		}
	})
	c := newClient(t, Config{BaseURL: url, Auth: Auth{SigV4: &SigV4{Region: "eu-west-1", Service: "execute-api",
		AccessKeyID: "AKID", SecretAccessKey: "SECRET", SessionToken: "TOKEN"}}})
	noWait(c)
	c.now = func() time.Time { now = now.Add(time.Second); return now }
	do(t, c, Request{Method: "POST", Path: "/a%2Fb?q=1", Payload: Payload{Text: ptr("body")}})
	if len(got) != 2 {
		t.Fatalf("%d requests", len(got))
	}
	if got[0].Header.Get("X-Amz-Date") == got[1].Header.Get("X-Amz-Date") {
		t.Error("the retry was not signed again")
	}
	for i, r := range got {
		at, err := time.Parse("20060102T150405Z", r.Header.Get("X-Amz-Date"))
		if err != nil {
			t.Fatal(err)
		}
		auth := r.Header.Get("Authorization")
		if !strings.Contains(auth, "AKID/20260102/eu-west-1/execute-api/aws4_request") || r.Header.Get("X-Amz-Security-Token") != "TOKEN" {
			t.Errorf("%d: %s", i, auth)
		}
		// Rebuild the request from what arrived and sign it with the SDK.
		again, _ := http.NewRequest(r.Method, url+r.URL.RequestURI(), strings.NewReader("body"))
		signed := regexp.MustCompile(`SignedHeaders=([^,]+)`).FindStringSubmatch(auth)[1]
		for _, h := range strings.Split(signed, ";") {
			if h != "host" && h != "content-length" && !strings.HasPrefix(h, "x-amz-") {
				again.Header.Set(h, r.Header.Get(h))
			}
		}
		sum := sha256.Sum256([]byte("body"))
		creds := aws.Credentials{AccessKeyID: "AKID", SecretAccessKey: "SECRET", SessionToken: "TOKEN"}
		if err := v4.NewSigner().SignHTTP(ctx, creds, again, hex.EncodeToString(sum[:]), "execute-api", "eu-west-1", at); err != nil {
			t.Fatal(err)
		}
		if again.Header.Get("Authorization") != auth {
			t.Errorf("%d: signature differs\n%s\n%s", i, auth, again.Header.Get("Authorization"))
		}
	}
	if s := c.Redact("SECRET TOKEN"); s != "*** ***" {
		t.Error(s)
	}
}

func TestSigV4DefaultChain(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "ENVKEY")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "ENVSECRET")
	t.Setenv("AWS_SESSION_TOKEN", "")
	var auth, sum string
	url := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		auth, sum = r.Header.Get("Authorization"), r.Header.Get("X-Amz-Content-Sha256")
	})
	c := newClient(t, Config{BaseURL: url, Auth: Auth{SigV4: &SigV4{Region: "eu-west-1", Service: "s3"}}})
	do(t, c, get("/"))
	if !strings.Contains(auth, "Credential=ENVKEY/") || len(sum) != 64 {
		t.Errorf("%q %q", auth, sum)
	}
	if s := c.Redact("ENVSECRET"); s != "***" {
		t.Error(s)
	}
	if _, err := New(Config{BaseURL: url, Auth: Auth{SigV4: &SigV4{Region: "r"}}}); err == nil {
		t.Error("a missing service was accepted")
	}
}

func TestExplicitProxy(t *testing.T) {
	proxied := false
	proxy := serve(t, func(_ http.ResponseWriter, r *http.Request) { proxied = r.URL.IsAbs() })
	direct := serve(t, func(http.ResponseWriter, *http.Request) {})
	local := strings.Replace(direct, "127.0.0.1", "localhost", 1)
	host := strings.TrimPrefix(direct, "http://")
	for _, c := range []struct {
		base, no string
		want     bool
	}{
		{direct, "", true}, {local, "", true}, {"http://api.invalid", "", true}, {direct, "example.com", true},
		{direct, "127.0.0.1", false}, {direct, host, false}, {direct, "127.0.0.0/8", false}, {local, "x, localhost", false}, {direct, "*", false},
	} {
		proxied = false
		do(t, newClient(t, Config{BaseURL: c.base, Proxy: &Proxy{HTTP: proxy, NoProxy: c.no}}), get("/"))
		if proxied != c.want {
			t.Errorf("%s with no_proxy %q: proxied %v", c.base, c.no, proxied)
		}
	}
	if _, err := New(Config{BaseURL: direct, Proxy: &Proxy{HTTP: "://"}}); err == nil {
		t.Error("an invalid proxy URL was accepted")
	}
	c := newClient(t, Config{BaseURL: direct, Proxy: &Proxy{HTTPS: "http://u:proxypass@p:1"}})
	if s := c.Redact("proxypass"); s != "***" {
		t.Error(s)
	}
}
