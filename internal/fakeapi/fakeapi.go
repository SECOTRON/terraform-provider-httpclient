// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package fakeapi is an in-process HTTP API for tests.
//
// REST style: POST /objects, then GET, PUT, PATCH and DELETE /objects/{id}.
// GET /jobs/{id} reports {"state": "running"} and later {"state": "done"}.
//
// RPC style, modelled on EZCA's published API description: every call is a POST or
// DELETE under /rpc, answers use {"Success", "Message"}, objects are keyed by
// "Domain" and carry a read-only "DomainID".
package fakeapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// Reset, used as a status in Fail, drops the connection after reading the request.
const Reset = 0

// Request is a request the API received.
type Request struct {
	Op, Method, Path string
	Query            url.Values
	Header           http.Header
	Raw              string
	Body             any
}

type failure struct {
	times, status int
	body          string
}

// API is a running fake. Its methods are safe for concurrent use.
type API struct {
	URL string

	mu       sync.Mutex
	objects  map[string]map[string]any
	nextID   int
	fail     map[string]*failure
	hide     int
	missing  int
	running  int
	requests []Request
	custom   map[string]http.HandlerFunc
}

// Handle answers path with h. Its requests are recorded with the path as Op.
func (a *API) Handle(path string, h http.HandlerFunc) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.custom == nil {
		a.custom = map[string]http.HandlerFunc{}
	}
	a.custom[path] = h
}

// New starts an API that stops when the test ends.
func New(t testing.TB) *API {
	a := &API{objects: map[string]map[string]any{}, fail: map[string]*failure{}}
	s := httptest.NewServer(http.HandlerFunc(a.serve))
	t.Cleanup(s.Close)
	a.URL = s.URL
	return a
}

// Fail makes the next calls of op ("create", "read", "update", "delete" or "job")
// answer with status and a body naming it.
func (a *API) Fail(op string, times, status int) {
	a.FailWith(op, times, status, fmt.Sprintf(`{"error":"injected %d"}`, status))
}

// FailWith is Fail with a chosen body.
func (a *API) FailWith(op string, times, status int, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fail[op] = &failure{times, status, body}
}

// HideFor makes the next reads report every object as absent.
func (a *API) HideFor(reads int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hide = reads
}

// MissingStatus makes RPC reads of a missing object answer with an empty status.
func (a *API) MissingStatus(status int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.missing = status
}

// RunFor makes the next job calls report "running".
func (a *API) RunFor(calls int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.running = calls
}

// Get returns a copy of an object, or nil.
func (a *API) Get(id string) map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return maps.Clone(a.objects[id])
}

// Len returns the number of objects.
func (a *API) Len() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.objects)
}

// Set changes one field of an object, as someone outside Terraform would.
func (a *API) Set(id, field string, v any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.objects[id] == nil {
		a.objects[id] = map[string]any{}
	}
	a.objects[id][field] = v
}

// Delete removes an object, as someone outside Terraform would.
func (a *API) Delete(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.objects, id)
}

// Requests returns the received requests, or only those of the given operations.
func (a *API) Requests(ops ...string) []Request {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []Request
	for _, r := range a.requests {
		if len(ops) == 0 || strings.Contains(" "+strings.Join(ops, " ")+" ", " "+r.Op+" ") {
			out = append(out, r)
		}
	}
	return out
}

// Forget clears the recorded requests.
func (a *API) Forget() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.requests = nil
}

func classify(r *http.Request) (op, id string) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	last := parts[len(parts)-1]
	switch parts[0] {
	case "rpc":
		return last, ""
	case "jobs":
		return "job", last
	}
	if len(parts) == 1 {
		return "create", ""
	}
	return map[string]string{"GET": "read", "PUT": "update", "PATCH": "update", "DELETE": "delete"}[r.Method], last
}

func (a *API) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	_ = d.Decode(&body)
	fields, _ := body.(map[string]any)
	op, id := classify(r)

	a.mu.Lock()
	defer a.mu.Unlock()
	if h := a.custom[r.URL.Path]; h != nil {
		a.requests = append(a.requests, Request{r.URL.Path, r.Method, r.URL.Path, r.URL.Query(), r.Header, string(raw), body})
		h(w, r)
		return
	}
	a.requests = append(a.requests, Request{op, r.Method, r.URL.Path, r.URL.Query(), r.Header, string(raw), body})
	if f := a.fail[op]; f != nil && f.times > 0 {
		f.times--
		if f.status == Reset {
			if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = conn.(*net.TCPConn).SetLinger(0)
				_ = conn.Close()
			}
			return
		}
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.body)
		return
	}
	hidden := false
	if op == "read" && a.hide > 0 {
		a.hide--
		hidden = true
	}
	if strings.HasPrefix(r.URL.Path, "/rpc/") {
		a.rpc(w, r, op, fields, hidden)
		return
	}
	a.rest(w, op, id, fields, hidden)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *API) rest(w http.ResponseWriter, op, id string, fields map[string]any, hidden bool) {
	switch op {
	case "job":
		state := "done"
		if a.running > 0 {
			a.running--
			state = "running"
		}
		reply(w, 200, map[string]any{"state": state, "id": id})
		return
	case "create":
		a.nextID++
		id = fmt.Sprint(a.nextID)
		o := map[string]any{"id": id, "revision": 1}
		maps.Copy(o, fields)
		a.objects[id] = o
		w.Header().Set("Location", "/objects/"+id)
		w.Header().Set("X-Object-Id", id)
		reply(w, 201, o)
		return
	}
	o := a.objects[id]
	if o == nil || hidden {
		reply(w, 404, map[string]any{"error": "no such object"})
		return
	}
	switch op {
	case "update":
		maps.Copy(o, fields)
	case "delete":
		delete(a.objects, id)
		w.WriteHeader(204)
		return
	}
	reply(w, 200, o)
}

func (a *API) rpc(w http.ResponseWriter, r *http.Request, op string, fields map[string]any, hidden bool) {
	fail := func(message string) { reply(w, 200, map[string]any{"Success": false, "Message": message}) }
	name, _ := fields["Domain"].(string)
	if op == "delete" {
		name = r.URL.Query().Get("domain")
	}
	o := a.objects[name]
	if op == "create" {
		if o != nil {
			fail("Domain already registered")
			return
		}
		a.nextID++
		o = map[string]any{"DomainID": fmt.Sprintf("id-%d", a.nextID)}
		maps.Copy(o, fields)
		a.objects[name] = o
		reply(w, 200, map[string]any{"Success": true, "Message": "registered"})
		return
	}
	if o == nil || hidden {
		if op == "read" && a.missing != 0 {
			w.WriteHeader(a.missing)
			return
		}
		fail("Domain not found")
		return
	}
	switch op {
	case "read":
		reply(w, 200, o)
	case "update":
		if fields["DomainID"] != o["DomainID"] {
			fail("DomainID does not match")
			return
		}
		maps.Copy(o, fields)
		reply(w, 200, map[string]any{"Success": true, "Message": "updated"})
	case "delete":
		delete(a.objects, name)
		reply(w, 200, map[string]any{"Success": true, "Message": "deleted"})
	}
}
