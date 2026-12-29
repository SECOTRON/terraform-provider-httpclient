// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/fakeapi"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
)

var ctx = context.Background()

type m = map[string]any

// newEngine returns an engine whose waits only advance a fake clock.
func newEngine(t *testing.T, url string) *Engine {
	t.Helper()
	c, err := httpx.New(httpx.Config{BaseURL: url, Retry: httpx.Retry{MinWait: time.Millisecond, MaxWait: time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(c)
	now := time.Unix(0, 0)
	e.now = func() time.Time { return now }
	e.sleep = func(ctx context.Context, d time.Duration) error {
		now = now.Add(d)
		return ctx.Err()
	}
	return e
}

func restObject() Object {
	return Object{
		Body:    m{"name": "a"},
		Create:  Op{Method: "POST", Path: "/objects"},
		Read:    &ReadOp{Op: Op{Method: "GET", Path: "/objects/{captured.id}"}},
		Update:  &Op{Method: "PATCH", Path: "/objects/{captured.id}"},
		Delete:  &Op{Method: "DELETE", Path: "/objects/{captured.id}"},
		Capture: map[string]string{"id": "created.id"},
	}
}

func rpcObject() Object {
	return Object{
		Body:   m{"Domain": "a.example", "Owners": []any{}},
		Create: Op{Method: "POST", Path: "/rpc/create", SuccessWhen: "Success"},
		Read: &ReadOp{Op: Op{Method: "POST", Path: "/rpc/read", Body: m{"Domain": "a.example"}},
			Absent: Absent{When: "Success == `false` && Message == 'Domain not found'"}},
		Update:  &Op{Method: "POST", Path: "/rpc/update", SuccessWhen: "Success", ExtraBody: m{"DomainID": "{captured.id}"}},
		Delete:  &Op{Method: "DELETE", Path: "/rpc/delete", Query: map[string]string{"domain": "a.example"}, SuccessWhen: "Success"},
		Capture: map[string]string{"id": "read.DomainID"},
	}
}

func wantErr(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want an error containing %q", parts)
	}
	for _, p := range parts {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error %q does not contain %q", err, p)
		}
	}
}

func TestCreateOutcomes(t *testing.T) {
	poll := func(o *Object) {
		o.Create.Poll = &Poll{Op: Op{Method: "GET", Path: "/jobs/{captured.id}"}, Until: "state == 'done'", FailWhen: "state == 'failed'"}
	}
	for _, c := range []struct {
		name     string
		object   func() Object
		setup    func(*fakeapi.API, *Object)
		save     bool
		err      string // part of the error, "" for none
		warnings int
		captured m
	}{
		{"success", restObject, func(*fakeapi.API, *Object) {}, true, "", 0, m{"id": "1"}},
		{"rpc success", rpcObject, func(*fakeapi.API, *Object) {}, true, "", 0, m{"id": "id-1"}},
		{"rejected", restObject, func(a *fakeapi.API, _ *Object) { a.Fail("create", 1, 400) }, false, "injected 400", 0, nil},
		{"gateway error may have created", restObject, func(a *fakeapi.API, _ *Object) { a.Fail("create", 1, 504) }, false, "may exist", 0, nil},
		{"success_when false", rpcObject, func(a *fakeapi.API, _ *Object) { a.Set("a.example", "x", 1) }, false, "already registered", 0, nil},
		{"connection lost", restObject, func(a *fakeapi.API, _ *Object) { a.Fail("create", 1, fakeapi.Reset) }, false, "may exist", 0, nil},
		{"poll finishes", restObject, func(a *fakeapi.API, o *Object) { poll(o); a.RunFor(3) }, true, "", 0, m{"id": "1"}},
		{"poll fails", restObject, func(a *fakeapi.API, o *Object) { poll(o); a.FailWith("job", 1, 200, `{"state":"failed"}`) }, true, "untaint", 0, m{"id": "1"}},
		{"poll times out", restObject, func(a *fakeapi.API, o *Object) { poll(o); a.RunFor(1000) }, true, "untaint", 0, m{"id": "1"}},
		{"read fails", rpcObject, func(a *fakeapi.API, _ *Object) { a.Fail("read", 99, 403) }, true, "", 2, m{"id": nil}},
		{"absent for a while", restObject, func(a *fakeapi.API, _ *Object) { a.HideFor(3) }, true, "", 0, m{"id": "1"}},
		{"absent for the settle period", restObject, func(a *fakeapi.API, _ *Object) { a.HideFor(1000) }, true, "duplicate", 0, m{"id": "1"}},
		{"unresolved capture", restObject, func(_ *fakeapi.API, o *Object) { o.Capture["x"] = "read.nope" }, true, "", 1, m{"id": "1", "x": nil}},
		{"no read", restObject, func(_ *fakeapi.API, o *Object) { o.Read = nil }, true, "", 0, m{"id": "1"}},
		{"field missing from the read", restObject, func(_ *fakeapi.API, o *Object) { o.Read.Select = "{id: id}" }, true, "", 1, m{"id": "1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := fakeapi.New(t)
			o := c.object()
			c.setup(api, &o)
			got := newEngine(t, api.URL).Create(ctx, o, Secret{})
			if got.Save != c.save {
				t.Errorf("Save = %v", got.Save)
			}
			if c.err == "" && got.Err != nil {
				t.Errorf("error: %v", got.Err)
			} else if c.err != "" {
				wantErr(t, got.Err, c.err)
			}
			if len(got.Warnings) != c.warnings {
				t.Errorf("warnings: %q", got.Warnings)
			}
			if c.save && (!reflect.DeepEqual(got.Captured, c.captured) || !reflect.DeepEqual(got.Body, o.Body)) {
				t.Errorf("captured %v, body %v", got.Captured, got.Body)
			}
			if o.Read == nil && len(api.Requests("read")) != 0 {
				t.Error("read was sent")
			}
		})
	}
}

func TestCreateWarnsAboutDifferentFields(t *testing.T) {
	api := fakeapi.New(t)
	o := restObject()
	o.Read.Select = "{name: 'other'}"
	got := newEngine(t, api.URL).Create(ctx, o, Secret{})
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "name") || !strings.Contains(got.Warnings[0], "ignore_drift") {
		t.Errorf("%q", got.Warnings)
	}
}

