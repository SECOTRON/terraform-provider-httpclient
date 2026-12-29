// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// ezca is the design's EZCA example against the fake API. edit pairs replace text.
func ezca(edit ...string) string {
	return strings.NewReplacer(edit...).Replace(`
resource "httpclient_object" "t" {
  body = {
    Domain = "a.example"
    Owners = [{ ObjectId = "o1", FriendlyName = "PKI" }, { ObjectId = "o2", FriendlyName = "Ops" }]
    Days   = 30
  }
  replace_on = ["Domain"]
  list_keys  = { Owners = "ObjectId" }
  capture    = { domain_id = "read.DomainID" }
  create     = { path = "/rpc/create", success_when = "Success" }
  read = {
    method = "POST"
    path   = "/rpc/read"
    body   = { Domain = "a.example" }
    absent = { when = "Message == 'Domain not found'" }
  }
  update = {
    method       = "POST"
    path         = "/rpc/update"
    extra_body   = { DomainID = "{captured.domain_id}" }
    success_when = "Success"
  }
  delete = { path = "/rpc/delete", query = { domain = "a.example" }, success_when = "Success" }
}
`)
}

// rest is a REST-style object with body attributes attrs and extra arguments.
func rest(body, extra string) string {
	return fmt.Sprintf(`
resource "httpclient_object" "t" {
  body    = %s
  capture = { id = "created.id" }
  create  = { path = "/objects" }
  read    = { path = "/objects/{captured.id}" }
  update  = { method = "PATCH", path = "/objects/{captured.id}" }
  delete  = { path = "/objects/{captured.id}" }
  %s
}
`, body, extra)
}

func without(hcl, argument string) string {
	return regexp.MustCompile(`(?m)^  `+argument+` +=.*\n`).ReplaceAllString(hcl, "")
}

func at(steps ...any) tfjsonpath.Path {
	p := tfjsonpath.New(steps[0].(string))
	for _, s := range steps[1:] {
		switch s := s.(type) {
		case string:
			p = p.AtMapKey(s)
		case int:
			p = p.AtSliceIndex(s)
		}
	}
	return p
}

func planned(want knownvalue.Check, steps ...any) plancheck.PlanCheck {
	return plancheck.ExpectKnownValue("httpclient_object.t", at(steps...), want)
}

func stored(want knownvalue.Check, steps ...any) statecheck.StateCheck {
	return statecheck.ExpectKnownValue("httpclient_object.t", at(steps...), want)
}

func text(s string) knownvalue.Check { return knownvalue.StringExact(s) }

func TestAccObject_EZCALifecycle(t *testing.T) {
	h := newHarness(t)
	step := h.apply(ezca(), nil, does(plancheck.ResourceActionCreate))
	step.ConfigStateChecks = []statecheck.StateCheck{stored(text("id-1"), "captured", "domain_id")}
	h.run(step)
	if h.api.Len() != 0 || h.sent("create") != 1 || h.sent("delete") != 1 {
		t.Errorf("%d objects left, %d creates, %d deletes", h.api.Len(), h.sent("create"), h.sent("delete"))
	}
	if n := h.rec.count(""); n != 0 {
		t.Errorf("unexpected diagnostics %q", h.rec.texts)
	}
}

func TestAccObject_DriftInPlace(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil),
		h.apply(ezca(), func() { h.api.Set("a.example", "Days", 99) },
			does(plancheck.ResourceActionUpdate), planned(text("id-1"), "captured", "domain_id"), before(t, "Days", "99")),
		h.apply(ezca("Days   = 30", "Days   = 31"), func() {
			if got := h.api.Get("a.example")["Days"]; got != json.Number("30") {
				t.Errorf("drift was not repaired: %v", got)
			}
		}, does(plancheck.ResourceActionUpdate)))
}

func TestAccObject_ExtraOwner(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil),
		h.apply(ezca(), func() {
			h.api.Set("a.example", "Owners", []any{ // also in another order
				map[string]any{"ObjectId": "x", "FriendlyName": "Outsider", "ObjectType": "User"},
				map[string]any{"ObjectId": "o2", "FriendlyName": "Ops"}, map[string]any{"ObjectId": "o1", "FriendlyName": "PKI"}})
		}, does(plancheck.ResourceActionUpdate), before(t, "Owners", "Outsider")),
		h.apply(ezca(), func() {
			if got := h.api.Get("a.example")["Owners"].([]any); len(got) != 2 {
				t.Errorf("owners %v", got)
			}
		}, does(plancheck.ResourceActionNoop)))
}

func TestAccObject_ReorderIsNoChange(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil),
		h.apply(ezca(`{ ObjectId = "o1", FriendlyName = "PKI" }, { ObjectId = "o2", FriendlyName = "Ops" }`,
			`{ ObjectId = "o2", FriendlyName = "Ops" }, { ObjectId = "o1", FriendlyName = "PKI" }`), nil, does(plancheck.ResourceActionNoop)))
}

