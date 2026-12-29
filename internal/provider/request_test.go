// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

func (h *harness) answer(path, body string) {
	h.api.Handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Kind", "test")
		_, _ = w.Write([]byte(body))
	})
}

func (h *harness) state(hcl string, checks ...statecheck.StateCheck) resource.TestStep {
	return resource.TestStep{Config: h.config(hcl), ConfigStateChecks: checks}
}

func TestAccRequestData(t *testing.T) {
	h := newHarness(t)
	h.answer("/q", `{"data":{"n":9007199254740993,"l":["a"]}}`)
	in := func(want knownvalue.Check, steps ...any) statecheck.StateCheck {
		return statecheck.ExpectKnownValue("data.httpclient_request.t", at(steps...), want)
	}
	h.run(h.state(`data "httpclient_request" "t" {
  method = "POST"
  path   = "/q"
  body   = { a = [1] }
  select = "data"
}`, in(text("a"), "output", "l", 0), in(knownvalue.Int64Exact(200), "status_code"), in(text("test"), "response_headers", "x-kind"), in(knownvalue.Null(), "sensitive_output")),
		h.state(`data "httpclient_request" "t" {
  path      = "/q"
  select    = "data.l"
  sensitive = true
}`, in(text("a"), "sensitive_output", 0), in(knownvalue.Null(), "output"), in(knownvalue.Null(), "response_headers")),
		resource.TestStep{Config: h.config(`data "httpclient_request" "t" {
  path         = "/q"
  success_when = "data.n == ` + "`1`" + `"
}`), ExpectError: regexp.MustCompile("success_when")})
	if r := h.api.Requests("/q")[0]; r.Method != "POST" || r.Raw != `{"a":[1]}` {
		t.Errorf("%+v", r)
	}
}

func TestAccRequestDataPages(t *testing.T) {
	h := newHarness(t)
	h.answer("/p2", `{"items":["b"]}`)
	h.answer("/p1", `{"items":["a"],"next":"/p2"}`)
	h.run(h.state(`data "httpclient_request" "t" {
  path     = "/p1"
  select   = "items"
  paginate = { next = "next" }
}`, statecheck.ExpectKnownValue("data.httpclient_request.t", at("output"), knownvalue.TupleExact([]knownvalue.Check{text("a"), text("b")}))))
}

func TestAccRequestDataValidation(t *testing.T) {
	for name, c := range map[string]struct{ args, want string }{
		"expression": {`select = "a.["`, "JMESPath"},
		"token":      {`body = { a = "{captured.x}" }`, `captures\s+nothing|not\s+available|not\s+declared`},
		"pages":      {`paginate = { max_pages = 0 }`, "max_pages"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.run(resource.TestStep{Config: h.config("data \"httpclient_request\" \"t\" {\n  path = \"/q\"\n  " + c.args + "\n}"),
				PlanOnly: true, ExpectError: regexp.MustCompile("(?s)" + c.want)})
		})
	}
}

func TestAccRequestEphemeral(t *testing.T) {
	h, c := newHarness(t), newCLI(t)
	h.answer("/token", `{"access":{"token":"short-lived"}}`)
	h.answer("/renew", ``)
	h.answer("/close", ``)
	c.config(h.config(strings.ReplaceAll(`
ephemeral "httpclient_request" "token" {
  method         = "POST"
  path           = "/token"
  body           = { user = "u" }
  select         = "access.token"
  renew          = { method = "POST", path = "/renew", body = { token = "{captured.output}" } }
  renew_interval = "1s"
  close          = { method = "DELETE", path = "/close", query = { token = "{captured.output}" } }
}
provider "httpclient" {
  alias    = "api"
  base_url = "BASE"
  auth     = { bearer_token = ephemeral.httpclient_request.token.output }
}
resource "terraform_data" "wait" {
  provisioner "local-exec" { command = "sleep 3" }
}
`, "BASE", h.api.URL) + strings.Replace(rest(`{ name = "a" }`, "provider = httpclient.api"), "body ", "depends_on = [terraform_data.wait]\n  body ", 1)))
	seen := c.must("apply", "-auto-approve")
	if r := h.api.Requests("create"); len(r) != 1 || r[0].Header.Get("Authorization") != "Bearer short-lived" {
		t.Errorf("%+v", r)
	}
	renews, closes := h.api.Requests("/renew"), h.api.Requests("/close")
	if len(renews) == 0 || renews[0].Raw != `{"token":"short-lived"}` {
		t.Errorf("renew %+v", renews)
	}
	if len(closes) != h.sent("/token") || closes[0].Query.Get("token") != "short-lived" {
		t.Errorf("%d closes for %d tokens", len(closes), h.sent("/token"))
	}
	if seen += c.must("state", "pull"); strings.Contains(seen, "short-lived") {
		t.Error("the token was stored or shown")
	}
}
