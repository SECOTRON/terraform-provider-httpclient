// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/fakeapi"
)

// created returns an API holding o, and o with its captures filled in.
func created(t *testing.T, o Object) (*fakeapi.API, *Engine, Object) {
	t.Helper()
	api := fakeapi.New(t)
	e := newEngine(t, api.URL)
	out := e.Create(ctx, o, Secret{})
	if out.Err != nil {
		t.Fatal(out.Err)
	}
	o.Captured = out.Captured
	api.Forget()
	return api, e, o
}

func TestUpdateSendsMergedBody(t *testing.T) {
	api, e, o := created(t, rpcObject())
	o.Body = m{"Domain": "a.example", "Owners": []any{"x"}}
	got := e.Update(ctx, o, Secret{Body: m{"Key": "secret-key"}}, true)
	if got.Err != nil || !got.Save || !reflect.DeepEqual(got.Body, o.Body) || len(got.Warnings) != 0 {
		t.Fatalf("%+v", got)
	}
	want := m{"Domain": "a.example", "Owners": []any{"x"}, "DomainID": "id-1", "Key": "secret-key"}
	if r := api.Requests("update"); len(r) != 1 || !reflect.DeepEqual(r[0].Body, want) {
		t.Errorf("%+v", r)
	}
}

func TestUpdateWithoutWrite(t *testing.T) {
	api, e, o := created(t, restObject())
	o.Capture["rev"] = "read.revision"
	got := e.Update(ctx, o, Secret{}, false)
	if got.Err != nil || !got.Save || got.Captured["rev"] != json.Number("1") {
		t.Errorf("%+v", got)
	}
	if r := api.Requests(); len(r) != 1 || r[0].Op != "read" {
		t.Errorf("%+v", r)
	}
	api.Fail("read", 1, 403)
	if got := e.Update(ctx, o, Secret{}, false); got.Err == nil || got.Save {
		t.Errorf("a failed read must keep the old settings: %+v", got)
	}
}

func TestUpdateRetries(t *testing.T) {
	for method, want := range map[string]int{"PUT": 3, "PATCH": 1} {
		api, e, o := created(t, restObject())
		o.Update.Method = method
		api.Fail("update", 2, 503)
		got := e.Update(ctx, o, Secret{}, true)
		if n := len(api.Requests("update")); n != want || (got.Err == nil) != (method == "PUT") || got.Save != (method == "PUT") {
			t.Errorf("%s: %d requests, %+v", method, n, got)
		}
	}
}

func TestUpdateKeepsPlannedCaptures(t *testing.T) {
	api, e, o := created(t, func() Object {
		o := restObject()
		o.Capture["rev"] = "read.revision"
		return o
	}())
	api.Set("1", "revision", 5)
	if got := e.Update(ctx, o, Secret{}, true); got.Captured["rev"] != json.Number("1") {
		t.Errorf("the plan promised 1, got %v", got.Captured["rev"])
	}
}

func TestUpdateReplacesStaleCaptures(t *testing.T) {
	api, e, o := created(t, func() Object {
		o := restObject()
		o.Capture["rev"] = "read.revision"
		return o
	}())
	api.Set("1", "revision", 5)
	o.Stale = []string{"rev"}
	if got := e.Update(ctx, o, Secret{}, true); got.Captured["rev"] != json.Number("5") {
		t.Errorf("got %v", got.Captured["rev"])
	}
}