func TestAccObject_Transient503(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil),
		h.apply(ezca(), func() { h.api.Fail("read", 2, 503) }, does(plancheck.ResourceActionNoop)),
		resource.TestStep{PreConfig: func() { h.api.Fail("read", 99, 503) }, Config: h.config(ezca()), PlanOnly: true,
			ExpectError: regexp.MustCompile(`(?s)503.*-refresh=false`)},
		h.apply(ezca(), func() { h.api.Fail("read", 0, 0) }, does(plancheck.ResourceActionNoop)))
}

func TestAccObject_EnvelopeFailure(t *testing.T) {
	h := newHarness(t)
	h.run(resource.TestStep{PreConfig: func() { h.api.FailWith("create", 1, 200, `{"Success":false,"Message":"quota reached"}`) },
		Config: h.config(ezca()), ExpectError: regexp.MustCompile("quota reached")},
		// A create, not a replacement, shows that nothing was stored.
		h.apply(ezca(), nil, does(plancheck.ResourceActionCreate)))
}

func TestAccObject_RemoteDelete(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil), h.apply(ezca(), func() { h.api.Delete("a.example") }, does(plancheck.ResourceActionCreate)))
}

// EZCA answers a read of a missing domain with an empty 500.
func TestAccObject_AbsentByServerError(t *testing.T) {
	h := newHarness(t)
	h.api.MissingStatus(500)
	hcl := ezca(`absent = { when = "Message == 'Domain not found'" }`, `absent = { status = [500] }`)
	h.run(h.apply(hcl, nil),
		h.apply(hcl, func() { h.api.Delete("a.example") }, does(plancheck.ResourceActionCreate)),
		resource.TestStep{PreConfig: func() { h.api.FailWith("delete", 99, 500, "") }, Config: h.config(hcl), Destroy: true,
			ExpectError: regexp.MustCompile("500")},
		h.apply(hcl, func() { h.api.Fail("delete", 0, 0) }, does(plancheck.ResourceActionNoop)))
	if h.api.Len() != 0 {
		t.Errorf("%d objects left", h.api.Len())
	}
}

func TestAccObject_ReplaceOn(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil), h.apply(ezca("a.example", "b.example"), nil,
		does(plancheck.ResourceActionReplace), plancheck.ExpectUnknownValue("httpclient_object.t", at("captured"))))
	if h.api.Len() != 0 {
		t.Errorf("%d objects left", h.api.Len())
	}
}

func TestAccObject_NoUpdate(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(without(rest(`{ name = "a" }`, ""), "update"), nil),
		h.apply(without(rest(`{ name = "b" }`, ""), "update"), nil, does(plancheck.ResourceActionReplace)))
}

func TestAccObject_UnknownBody(t *testing.T) {
	h := newHarness(t)
	hcl := func(n int) string {
		return fmt.Sprintf("resource \"terraform_data\" \"x\" { input = \"v%d\" }\n", n) +
			ezca("Days   = 30", "Days   = 30\n    Note   = terraform_data.x.output")
	}
	inDomain := func(n int) string {
		return strings.Replace(hcl(n), `Domain = "a.example"`, `Domain = "a.example${substr(terraform_data.x.output, 0, 0)}"`, 1)
	}
	h.run(h.apply(hcl(1), nil, does(plancheck.ResourceActionCreate)),
		h.apply(hcl(2), nil, does(plancheck.ResourceActionUpdate)),
		h.apply(inDomain(3), nil, does(plancheck.ResourceActionReplace)))
}

func TestAccObject_OperationOnlyChange(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil),
		h.apply(ezca(`delete = { path`, `delete = { timeout = "9s", path`), h.api.Forget, does(plancheck.ResourceActionUpdate)),
		h.apply(ezca(`delete = { path`, `delete = { timeout = "8s", path`, `absent = {`, `timeout = "7s"
    absent = {`), func() {
			if n := h.sent("update", "create", "delete"); n != 0 {
				t.Errorf("%d writes", n)
			}
		}, does(plancheck.ResourceActionUpdate)))
	if n := h.sent("update", "create"); n != 0 {
		t.Errorf("%d writes", n)
	}
}

func TestAccObject_CaptureChanges(t *testing.T) {
	h := newHarness(t)
	withDays := ezca(`capture    = {`, `capture    = { days = "read.Days", `)
	second := h.apply(withDays, nil, does(plancheck.ResourceActionUpdate))
	second.ConfigStateChecks = []statecheck.StateCheck{stored(knownvalue.Int64Exact(30), "captured", "days"), stored(text("id-1"), "captured", "domain_id")}
	changed := h.apply(ezca(`"read.DomainID"`, `"read.Domain"`), nil)
	changed.ConfigStateChecks = []statecheck.StateCheck{stored(text("a.example"), "captured", "domain_id")}
	h.run(h.apply(ezca(), nil), second,
		resource.TestStep{Config: h.config(ezca(`capture    = {`, `capture    = { msg = "created.Message", `)),
			ExpectError: regexp.MustCompile(`(?s)msg.*created`)},
		changed)
}

