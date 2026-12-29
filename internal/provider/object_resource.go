// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/tfjson"
)

type objectResource struct{ data *providerData }

var (
	_ resource.ResourceWithConfigure      = (*objectResource)(nil)
	_ resource.ResourceWithValidateConfig = (*objectResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*objectResource)(nil)
)

// importedKey marks an object whose first apply after import is still to come.
const importedKey = "imported"

func newObjectResource() resource.Resource { return &objectResource{} }

func (r *objectResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "httpclient_object"
}

func (r *objectResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.data, _ = req.ProviderData.(*providerData)
}

// ready reports whether requests can be sent.
func (d *providerData) ready(diags *diag.Diagnostics) bool {
	if d == nil || d.Engine == nil {
		diags.AddError("The provider is not configured", "The provider configuration depends on values that are not known yet.")
		return false
	}
	return true
}

func (r *objectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config types.Object
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || !r.data.ready(&resp.Diagnostics) {
		return
	}
	o := newFields(plan, &resp.Diagnostics).toEngine()
	secret := newFields(config, &resp.Diagnostics).secret()
	if resp.Diagnostics.HasError() {
		return
	}
	out := r.data.Engine.Create(ctx, o, secret)
	saveWrite(ctx, out, req.Plan, &resp.State, &resp.Diagnostics, "Creating the object failed")
}

// saveWrite stores the planned values and the captures, then reports problems.
func saveWrite(ctx context.Context, out engine.Outcome, plan tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics, summary string) {
	if out.Save {
		state.Raw = plan.Raw
		v, err := capturedValue(out.Captured)
		if err != nil {
			diags.AddError("Cannot store captured values", err.Error())
			v = types.DynamicNull()
		}
		diags.Append(state.SetAttribute(ctx, path.Root("captured"), v)...)
	}
	for _, w := range out.Warnings {
		diags.AddWarning("The object needs attention", w)
	}
	if out.Err != nil {
		diags.AddError(summary, out.Err.Error())
	}
}

func (r *objectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.data == nil || r.data.Engine == nil {
		resp.Diagnostics.AddWarning("The object was not refreshed", "The provider configuration depends on values that are not known yet, "+
			"so this plan is based on the last known state.")
		return
	}
	var state types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	f := newFields(state, &resp.Diagnostics)
	o := f.toEngine()
	o.Captured = f.captured()
	if resp.Diagnostics.HasError() {
		return
	}
	out := r.data.Engine.Read(ctx, o)
	if out.Err != nil {
		resp.Diagnostics.AddError("Reading the object failed", out.Err.Error()+
			"\n\nReading uses the settings saved by the last apply. If those are wrong, correct them in the configuration and apply once with -refresh=false.")
		return
	}
	if !out.Exists {
		resp.State.RemoveResource(ctx)
		return
	}
	body, err := tfjson.FromJSON(out.Body, f.values["body"])
	if err != nil {
		resp.Diagnostics.AddError("Cannot store the object", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("body"), body)...)
	if len(o.Capture) == 0 {
		return // nothing to refresh, but an import may have supplied values
	}
	captured, err := capturedValue(out.Captured)
	if err != nil {
		resp.Diagnostics.AddError("Cannot store captured values", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("captured"), captured)...)
}

func (r *objectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan, config types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	imported, diags := req.Private.GetKey(ctx, importedKey)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() || !r.data.ready(&resp.Diagnostics) {
		return
	}
	sf, pf := newFields(state, &resp.Diagnostics), newFields(plan, &resp.Diagnostics)
	c := compare(sf, pf, string(imported) == "true")
	o := pf.toEngine()
	o.Captured, o.Stale = sf.captured(), c.stale
	var secret engine.Secret
	if c.write() {
		secret = newFields(config, &resp.Diagnostics).secret()
	}
	if resp.Diagnostics.HasError() {
		return
	}
	out := engine.Outcome{Captured: c.captured, Save: true}
	if c.write() || c.reread {
		out = r.data.Engine.Update(ctx, o, secret, c.write())
	}
	saveWrite(ctx, out, req.Plan, &resp.State, &resp.Diagnostics, "Updating the object failed")
	if out.Save && imported != nil {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("false"))...)
	}
}

func (r *objectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	f := newFields(state, &resp.Diagnostics)
	if f.str("on_destroy") == "forget" {
		resp.Diagnostics.AddWarning("The object is not deleted", forgetText)
		return
	}
	o := f.toEngine()
	o.Captured = f.captured()
	if resp.Diagnostics.HasError() || !r.data.ready(&resp.Diagnostics) {
		return
	}
	if o.Delete == nil {
		resp.Diagnostics.AddError("The object cannot be deleted", "No delete operation is stored. Apply the configuration once before destroying the object.")
		return
	}
	if err := r.data.Engine.Delete(ctx, o); err != nil {
		resp.Diagnostics.AddError("Deleting the object failed", err.Error()+
			"\n\nDeleting uses the settings saved by the last apply. If those are wrong, correct them in the configuration and apply before destroying.")
	}
}
