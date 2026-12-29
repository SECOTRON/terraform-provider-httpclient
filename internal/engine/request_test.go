// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package engine

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/fakeapi"
)

func answer(status int, body string, headers ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}
}

func TestRequest(t *testing.T) {
	api := fakeapi.New(t)
	e := newEngine(t, api.URL)
	api.Handle("/x", answer(200, `{"a":{"b":"c"}}`, "X-Y", "z", "Set-Cookie", "session"))
	got, err := e.Request(ctx, Request{Op: Op{Method: "POST", Path: "/x", Body: m{"q": "{captured.output}"}}, Select: "a", Captured: m{"output": "o"}}, Secret{})
	if err != nil || got.Status != 200 || !reflect.DeepEqual(got.Output, m{"b": "c"}) || got.Headers["x-y"] != "z" {
		t.Errorf("%+v %v", got, err)
	}
	if _, ok := got.Headers["set-cookie"]; ok {
		t.Error("cookies are credentials and must not be exposed")
	}
	if r := api.Requests("/x")[0]; !reflect.DeepEqual(r.Body, m{"q": "o"}) {
		t.Errorf("sent %v", r.Body)
	}
	api.Handle("/x", answer(204, ""))
	if got, err := e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/x"}}, Secret{}); err != nil || got.Output != nil || got.Status != 204 {
		t.Errorf("%+v %v", got, err)
	}
	api.Handle("/x", answer(200, "<html>"))
	_, err = e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/x"}}, Secret{})
	wantErr(t, err, "not JSON", "response_format")
	got, err = e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/x", ResponseFormat: "text"}}, Secret{})
	if err != nil || !reflect.DeepEqual(got.Output, m{"content": "<html>"}) {
		t.Errorf("%+v %v", got, err)
	}
	api.Handle("/x", answer(200, `{"ok":false}`))
	_, err = e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/x", SuccessWhen: "ok"}}, Secret{})
	wantErr(t, err, "success_when")
}

func TestRequestHidesCapturedOutput(t *testing.T) {
	api := fakeapi.New(t)
	api.Handle("/close", answer(400, `cannot close short-lived-token`))
	_, err := newEngine(t, api.URL).Request(ctx, Request{Op: Op{Method: "POST", Path: "/close"}, Captured: m{"output": m{"t": "short-lived-token"}}}, Secret{})
	wantErr(t, err, "cannot close ***")
}