func TestAccObject_IgnoreDrift(t *testing.T) {
	h := newHarness(t)
	hcl := func(secret string) string {
		return rest(`{ name = "a", token = "`+secret+`" }`, `ignore_drift = ["token"]`)
	}
	h.run(h.apply(hcl("one"), nil),
		h.apply(hcl("one"), func() { h.api.Set("1", "token", "***") }, does(plancheck.ResourceActionNoop)),
		h.apply(hcl("two"), nil, does(plancheck.ResourceActionUpdate)),
		h.apply(hcl("two"), func() {
			if got := h.api.Get("1")["token"]; got != "two" {
				t.Errorf("token %v", got)
			}
		}))
}

func TestAccObject_BrokenReadRecovery(t *testing.T) {
	h, c := newHarness(t), newCLI(t)
	c.config(h.config(ezca(`"/rpc/read"`, `"/nope/read"`)))
	if out := c.must("apply", "-auto-approve"); !strings.Contains(out, "reading the object back failed") {
		t.Errorf("no warning in:\n%s", out)
	}
	c.config(h.config(ezca()))
	if out, ok := c.run("plan"); ok || !strings.Contains(out, "-refresh=false") {
		t.Errorf("want advice about -refresh=false, got:\n%s", out)
	}
	c.must("apply", "-auto-approve", "-refresh=false")
	if out := c.must("plan"); !strings.Contains(out, "No changes") {
		t.Errorf("not recovered:\n%s", out)
	}
	c.must("destroy", "-auto-approve")
	if h.sent("create") != 1 || h.sent("update") != 0 || h.api.Len() != 0 {
		t.Errorf("%d creates, %d updates, %d left", h.sent("create"), h.sent("update"), h.api.Len())
	}
}

func TestAccObject_OnDestroyForget(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(without(rest(`{ name = "a" }`, `on_destroy = "forget"`), "delete"), nil))
	if h.sent("delete") != 0 || h.api.Len() != 1 {
		t.Error("the object was deleted")
	}
	if h.rec.count("plan WARNING", "stays") == 0 || h.rec.count("apply WARNING", "stays") == 0 {
		t.Errorf("no warning in %q", h.rec.texts)
	}
}

func TestAccObject_FailedUpdateKeepsState(t *testing.T) {
	h := newHarness(t)
	h.run(h.apply(ezca(), nil),
		resource.TestStep{PreConfig: func() { h.api.FailWith("update", 1, 200, `{"Success":false,"Message":"locked"}`) },
			Config: h.config(ezca("= 30", "= 31")), ExpectError: regexp.MustCompile("locked")},
		h.apply(ezca("= 30", "= 31"), nil, does(plancheck.ResourceActionUpdate), before(t, "Days", "30")))
}

func TestAccObject_Tainted(t *testing.T) {
	h := newHarness(t)
	h.run(resource.TestStep{PreConfig: func() { h.api.HideFor(1 << 20) },
		Config: h.config(ezca(`absent = {`, `settle_timeout = "1s"
    absent = {`)), ExpectError: regexp.MustCompile(`(?s)duplicate.*untaint`)},
		h.apply(ezca(), func() { h.api.HideFor(0) }, does(plancheck.ResourceActionReplace)))
}

func TestAccObject_Numbers(t *testing.T) {
	h := newHarness(t)
	step := h.apply(rest(`{ big = 9007199254740993, half = 0.5, list = [1, "a", null], none = null, empty = {} }`, ""), nil)
	step.ConfigStateChecks = []statecheck.StateCheck{stored(text("1"), "captured", "id")}
	h.run(step)
	want := map[string]any{"big": json.Number("9007199254740993"), "half": json.Number("0.5"), "list": []any{json.Number("1"), "a", nil}, "none": nil, "empty": map[string]any{}}
	if got := h.api.Requests("create")[0].Body; !reflect.DeepEqual(got, want) {
		t.Errorf("sent %v", got)
	}
}

func TestAccEphemeralToken(t *testing.T) {
	h := newHarness(t)
	hcl := strings.Replace(h.config("variable \"token\" {\n  ephemeral = true\n  default   = \"from-variable\"\n}\n"+ezca()),
		"  retry", "  auth  = { bearer_token = var.token }\n  retry", 1)
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: h.factories(),
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_10_0)},
		Steps:                  []resource.TestStep{{Config: hcl}}})
	for _, r := range h.api.Requests() {
		if r.Header.Get("Authorization") != "Bearer from-variable" {
			t.Errorf("%s sent %q", r.Op, r.Header.Get("Authorization"))
		}
	}
}

