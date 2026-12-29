// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/object"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/tfjson"
)

// change is what separates a planned object from the stored one.
type change struct {
	body, version bool // the managed fields or the secret version differ
	reread        bool // read settings or captures differ
	adopt         bool // an import sets the secret version for the first time
	replace       path.Paths
	captured      map[string]any // values known before apply
	stale         []string       // captures that will get a new value
}

func (c change) write() bool { return c.body || c.version }

// compare works out the change from state to plan. It is used for planning and
// again when applying, when everything is known.
func compare(state, plan fields, imported bool) change {
	var c change
	paths := object.Diff(state.json("body"), plan.json("body"), plan.rules())
	c.body = len(paths) > 0
	c.version = !state.values["secret_body_version"].Equal(plan.values["secret_body_version"])
	if imported && c.version {
		c.version, c.adopt = false, true
	}
	if c.write() && !plan.set("update") {
		at := path.Root("secret_body_version")
		if c.body {
			at = path.Root("body")
		}
		c.replace = path.Paths{at}
	}
	for _, rule := range plan.stringList("replace_on") {
		if slices.ContainsFunc(paths, func(p string) bool { return object.Covers(rule, p) }) {
			c.replace = path.Paths{path.Root("body")}
		}
	}
	c.reread = plan.set("read") &&
		(!state.values["read"].Equal(plan.values["read"]) || !state.values["capture"].Equal(plan.values["capture"]))
	c.compareCaptures(state, plan)
	return c
}

func (c *change) compareCaptures(state, plan fields) {
	previous, next := state.stringMap("capture"), plan.stringMap("capture")
	values := state.captured()
	if len(next) == 0 {
		return
	}
	c.captured = make(map[string]any, len(next))
	for _, name := range slices.Sorted(maps.Keys(next)) {
		v := values[name]
		c.captured[name] = v
		old, known := previous[name]
		edited := known && old != next[name]
		source, _ := engine.CaptureSource(next[name])
		if source == "read" {
			if v == nil || edited {
				c.stale = append(c.stale, name)
			}
			continue
		}
		if len(c.replace) == 0 && (edited || !known && v == nil) {
			plan.diags.AddAttributeError(path.Root("capture").AtMapKey(name), "Capture cannot be added to an existing object",
				fmt.Sprintf("%s reads the response to the create request, which was sent when the object was made. "+
					"Capture the value from read instead, import the object with this value in captured, or replace the object with -replace.", next[name]))
		}
	}
}

// captured returns the stored captures.
func (f fields) captured() map[string]any {
	m, _ := f.json("captured").(map[string]any)
	return m
}

func capturedValue(captured map[string]any) (attr.Value, error) {
	if captured == nil {
		return types.DynamicNull(), nil
	}
	v, err := tfjson.FromJSON(captured, nil)
	if err != nil {
		return nil, err
	}
	return types.DynamicValue(v), nil
}

const forgetText = "on_destroy is \"forget\", so the object stays in the API and Terraform no longer manages it."

func (r *objectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var state, plan types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sf, pf := newFields(state, &resp.Diagnostics), newFields(plan, &resp.Diagnostics)
	if req.Plan.Raw.IsNull() {
		if sf.str("on_destroy") == "forget" {
			resp.Diagnostics.AddWarning("The object is not deleted", forgetText)
		}
		return
	}
	setCaptured := func(v attr.Value) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("captured"), v)...)
	}
	unknown := types.DynamicUnknown()
	if !pf.set("capture") {
		unknown = types.DynamicNull()
	}
	if req.State.Raw.IsNull() {
		setCaptured(unknown)
		return
	}

	imported, diags := req.Private.GetKey(ctx, importedKey)
	resp.Diagnostics.Append(diags...)
	c := compare(sf, pf, string(imported) == "true")
	if resp.Diagnostics.HasError() {
		return
	}
	if c.adopt {
		resp.Diagnostics.AddAttributeWarning(path.Root("secret_body_version"), "The secret is not sent",
			"The object was imported, so this apply only records secret_body_version. Change it again to send secret_body.")
	}
	if len(c.replace) > 0 {
		resp.RequiresReplace = c.replace
		setCaptured(unknown)
		return
	}
	if !c.body {
		// Equal apart from order or notation: keep the stored form, so that no change is shown.
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("body"), sf.values["body"])...)
	}
	if len(c.stale) > 0 && (c.write() || c.reread) || pf.set("capture") && !pf.known("capture") {
		setCaptured(unknown)
		return
	}
	v, err := capturedValue(c.captured)
	if err != nil {
		resp.Diagnostics.AddError("Cannot plan captured values", err.Error())
		return
	}
	setCaptured(v)
}