func TestHiddenRequestNeverShowsTheResponse(t *testing.T) {
	const secret = "sk-planted-secret"
	api := fakeapi.New(t)
	e := newEngine(t, api.URL)
	api.Handle("/x", answer(200, `{"key":"`+secret+`"}`))
	api.Handle("/bad", answer(400, secret))
	for name, r := range map[string]Request{
		"select":      {Op: Op{Method: "GET", Path: "/x"}, Select: "nope"},
		"success":     {Op: Op{Method: "GET", Path: "/x", SuccessWhen: "ok"}},
		"not boolean": {Op: Op{Method: "GET", Path: "/x", SuccessWhen: "key"}},
		"status":      {Op: Op{Method: "GET", Path: "/bad"}},
		"page":        {Op: Op{Method: "GET", Path: "/x"}, Page: &Page{Next: "next"}},
		"poll":        {Op: Op{Method: "GET", Path: "/x", Poll: &Poll{Op: Op{Path: "/bad"}, Until: "ok"}}},
	} {
		r.Hide = true
		_, err := e.Request(ctx, r, Secret{})
		wantErr(t, err, "not shown")
		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRequestPoll(t *testing.T) {
	api := fakeapi.New(t)
	e := newEngine(t, api.URL)
	api.Handle("/x", answer(202, `{"job":"7"}`))
	api.RunFor(2)
	r := Request{Op: Op{Method: "POST", Path: "/x", Poll: &Poll{Op: Op{Path: "/jobs/{captured.output}"}, Until: "state == 'done'"}}, Select: "job"}
	if got, err := e.Request(ctx, r, Secret{}); err != nil || got.Output != "7" || len(api.Requests("job")) != 3 {
		t.Errorf("%+v %v", got, err)
	}
	api.RunFor(1 << 20)
	got, err := e.Request(ctx, r, Secret{})
	wantErr(t, err, "did not finish")
	if !got.Sent {
		t.Error("the call itself succeeded")
	}
}

func TestPagination(t *testing.T) {
	api := fakeapi.New(t)
	e := newEngine(t, api.URL)
	want := []any{"a", "b", "c"}
	api.Handle("/abs", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("p") {
		case "":
			answer(200, `{"items":["a"],"next":"`+api.URL+`/abs?p=2"}`)(w, r)
		case "2":
			answer(200, `{"items":["b"],"next":"?p=3"}`)(w, r)
		default:
			answer(200, `{"items":["c"],"next":null}`)(w, r)
		}
	})
	api.Handle("/cursor", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("size") != "1" {
			t.Error("the other query parameters were lost")
		}
		switch r.URL.Query().Get("after") {
		case "":
			answer(200, `{"items":["a","b"],"cursor":12}`)(w, r)
		default:
			answer(200, `{"items":["c"],"cursor":""}`)(w, r)
		}
	})
	api.Handle("/link", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "" {
			answer(200, `{"items":["a","b"]}`, "Link", `<`+api.URL+`/link?page=9>; rel="last", </link?page=2>; rel="next"`)(w, r)
			return
		}
		answer(200, `{"items":["c"]}`, "Link", `</link>; rel="first"`)(w, r)
	})
	for _, r := range []Request{
		{Op: Op{Method: "GET", Path: "/abs"}, Page: &Page{Next: "next"}},
		{Op: Op{Method: "GET", Path: "/cursor", Query: map[string]string{"size": "1"}}, Page: &Page{Next: "cursor", Param: "after"}},
		{Op: Op{Method: "GET", Path: "/link"}, Page: &Page{}},
	} {
		r.Select = "items"
		if got, err := e.Request(ctx, r, Secret{}); err != nil || !reflect.DeepEqual(got.Output, want) {
			t.Errorf("%s: %+v %v", r.Path, got.Output, err)
		}
	}

	r := Request{Op: Op{Method: "GET", Path: "/abs"}, Select: "items", Page: &Page{Next: "next", MaxPages: 2}}
	_, err := e.Request(ctx, r, Secret{})
	wantErr(t, err, "max_pages")
	api.Handle("/evil", answer(200, `{"items":[],"next":"https://evil.example/x"}`))
	_, err = e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/evil"}, Select: "items", Page: &Page{Next: "next"}}, Secret{})
	wantErr(t, err, "another host")
	_, err = e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/abs"}, Page: &Page{Next: "next"}}, Secret{})
	wantErr(t, err, "list")
}

func TestCapturedLink(t *testing.T) {
	api := fakeapi.New(t)
	e := newEngine(t, api.URL+"/v1")
	api.Handle("/v1/things/7", answer(200, `{}`))
	for _, link := range []string{"/v1/things/7", api.URL + "/v1/things/7"} {
		api.Forget()
		r := Request{Op: Op{Method: "GET", Path: "{captured.self}", Query: map[string]string{"full": "1"}}, Captured: m{"self": link}}
		if _, err := e.Request(ctx, r, Secret{}); err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		if got := api.Requests("/v1/things/7"); len(got) != 1 || got[0].Query.Get("full") != "1" {
			t.Errorf("%s: %+v", link, got)
		}
	}
	for link, want := range map[string]string{"https://evil.example/x": "another host", "//evil.example/x": "another host", "/": "does not name an object", api.URL: "does not name an object"} {
		api.Forget()
		_, err := e.Request(ctx, Request{Op: Op{Method: "DELETE", Path: "{captured.self}"}, Captured: m{"self": link}}, Secret{})
		wantErr(t, err, want)
		if len(api.Requests()) != 0 {
			t.Errorf("%s: a request was sent", link)
		}
	}
	// A token beside other text is one escaped segment, as before.
	api.Handle("/v1/a//b", answer(500, ``))
	if _, err := e.Request(ctx, Request{Op: Op{Method: "GET", Path: "/a/{captured.self}"}, Captured: m{"self": "/b"}}, Secret{}); err == nil {
		t.Error("want an error for the unknown object")
	}
}
