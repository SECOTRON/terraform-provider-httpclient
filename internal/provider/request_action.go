// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/action"
	aschema "github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
)

type requestAction struct{ data *providerData }

var (
	_ action.ActionWithConfigure      = (*requestAction)(nil)
	_ action.ActionWithValidateConfig = (*requestAction)(nil)
)

func newRequestAction() action.Action { return &requestAction{} }

func (a *requestAction) Metadata(_ context.Context, _ action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = "httpclient_request"
}

func (a *requestAction) Configure(_ context.Context, req action.ConfigureRequest, _ *action.ConfigureResponse) {
	a.data, _ = req.ProviderData.(*providerData)
}

func (a *requestAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	attributes := callAttributes("POST", nil)
	delete(attributes, "select")
	attributes["poll"] = pollAttribute("Wait for work that the request starts. `{captured.output}` is the response body.")
	converted := make(map[string]aschema.Attribute, len(attributes))
	for k, v := range attributes {
		converted[k] = v
	}
	resp.Schema = aschema.Schema{
		MarkdownDescription: "Sends a request without keeping any state. Actions need Terraform 1.14 or later; " +
			"with OpenTofu, use the `httpclient_request` resource.",
		Attributes: converted,
	}
}

func (a *requestAction) ValidateConfig(ctx context.Context, req action.ValidateConfigRequest, resp *action.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	f.checkOperation(noCaptures)
	f.checkPoll(outputCaptured, true)
	f.call("POST")
}

func (a *requestAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	call := newFields(config, &resp.Diagnostics).call("POST")
	if resp.Diagnostics.HasError() || !a.data.ready(&resp.Diagnostics) {
		return
	}
	if _, err := a.data.Engine.Request(ctx, call, engine.Secret{}); err != nil {
		resp.Diagnostics.AddError("The request failed", err.Error())
	}
}