func TestUpdateReadFailure(t *testing.T) {
	api, e, o := created(t, restObject())
	api.Fail("read", 99, 403)
	if got := e.Update(ctx, o, Secret{}, true); got.Err != nil || !got.Save || len(got.Warnings) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestUpdatePoll(t *testing.T) {
	api, e, o := created(t, restObject())
	o.Update.Poll = &Poll{Op: Op{Path: "/jobs/{captured.id}"}, Until: "state == 'done'"}
	api.RunFor(2)
	if got := e.Update(ctx, o, Secret{}, true); got.Err != nil || len(api.Requests("job")) != 3 {
		t.Errorf("%+v", got)
	}
}

func TestUpdateOfVanishedObject(t *testing.T) {
	api, e, o := created(t, restObject())
	api.HideFor(1000)
	got := e.Update(ctx, o, Secret{}, true)
	wantErr(t, got.Err, "cannot be found")
	if got.Save {
		t.Error("saved")
	}
}

func TestDelete(t *testing.T) {
	for _, c := range []struct {
		name   string
		object func() Object
		setup  func(*fakeapi.API, *Object)
		err    []string
		polls  int
	}{
		{"deletes", restObject, func(*fakeapi.API, *Object) {}, nil, 0},
		{"rpc", rpcObject, func(*fakeapi.API, *Object) {}, nil, 0},
		{"already gone", restObject, func(a *fakeapi.API, _ *Object) { a.Delete("1") }, nil, 0},
		{"rpc already gone, as a read confirms", rpcObject, func(a *fakeapi.API, _ *Object) { a.Delete("a.example") }, nil, 1},
		{"refused", rpcObject, func(a *fakeapi.API, _ *Object) { a.FailWith("delete", 1, 200, `{"Success":false,"Message":"in use"}`) }, []string{"in use"}, 0},
		{"retries", restObject, func(a *fakeapi.API, _ *Object) { a.Fail("delete", 2, 503) }, nil, 0},
		{"polls until absent", restObject, func(a *fakeapi.API, o *Object) {
			o.Delete.Poll = &Poll{Op: Op{Path: "/objects/{captured.id}"}}
			a.FailWith("read", 2, 200, `{"state":"deleting"}`)
		}, nil, 3},
		{"polls a job", restObject, func(a *fakeapi.API, o *Object) {
			o.Delete.Poll = &Poll{Op: Op{Path: "/jobs/1"}, Until: "state == 'done'"}
			a.RunFor(1)
		}, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			api, e, o := created(t, c.object())
			c.setup(api, &o)
			err := e.Delete(ctx, o)
			if c.err != nil {
				wantErr(t, err, c.err...)
				return
			}
			if err != nil || api.Len() != 0 || len(api.Requests("read")) != c.polls {
				t.Errorf("%v, %d left, %d reads", err, api.Len(), len(api.Requests("read")))
			}
		})
	}
}

// The response to a delete has another shape than the response to a read, so
// read.absent.when must not be applied to it.
func TestDeleteRefusedIsNeverAbsent(t *testing.T) {
	for name, c := range map[string]struct {
		when, body string
		status     int
	}{
		"success flag":      {"Success == `false`", `{"Success":false,"Message":"not allowed"}`, 200},
		"missing field":     {"name == null", `{"Success":false,"Message":"not allowed"}`, 200},
		"client error":      {"items[0] == null && name == null", `{"error":"not allowed"}`, 409},
		"wrong delete path": {"name == null", `{"error":"not allowed"}`, 404},
	} {
		t.Run(name, func(t *testing.T) {
			api, e, o := created(t, restObject())
			o.Read.Absent.When = c.when
			o.Delete.SuccessWhen = "Success"
			api.FailWith("delete", 9, c.status, c.body)
			wantErr(t, e.Delete(ctx, o), "not allowed")
			if api.Len() != 1 {
				t.Error("the object should still exist")
			}
		})
	}
	t.Run("an expression that only fits a read does not break a good delete", func(t *testing.T) {
		_, e, o := created(t, restObject())
		o.Read.Absent.When = "length(items) == `0`"
		if err := e.Delete(ctx, o); err != nil {
			t.Error(err)
		}
	})
	t.Run("a job poll", func(t *testing.T) {
		api, e, o := created(t, restObject())
		o.Read.Absent.When = "name == null"
		o.Delete.Poll = &Poll{Op: Op{Path: "/jobs/1"}, Until: "state == 'done'", FailWhen: "state == 'failed'"}
		api.FailWith("job", 9, 200, `{"state":"failed"}`)
		wantErr(t, e.Delete(ctx, o), "fail_when")
	})
}

