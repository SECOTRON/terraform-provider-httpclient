// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestAccRequestResource(t *testing.T) {
	h := newHarness(t)
	h.answer("/run", `{"run":{"id":"r1"}}`)
	h.answer("/undo", ``)
	hcl := func(trigger, header string) string {
		return `resource "httpclient_request" "t" {
  path       = "/run"
  body       = { a = 1 }
  headers    = { "X-H" = "` + header + `" }
  select     = "run.id"
  triggers   = { v = "` + trigger + `" }
  on_destroy = { path = "/undo", query = { id = "{captured.output}" } }
  secret_body = { password = "pw" }
}`
	}
	act := func(a plancheck.ResourceActionType) plancheck.PlanCheck {
		return plancheck.ExpectResourceAction("httpclient_request.t", a)
	}
	first := h.apply(hcl("1", "a"), nil, act(plancheck.ResourceActionCreate))
	first.ConfigStateChecks = []statecheck.StateCheck{
		statecheck.ExpectKnownValue("httpclient_request.t", at("output"), text("r1")),
		statecheck.ExpectKnownValue("httpclient_request.t", at("secret_body"), knownvalue.Null()),
	}
	count := func(runs, undos int) func() {
		return func() {
			t.Helper()
			if h.sent("/run") != runs || h.sent("/undo") != undos {
				t.Errorf("%d runs and %d undos, want %d and %d", h.sent("/run"), h.sent("/undo"), runs, undos)
			}
		}
	}
	h.run(first,
		h.apply(hcl("1", "b"), count(1, 0), act(plancheck.ResourceActionUpdate)),
		h.apply(hcl("2", "b"), count(1, 0), act(plancheck.ResourceActionReplace)),
		h.apply(hcl("2", "b"), count(2, 1), act(plancheck.ResourceActionNoop)))
	count(2, 2)()
	if r := h.api.Requests("/run")[0]; r.Method != "POST" || r.Raw != `{"a":1,"password":"pw"}` {
		t.Errorf("%+v", r)
	}
	if r := h.api.Requests("/undo")[0]; r.Method != "DELETE" || r.Query.Get("id") != "r1" {
		t.Errorf("%+v", r)
	}
}

func TestAccRequestResource_FailureIsNotStored(t *testing.T) {
	h := newHarness(t)
	h.api.Handle("/run", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) })
	hcl := `resource "httpclient_request" "t" { path = "/run" }`
	h.run(resource.TestStep{Config: h.config(hcl), ExpectError: regexp.MustCompile("400")},
		h.apply(hcl, func() { h.answer("/run", `{}`) }, plancheck.ExpectResourceAction("httpclient_request.t", plancheck.ResourceActionCreate)))
}

func TestAccRequestAction(t *testing.T) {
	h := newHarness(t)
	h.answer("/notify", ``)
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: h.factories(),
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		Steps: []resource.TestStep{{Config: h.config(`
action "httpclient_request" "notify" {
  config {
    path = "/notify"
    body = { text = "applied" }
  }
}
resource "terraform_data" "t" {
  input = 1
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.httpclient_request.notify]
    }
  }
}`)}}})
	if r := h.api.Requests("/notify"); len(r) != 1 || r[0].Raw != `{"text":"applied"}` || r[0].Method != "POST" {
		t.Errorf("%+v", r)
	}
}

func TestAccObject_WithoutRead(t *testing.T) {
	h := newHarness(t)
	hcl := func(name string) string {
		return strings.Replace(without(rest(`{ name = "`+name+`" }`, "detect_drift = false"), "read"),
			`"created.id"`, `"created_headers.\"x-object-id\""`, 1)
	}
	h.run(h.apply(hcl("a"), nil), h.apply(hcl("a"), nil, does(plancheck.ResourceActionNoop)),
		h.apply(hcl("b"), nil, does(plancheck.ResourceActionUpdate)))
	if h.sent("read") != 0 || h.sent("update") != 1 || h.sent("delete") != 1 {
		t.Errorf("%+v", h.api.Requests())
	}
}

func TestAccObject_MultipartCreate(t *testing.T) {
	h := newHarness(t)
	file := filepath.Join(t.TempDir(), "logo.svg")
	if err := os.WriteFile(file, []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.api.Set("1", "size", 6)
	h.api.Handle("/upload", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"id":"1"}`)) })
	hcl := strings.Replace(rest(`{ size = 6 }`, ""), `create  = { path = "/objects" }`,
		`create  = { path = "/upload", multipart = [{ name = "f", file = "`+file+`" }, { name = "kind", value = "logo" }] }`, 1)
	h.run(h.apply(hcl, nil))
	if r := h.api.Requests("/upload"); len(r) != 1 || !strings.Contains(r[0].Raw, "<svg/>") || !strings.Contains(r[0].Raw, `filename=logo.svg`) || !strings.Contains(r[0].Raw, "logo") {
		t.Errorf("%+v", r)
	}
}

func TestAccRequestResource_BecomesSensitive(t *testing.T) {
	h := newHarness(t)
	h.answer("/run", `{"key":"k1"}`)
	hcl := func(sensitive string) string {
		return `resource "httpclient_request" "t" {
  path      = "/run"
  select    = "key"
  sensitive = ` + sensitive + `
}`
	}
	is := func(name string, want knownvalue.Check) statecheck.StateCheck {
		return statecheck.ExpectKnownValue("httpclient_request.t", at(name), want)
	}
	h.run(h.state(hcl("false"), is("output", text("k1")), is("sensitive_output", knownvalue.Null())),
		h.state(hcl("true"), is("output", knownvalue.Null()), is("sensitive_output", text("k1")), is("response_headers", knownvalue.Null())),
		h.state(hcl("false"), is("output", text("k1")), is("sensitive_output", knownvalue.Null())))
	if n := h.sent("/run"); n != 1 {
		t.Errorf("%d requests", n)
	}
}