func TestAccObject_Validation(t *testing.T) {
	good := rest(`{ name = "a" }`, "")
	for name, c := range map[string]struct{ hcl, want string }{
		"no delete":           {without(good, "delete"), `on_destroy`},
		"no read":             {without(good, "read"), `detect_drift`},
		"bad on_destroy":      {rest(`{}`, `on_destroy = "keep"`), `forget`},
		"bad method":          {strings.Replace(good, "PATCH", "patch it", 1), `method`},
		"bad expression":      {strings.Replace(good, `create  = {`, `create = { success_when = "a.[",`, 1), `JMESPath`},
		"bad capture":         {strings.Replace(good, `"created.id"`, `"id"`, 1), `created_headers`},
		"undeclared token":    {strings.Replace(good, `{ path = "/objects/{captured.id}" }`, `{ path = "/objects/{captured.nope}" }`, 1), `nope`},
		"body token":          {strings.Replace(good, `/objects/{captured.id}`, `/objects/{body.name}`, 1), `captured.<name>`},
		"token in create":     {strings.Replace(good, `create  = { path = "/objects"`, `create = { path = "/objects/{captured.id}"`, 1), `not\s+available`},
		"read token in read":  {strings.Replace(good, `"created.id"`, `"read.id"`, 1), `not\s+available`},
		"two bodies":          {strings.Replace(good, `create  = {`, `create = { text = "x", form = {},`, 1), `one`},
		"bad duration":        {strings.Replace(good, `create  = {`, `create = { timeout = "5",`, 1), `duration`},
		"bad status":          {strings.Replace(good, `create  = {`, `create = { success_status = [20],`, 1), `status`},
		"bad format":          {strings.Replace(good, `create  = {`, `create = { response_format = "xml",`, 1), `base64`},
		"poll without until":  {strings.Replace(good, `create  = {`, `create = { poll = { path = "/" },`, 1), `until`},
		"part value and file": {strings.Replace(good, `create  = {`, `create = { multipart = [{ name = "a", value = "b", file = "c" }],`, 1), `file`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.run(resource.TestStep{Config: h.config(c.hcl), PlanOnly: true, ExpectError: regexp.MustCompile(`(?s)` + c.want)})
			if n := h.sent(); n != 0 {
				t.Errorf("%d requests", n)
			}
		})
	}
}

func TestAccObject_LocationOnly(t *testing.T) {
	h := newHarness(t)
	hcl := func(name string) string {
		return strings.NewReplacer(`"created.id"`, `"created_headers.location"`, `"/objects/{captured.id}"`, `"{captured.id}"`).
			Replace(rest(`{ name = "`+name+`" }`, ""))
	}
	h.run(h.apply(hcl("a"), nil), h.apply(hcl("b"), nil, does(plancheck.ResourceActionUpdate)))
	if h.sent("update") != 1 || h.api.Len() != 0 {
		t.Errorf("%d updates, %d left", h.sent("update"), h.api.Len())
	}
}

// A replace_on field that the API never returns must not replace the object on
// every apply once it is in ignore_drift, but a real change still must.
func TestAccObject_ReplaceOnFieldNotReturned(t *testing.T) {
	h := newHarness(t)
	hcl := func(zone string) string {
		return strings.Replace(rest(`{ name = "a", zone = "`+zone+`" }`, "replace_on = [\"zone\"]\n  ignore_drift = [\"zone\"]"),
			`read    = {`, `read    = { select = "{name: name}",`, 1)
	}
	h.run(h.apply(hcl("x"), nil), h.apply(hcl("x"), nil, does(plancheck.ResourceActionNoop)),
		h.apply(hcl("y"), nil, does(plancheck.ResourceActionReplace)))
}

// A value that differs on every run must be ignorable without freezing the rest
// of the body.
func TestAccObject_IgnoreOneBodyField(t *testing.T) {
	h := newHarness(t)
	hcl := func(name, path string) string {
		return rest(fmt.Sprintf("{ name = %q, path = %q }", name, path), "lifecycle {\n    ignore_changes = [body.path]\n  }")
	}
	h.run(h.apply(hcl("a", "x"), nil),
		h.apply(hcl("a", "y"), nil, does(plancheck.ResourceActionNoop)),
		h.apply(hcl("b", "z"), nil, does(plancheck.ResourceActionUpdate)),
		h.apply(hcl("b", "z"), func() {
			if got := h.api.Get("1"); got["path"] != "x" || got["name"] != "b" {
				t.Errorf("unexpected object %v", got)
			}
		}, does(plancheck.ResourceActionNoop)))
}
