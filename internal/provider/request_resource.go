// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/dynamicplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
)

type requestResource struct{ data *providerData }

var (
	_ resource.ResourceWithConfigure      = (*requestResource)(nil)
	_ resource.ResourceWithValidateConfig = (*requestResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*requestResource)(nil)
)

func newRequestResource() resource.Resource { return &requestResource{} }

func (r *requestResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "httpclient_request"
}

func (r *requestResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	r.data, _ = req.ProviderData.(*providerData)
}

func (r *requestResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := callAttributes("POST", resultAttributes())
	keepDynamic := []planmodifier.Dynamic{dynamicplanmodifier.UseStateForUnknown()}
	attributes["output"] = schema.DynamicAttribute{Computed: true, PlanModifiers: keepDynamic,
		MarkdownDescription: "The response body, or the part picked by `select`."}
	attributes["sensitive_output"] = schema.DynamicAttribute{Computed: true, Sensitive: true, PlanModifiers: keepDynamic,
		MarkdownDescription: "Same as `output`, hidden in plans, when `sensitive` is `true`. It is stored in state."}
	attributes["status_code"] = schema.Int64Attribute{Computed: true, MarkdownDescription: "Status of the response.",
		PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}}
	attributes["response_headers"] = schema.MapAttribute{Computed: true, ElementType: types.StringType,
		MarkdownDescription: "Response headers with lower-case names, without cookies.",
		PlanModifiers:       []planmodifier.Map{mapplanmodifier.UseStateForUnknown()}}
	attributes["poll"] = pollAttribute("Wait for work that the request starts. `{captured.output}` is the output.")
	attributes["triggers"] = schema.DynamicAttribute{Optional: true, PlanModifiers: []planmodifier.Dynamic{dynamicplanmodifier.RequiresReplace()},
		MarkdownDescription: "Any value. When it changes, `on_destroy` runs and the request is sent again. Changing other arguments sends nothing."}
	attributes["on_destroy"] = optObject("Request sent on destroy, and before a change of `triggers` sends the request again. `{captured.output}` is the output.",
		operationAttributes("DELETE", map[string]schema.Attribute{"body": bodyAttribute()}))
	attributes["secret_body"] = schema.DynamicAttribute{Optional: true, WriteOnly: true, MarkdownDescription: "Fields merged over `body` but never stored."}
	attributes["secret_headers"] = schema.MapAttribute{Optional: true, WriteOnly: true, ElementType: types.StringType, MarkdownDescription: "Headers added to the request but never stored."}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Sends a request once, when it is created, and again when `triggers` change. It does not detect changes made elsewhere; " +
			"use `httpclient_object` for anything that can be read back.",
		Attributes: attributes,
	}
}

func (r *requestResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	f.checkOperation(noCaptures)
	f.checkPoll(outputCaptured, true)
	f.call("POST")
	if op, ok := f.object("on_destroy"); ok {
		op.checkOperation(outputCaptured)
		op.operation("DELETE")
	}
	if f.set("secret_body") && f.payload() != nil {
		f.fail("secret_body", "Conflicting body", "secret_body can only be merged into a JSON body.")
	}
}

// ModifyPlan moves the stored output when sensitive changes, since no request is sent for it.
func (r *requestResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, plan types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	sf, pf := newFields(state, &resp.Diagnostics), newFields(plan, &resp.Diagnostics)
	hide := pf.boolean("sensitive")
	if resp.Diagnostics.HasError() || hide == sf.boolean("sensitive") || !pf.values["triggers"].Equal(sf.values["triggers"]) {
		return
	}
	from, to := "sensitive_output", "output"
	if hide {
		from, to = to, from
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("response_headers"), types.MapNull(types.StringType))...)
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(to), sf.values[from])...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(from), types.DynamicNull())...)
}

func (r *requestResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config types.Object
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(plan, &resp.Diagnostics)
	call := f.call("POST")
	call.Safe = slices.Contains([]string{"GET", "HEAD"}, call.Method)
	call.Hide = f.boolean("sensitive")
	secret := newFields(config, &resp.Diagnostics).secret()
	if resp.Diagnostics.HasError() || !r.data.ready(&resp.Diagnostics) {
		return
	}
	out, err := r.data.Engine.Request(ctx, call, secret)
	if err != nil {
		resp.Diagnostics.AddError("The request failed", err.Error())
	}
	if out.Sent { // also when waiting failed, so that on_destroy can clean up
		resp.State.Raw = req.Plan.Raw
		setResult(ctx, &resp.State, out, f.boolean("sensitive"), &resp.Diagnostics)
	}
}

func (r *requestResource) Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}

func (r *requestResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.State.Raw = req.Plan.Raw
	var plan types.Object
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	// Values the plan left unknown have no request to come from.
	for name, null := range map[string]any{"output": types.DynamicNull(), "sensitive_output": types.DynamicNull(),
		"status_code": types.Int64Null(), "response_headers": types.MapNull(types.StringType)} {
		if v := plan.Attributes()[name]; v != nil && v.IsUnknown() {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(name), null)...)
		}
	}
}

func (r *requestResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state types.Object
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	f := newFields(state, &resp.Diagnostics)
	op, ok := f.object("on_destroy")
	if !ok {
		return
	}
	output := f.json("output")
	if f.boolean("sensitive") {
		output = f.json("sensitive_output")
	}
	call := engine.Request{Op: op.operation("DELETE"), Captured: map[string]any{"output": output}, Safe: true, Hide: f.boolean("sensitive")}
	if resp.Diagnostics.HasError() || !r.data.ready(&resp.Diagnostics) {
		return
	}
	if _, err := r.data.Engine.Request(ctx, call, engine.Secret{}); err != nil {
		resp.Diagnostics.AddError("The on_destroy request failed", err.Error()+
			"\n\nIt uses the settings saved by the last apply. If those are wrong, correct them in the configuration and apply before destroying.")
	}
}
