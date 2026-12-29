// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
)

func (h *harness) importStep(hcl, id string) resource.TestStep {
	return resource.TestStep{ResourceName: "httpclient_object.t", ImportState: true, ImportStatePersist: true,
		ImportStateId: id, Config: h.config(hcl)}
}

const importID = `{"read": {"path": "/objects/{captured.id}"}, "body": {"name": null, "tags": [{"k": null}]}, "captured": {"id": "7"}}`

func TestAccImport(t *testing.T) {
	h := newHarness(t)
	h.api.Set("7", "name", "a")
	h.api.Set("7", "tags", []any{map[string]any{"k": "v", "noise": 1}})
	h.api.Set("7", "other", "unmanaged")
	hcl := rest(`{ name = "a", tags = [{ k = "v" }] }`, "")
	first := h.apply(hcl, nil, action(plancheck.ResourceActionUpdate))
	first.ConfigStateChecks = []statecheck.StateCheck{stored(text("7"), "captured", "id")}
	h.run(h.importStep(hcl, importID), first,
		h.apply(hcl, func() {
			if n := h.sent("create", "update", "delete"); n != 0 {
				t.Errorf("%d writes", n)
			}
		}, action(plancheck.ResourceActionNoop)),
		h.apply(rest(`{ name = "b", tags = [{ k = "v" }] }`, ""), nil, action(plancheck.ResourceActionUpdate)))
	if n := h.sent("update"); n != 1 {
		t.Errorf("%d updates", n)
	}
}

func TestAccImport_Different(t *testing.T) {
	h := newHarness(t)
	h.api.Set("7", "name", "old")
	h.run(h.importStep(rest(`{ name = "new" }`, ""), `{"read": {"path": "/objects/7"}, "body": {"name": null}, "captured": {"id": "7"}}`),
		h.apply(rest(`{ name = "new" }`, ""), nil, action(plancheck.ResourceActionUpdate), before(t, "name", "old")))
	if n := h.sent("update"); n != 1 {
		t.Errorf("%d updates", n)
	}
}

func TestAccImport_Secret(t *testing.T) {
	h := newHarness(t)
	h.api.Set("7", "name", "a")
	h.api.Set("7", "tags", []any{map[string]any{"k": "v"}})
	hcl := func(version string) string {
		return rest(`{ name = "a", tags = [{ k = "v" }] }`, `secret_body = { password = "pw-`+version+`" }
  secret_body_version = `+version)
	}
	h.run(h.importStep(hcl("1"), importID),
		h.apply(hcl("1"), nil, action(plancheck.ResourceActionUpdate)),
		h.apply(hcl("2"), func() {
			if h.sent("update") != 0 || h.rec.count("plan WARNING", "secret is not sent") == 0 {
				t.Errorf("%d updates, diagnostics %q", h.sent("update"), h.rec.texts)
			}
		}, action(plancheck.ResourceActionUpdate)))
	if r := h.api.Requests("update"); len(r) != 1 || r[0].Body.(map[string]any)["password"] != "pw-2" {
		t.Errorf("%+v", r)
	}
}

func TestAccImport_BadID(t *testing.T) {
	for name, c := range map[string]struct{ id, want string }{
		"not JSON":        {`7`, `(?s)JSON.*"read"`},
		"no body":         {`{"read": {"path": "/x"}}`, `(?s)body.*"read"`},
		"no read":         {`{"body": {}}`, `(?s)read.*"captured"`},
		"no path":         {`{"read": {}, "body": {}}`, `read\.path`},
		"unknown key":     {`{"read": {"path": "/x"}, "body": {}, "capture": {}}`, `capture`},
		"unknown setting": {`{"read": {"path": "/x", "pth": 1}, "body": {}}`, `read\.pth`},
		"wrong type":      {`{"read": {"path": 7}, "body": {}}`, `read\.path`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			step := h.importStep(rest(`{}`, ""), c.id)
			step.ExpectError = regexp.MustCompile(c.want)
			h.run(step)
		})
	}
	t.Run("absent object", func(t *testing.T) {
		h := newHarness(t)
		step := h.importStep(rest(`{}`, ""), importID)
		step.ExpectError = regexp.MustCompile(`(?i)non-existent|not exist`)
		h.run(step)
	})
}