func TestCreateSendsMergedBodyAndHidesSecrets(t *testing.T) {
	api := fakeapi.New(t)
	o := restObject()
	o.Create.ExtraBody = m{"extra": true}
	o.Create.Headers = map[string]string{"X-Op": "op-header"}
	secret := Secret{Body: m{"password": "hunter22", "pin": json.Number("987654")}, Headers: map[string]string{"X-Secret": "header-secret"}}
	newEngine(t, api.URL).Create(ctx, o, secret)
	r := api.Requests("create")[0]
	if want := (m{"name": "a", "extra": true, "password": "hunter22", "pin": json.Number("987654")}); !reflect.DeepEqual(r.Body, want) {
		t.Errorf("body %v", r.Body)
	}
	if r.Header.Get("X-Secret") != "header-secret" || r.Header.Get("X-Op") != "op-header" {
		t.Errorf("headers %v", r.Header)
	}
	api.FailWith("create", 1, 400, `bad hunter22 987654 header-secret op-header`)
	got := newEngine(t, api.URL).Create(ctx, o, secret)
	wantErr(t, got.Err, "bad *** *** *** ***", "POST /objects", "400")
}

func TestCreateOtherBodyFormats(t *testing.T) {
	api := fakeapi.New(t)
	o := restObject()
	text := "<a>{{x}}</a>"
	o.Create.Payload = &httpx.Payload{Text: &text}
	o.Read = nil
	if got := newEngine(t, api.URL).Create(ctx, o, Secret{}); got.Err != nil {
		t.Fatal(got.Err)
	}
	if r := api.Requests("create")[0]; r.Raw != "<a>{x}</a>" {
		t.Errorf("sent %q", r.Raw)
	}
	wantErr(t, newEngine(t, api.URL).Create(ctx, o, Secret{Body: m{"a": "b"}}).Err, "secret_body")
}

func TestCaptureFromHeaders(t *testing.T) {
	api := fakeapi.New(t)
	o := restObject()
	o.Capture = map[string]string{"id": `created_headers."x-object-id"`}
	if got := newEngine(t, api.URL).Create(ctx, o, Secret{}); got.Err != nil || got.Captured["id"] != "1" {
		t.Errorf("%+v", got)
	}
}

