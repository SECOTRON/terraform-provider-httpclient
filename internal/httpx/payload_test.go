// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func TestPayloads(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f.bin")
	if err := os.WriteFile(file, []byte{0, 0xff, 1}, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		p           Payload
		body, ctype string
	}{
		"text":  {Payload{Text: ptr("<a/>")}, "<a/>", "text/plain; charset=utf-8"},
		"form":  {Payload{Form: map[string]string{"b": "2 &", "a": "1"}}, "a=1&b=2+%26", "application/x-www-form-urlencoded"},
		"file":  {Payload{File: file}, "\x00\xff\x01", "application/octet-stream"},
		"json":  {Payload{JSON: json.Number("1")}, "1", "application/json"},
		"none":  {Payload{}, "", ""},
		"empty": {Payload{Text: ptr("")}, "", "text/plain; charset=utf-8"},
	} {
		body, ctype, err := c.p.encode()
		if err != nil || string(body) != c.body || ctype != c.ctype {
			t.Errorf("%s: %q %q %v", name, body, ctype, err)
		}
	}
	if _, _, err := (Payload{JSON: "x", Text: ptr("y")}).encode(); err == nil {
		t.Error("two bodies were accepted")
	}
	if _, _, err := (Payload{File: file + ".missing"}).encode(); err == nil || !strings.Contains(err.Error(), "f.bin.missing") {
		t.Errorf("missing file: %v", err)
	}
	if _, _, err := (Payload{Multipart: []Part{{Name: "a", Value: "x", FilePath: file}}}).encode(); err == nil {
		t.Error("a part with a value and a file was accepted")
	}
}

func TestMultipartIsResentInFull(t *testing.T) {
	file := filepath.Join(t.TempDir(), "up.txt")
	if err := os.WriteFile(file, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	type part struct{ name, file, ctype, body string }
	var seen [][]part
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			t.Error(err)
		}
		var parts []part
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			b, _ := io.ReadAll(p)
			parts = append(parts, part{p.FormName(), p.FileName(), p.Header.Get("Content-Type"), string(b)})
		}
		if seen = append(seen, parts); len(seen) == 1 {
			w.WriteHeader(429)
		}
	})
	c := newClient(t, Config{BaseURL: url})
	noWait(c)
	do(t, c, Request{Method: "POST", Path: "/", Payload: Payload{Multipart: []Part{
		{Name: "meta", Value: `{"a":1}`, ContentType: "application/json"},
		{Name: "f", FilePath: file},
		{Name: "g", FilePath: file, FileName: `o"ther.txt`, ContentType: "text/x"},
	}}})
	want := []part{{"meta", "", "application/json", `{"a":1}`}, {"f", "up.txt", "application/octet-stream", "content"}, {"g", `o"ther.txt`, "text/x", "content"}}
	if len(seen) != 2 || !reflect.DeepEqual(seen[0], want) || !reflect.DeepEqual(seen[1], want) {
		t.Errorf("%q", seen)
	}
}

func TestResponseFormats(t *testing.T) {
	var accept string
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		_, _ = w.Write([]byte("{\xff"))
	})
	c := newClient(t, Config{BaseURL: url})
	r := get("/")
	r.ResponseFormat = "base64"
	if resp := do(t, c, r); !resp.JSON || !reflect.DeepEqual(resp.Body, map[string]any{"content": "e/8="}) || accept != "*/*" {
		t.Errorf("%+v accept %q", resp, accept)
	}
	r.ResponseFormat = "text"
	if resp := do(t, c, r); !resp.JSON || !reflect.DeepEqual(resp.Body, map[string]any{"content": "{\ufffd"}) {
		t.Errorf("%+v", resp)
	}
}

func TestPerRequestLimits(t *testing.T) {
	n := 0
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.URL.Path == "/slow" {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}
		w.WriteHeader(503)
	})
	c := newClient(t, Config{BaseURL: url})
	noWait(c)
	r := get("/")
	r.Retry = &Retry{MaxAttempts: 2}
	if do(t, c, r); n != 2 {
		t.Errorf("%d attempts, want 2", n)
	}
	r = Request{Method: "GET", Path: "/slow", Timeout: 30 * time.Millisecond, Retry: &Retry{MaxAttempts: 1}}
	start := time.Now()
	if _, err := c.Do(ctx, r); err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("%v after %s", err, time.Since(start))
	}
}