// read.absent.status describes a read. A delete that fails with the same status
// has not deleted anything.
func TestDeleteIgnoresOtherAbsentStatuses(t *testing.T) {
	for _, status := range []int{400, 500} {
		t.Run(fmt.Sprintf("failed delete %d", status), func(t *testing.T) {
			api, e, o := created(t, restObject())
			o.Read.Absent.Status = []int{status}
			api.FailWith("delete", 99, status, "")
			wantErr(t, e.Delete(ctx, o), fmt.Sprint(status))
			if api.Len() != 1 {
				t.Error("the object should still exist")
			}
		})
	}
	t.Run("an outage does not confirm a delete", func(t *testing.T) {
		api, e, o := created(t, restObject())
		o.Read.Absent.Status = []int{500}
		api.FailWith("delete", 99, 500, "")
		api.FailWith("read", 99, 500, "")
		wantErr(t, e.Delete(ctx, o), "500")
	})
	t.Run("a job that fails", func(t *testing.T) {
		api, e, o := created(t, restObject())
		o.Read.Absent.Status = []int{500}
		o.Delete.Poll = &Poll{Op: Op{Path: "/jobs/1"}, Until: "state == 'done'"}
		api.FailWith("job", 99, 500, "")
		wantErr(t, e.Delete(ctx, o), "500")
	})
	t.Run("a poll of the object itself ends", func(t *testing.T) {
		api, e, o := created(t, restObject())
		o.Read.Absent.Status = []int{500}
		o.Delete.Poll = &Poll{Op: Op{Path: "/objects/{captured.id}"}}
		api.FailWith("read", 99, 500, "")
		if err := e.Delete(ctx, o); err != nil {
			t.Error(err)
		}
	})
	t.Run("already gone, as a read confirms", func(t *testing.T) {
		api, e, o := created(t, restObject())
		o.Read.Absent.Status = []int{400}
		api.FailWith("delete", 99, 400, "")
		api.FailWith("read", 99, 400, "")
		if err := e.Delete(ctx, o); err != nil {
			t.Error(err)
		}
	})
}

func TestWritesRejectHTML(t *testing.T) {
	const page = "<!DOCTYPE html><html>Please sign in</html>"
	api, e, o := created(t, restObject())
	api.FailWith("delete", 1, 200, page)
	wantErr(t, e.Delete(ctx, o), "HTML", "response_format")
	api.FailWith("update", 1, 200, page)
	if got := e.Update(ctx, o, Secret{}, true); got.Save {
		t.Error("saved")
	} else {
		wantErr(t, got.Err, "HTML")
	}
	api.FailWith("create", 1, 200, page)
	if got := e.Create(ctx, o, Secret{}); got.Save {
		t.Error("saved")
	} else {
		wantErr(t, got.Err, "HTML", "may exist")
	}
	api.FailWith("update", 1, 200, "OK")
	if got := e.Update(ctx, o, Secret{}, true); got.Err != nil {
		t.Errorf("plain text is a valid answer to a write: %v", got.Err)
	}
}

func TestDeleteWithNullCapture(t *testing.T) {
	api, e, o := created(t, restObject())
	o.Captured = m{"id": nil}
	wantErr(t, e.Delete(ctx, o), "captured.id", "null")
	o = restObject()
	o.Captured = m{"id": "1"}
	o.Capture["job"] = "created.job"
	o.Captured["job"] = nil
	o.Delete.Poll = &Poll{Op: Op{Path: "/jobs/{captured.job}"}, Until: "state == 'done'"}
	wantErr(t, e.Delete(ctx, o), "captured.job")
	if n := len(api.Requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestDeleteWithoutOperation(t *testing.T) {
	api, e, o := created(t, restObject())
	o.Delete = nil
	if err := e.Delete(ctx, o); err != nil || len(api.Requests()) != 0 {
		t.Error(err)
	}
}