func TestRead(t *testing.T) {
	for _, c := range []struct {
		name   string
		object func() Object
		setup  func(*fakeapi.API, *Object)
		exists bool
		err    []string
		body   any
	}{
		{"unchanged", restObject, func(*fakeapi.API, *Object) {}, true, nil, m{"name": "a"}},
		{"drift", restObject, func(a *fakeapi.API, _ *Object) { a.Set("1", "name", "b") }, true, nil, m{"name": "b"}},
		{"absent by status", restObject, func(a *fakeapi.API, _ *Object) { a.Delete("1") }, false, nil, nil},
		{"absent by expression", rpcObject, func(a *fakeapi.API, _ *Object) { a.Delete("a.example") }, false, nil, nil},
		{"absent expression sees the unselected body", rpcObject, func(a *fakeapi.API, o *Object) { a.Delete("a.example"); o.Read.Select = "Data" }, false, nil, nil},
		{"404 is an error when another status means absent", restObject, func(a *fakeapi.API, o *Object) { a.Delete("1"); o.Read.Absent.Status = []int{410} }, false, []string{"404"}, nil},
		{"403", restObject, func(a *fakeapi.API, _ *Object) { a.Fail("read", 1, 403) }, false, []string{"GET /objects/1", "403", "injected"}, nil},
		{"absent expression cannot turn a server error into absence", restObject,
			func(a *fakeapi.API, o *Object) { a.Fail("read", 99, 500); o.Read.Absent.When = "!name" }, false, []string{"500"}, nil},
		{"absent expression cannot turn a login error into absence", restObject,
			func(a *fakeapi.API, o *Object) { a.Fail("read", 99, 401); o.Read.Absent.When = "!name" }, false, []string{"401"}, nil},
		{"absent expression cannot turn a rejected request into absence", restObject,
			func(a *fakeapi.API, o *Object) { a.Fail("read", 99, 422); o.Read.Absent.When = "!name" }, false, []string{"422"}, nil},
		{"absent expression on an error status that is listed", restObject, func(a *fakeapi.API, o *Object) {
			a.Fail("read", 99, 422)
			o.Read.Absent.When = "!name"
			o.Read.SuccessStatus = []int{200, 422}
		}, false, nil, nil},
		{"recovers", restObject, func(a *fakeapi.API, _ *Object) { a.Fail("read", 1, 503) }, true, nil, m{"name": "a"}},
		{"success_when false", restObject, func(_ *fakeapi.API, o *Object) { o.Read.SuccessWhen = "name == 'z'" }, false, []string{"success_when"}, nil},
		{"select null", restObject, func(_ *fakeapi.API, o *Object) { o.Read.Select = "nope" }, false, []string{"select", "null"}, nil},
		{"not JSON", restObject, func(a *fakeapi.API, _ *Object) { a.FailWith("read", 1, 200, "<html>login</html>") }, false, []string{"not JSON", "200", "login"}, nil},
		{"empty", restObject, func(a *fakeapi.API, _ *Object) { a.FailWith("read", 1, 200, "") }, false, []string{"empty"}, nil},
		{"unexpected success status", restObject, func(_ *fakeapi.API, o *Object) { o.Read.SuccessStatus = []int{202} }, false, []string{"200"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := fakeapi.New(t)
			e := newEngine(t, api.URL)
			o := c.object()
			created := e.Create(ctx, o, Secret{})
			if created.Err != nil {
				t.Fatal(created.Err)
			}
			o.Captured = created.Captured
			c.setup(api, &o)
			got := e.Read(ctx, o)
			if c.err != nil {
				wantErr(t, got.Err, c.err...)
				if got.Save {
					t.Error("a failed read must not be saved")
				}
				return
			}
			if got.Err != nil || got.Exists != c.exists || c.exists && !reflect.DeepEqual(got.Body, c.body) {
				t.Errorf("%+v", got)
			}
		})
	}
}

func TestReadCaptures(t *testing.T) {
	api := fakeapi.New(t)
	e := newEngine(t, api.URL)
	o := restObject()
	o.Capture["rev"] = "read.revision"
	o.Capture["gone"] = "read.gone"
	api.Set("1", "gone", "g")
	o.Captured = e.Create(ctx, o, Secret{}).Captured
	api.Set("1", "revision", 2)
	api.Set("1", "id", "changed")
	o.Captured["gone"] = "kept"
	got := e.Read(ctx, o)
	if want := (m{"id": "1", "rev": json.Number("2"), "gone": "kept"}); !reflect.DeepEqual(got.Captured, want) {
		t.Errorf("captured %v, want %v", got.Captured, want)
	}
}

func TestReadWithoutSettings(t *testing.T) {
	api := fakeapi.New(t)
	o := restObject()
	o.Read = nil
	got := newEngine(t, api.URL).Read(ctx, o)
	if got.Err != nil || !got.Exists || !got.Save || !reflect.DeepEqual(got.Body, o.Body) || len(api.Requests()) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestCaptureSource(t *testing.T) {
	for in, want := range map[string]string{"created.id": "created", "created": "created", `created_headers.location`: "created_headers", "read[0].x": "read", "read | [0]": "read"} {
		if got, err := CaptureSource(in); err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"id", "reader.x", "body.x", ""} {
		if _, err := CaptureSource(in); err == nil {
			t.Errorf("%s: accepted", in)
		}
	}
}

func TestCancelledPoll(t *testing.T) {
	api := fakeapi.New(t)
	api.RunFor(1000)
	o := restObject()
	o.Create.Poll = &Poll{Op: Op{Method: "GET", Path: "/jobs/1"}, Until: "state == 'done'"}
	e := newEngine(t, api.URL)
	ctx, cancel := context.WithCancel(ctx)
	e.sleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	if got := e.Create(ctx, o, Secret{}); got.Err == nil || !got.Save {
		t.Errorf("%+v", got)
	}
}
