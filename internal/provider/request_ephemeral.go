// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	eschema "github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
)

type requestEphemeral struct{ data *providerData }

var (
	_ ephemeral.EphemeralResourceWithConfigure      = (*requestEphemeral)(nil)
	_ ephemeral.EphemeralResourceWithValidateConfig = (*requestEphemeral)(nil)
	_ ephemeral.EphemeralResourceWithRenew          = (*requestEphemeral)(nil)
	_ ephemeral.EphemeralResourceWithClose          = (*requestEphemeral)(nil)
)

func newRequestEphemeral() ephemeral.EphemeralResource { return &requestEphemeral{} }

// lease is what renewing and closing need. The CLI keeps it in memory only.
type lease struct {
	Output       any
	Renew, Close *engine.Op
	Interval     time.Duration
}

const leaseKey = "lease"

func (e *requestEphemeral) Metadata(_ context.Context, _ ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = "httpclient_request"
}

func (e *requestEphemeral) Configure(_ context.Context, req ephemeral.ConfigureRequest, _ *ephemeral.ConfigureResponse) {
	e.data, _ = req.ProviderData.(*providerData)
}

func (e *requestEphemeral) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	attributes := callAttributes("GET", resultAttributes())
	delete(attributes, "sensitive")
	delete(attributes, "sensitive_output")
	later := map[string]schema.Attribute{"body": bodyAttribute()}
	attributes["renew"] = optObject("Request that extends the life of the value. `{captured.output}` is the output. Needs `renew_interval`.", operationAttributes("POST", later))
	attributes["renew_interval"] = optString("Time between renewals, such as `10m`.")
	attributes["close"] = optObject("Request sent when the value is no longer needed, such as revoking a token. `{captured.output}` is the output.", operationAttributes("DELETE", later))
	converted := make(map[string]eschema.Attribute, len(attributes))
	for k, v := range attributes {
		converted[k] = v
	}
	resp.Schema = eschema.Schema{
		MarkdownDescription: "Fetches a short-lived value, such as an access token, without storing it in state or plans. " +
			"The request can run several times in one operation, and is repeated after connection errors and 5xx.",
		Attributes: converted,
	}
}

func (e *requestEphemeral) ValidateConfig(ctx context.Context, req ephemeral.ValidateConfigRequest, resp *ephemeral.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	f.checkOperation(noCaptures)
	f.call("GET")
	f.lease()
	for _, name := range []string{"renew", "close"} {
		if op, ok := f.object(name); ok {
			op.checkOperation(outputCaptured)
		}
	}
	if f.set("renew") != f.set("renew_interval") {
		f.fail("renew_interval", "Incomplete renewal", "renew and renew_interval must be set together.")
	}
}

func (f fields) lease() lease {
	l := lease{Interval: f.duration("renew_interval")}
	if op, ok := f.object("renew"); ok {
		o := op.operation("POST")
		l.Renew = &o
	}
	if op, ok := f.object("close"); ok {
		o := op.operation("DELETE")
		l.Close = &o
	}
	return l
}

func (e *requestEphemeral) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	r, l := f.call("GET"), f.lease()
	r.Safe, r.Hide = true, true
	if resp.Diagnostics.HasError() || !e.data.ready(&resp.Diagnostics) {
		return
	}
	out, err := e.data.Engine.Request(ctx, r, engine.Secret{})
	if err != nil {
		resp.Diagnostics.AddError("The request failed", err.Error())
		return
	}
	resp.Result.Raw = req.Config.Raw
	for name, v := range map[string]attr.Value{"output": outputValue(out.Output, &resp.Diagnostics),
		"status_code": types.Int64Value(int64(out.Status)), "response_headers": headersValue(out.Headers)} {
		resp.Diagnostics.Append(resp.Result.SetAttribute(ctx, path.Root(name), v)...)
	}
	l.Output = out.Output
	stored, err := json.Marshal(l)
	if err != nil {
		resp.Diagnostics.AddError("Cannot prepare renewing and closing", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, leaseKey, stored)...)
	if l.Renew != nil {
		resp.RenewAt = time.Now().Add(l.Interval)
	}
}

type privateReader interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
}

func loadLease(ctx context.Context, from privateReader, diags *diag.Diagnostics) (l lease) {
	stored, d := from.GetKey(ctx, leaseKey)
	diags.Append(d...)
	if len(stored) == 0 {
		return l
	}
	dec := json.NewDecoder(bytes.NewReader(stored))
	dec.UseNumber()
	if err := dec.Decode(&l); err != nil {
		diags.AddError("Cannot read the open request", err.Error())
	}
	return l
}

func (e *requestEphemeral) follow(ctx context.Context, op *engine.Op, l lease, diags *diag.Diagnostics, what string) {
	if op == nil || diags.HasError() || !e.data.ready(diags) {
		return
	}
	if _, err := e.data.Engine.Request(ctx, engine.Request{Op: *op, Captured: map[string]any{"output": l.Output}, Safe: true, Hide: true}, engine.Secret{}); err != nil {
		diags.AddError(fmt.Sprintf("The %s request failed", what), err.Error())
	}
}

func (e *requestEphemeral) Renew(ctx context.Context, req ephemeral.RenewRequest, resp *ephemeral.RenewResponse) {
	l := loadLease(ctx, req.Private, &resp.Diagnostics)
	e.follow(ctx, l.Renew, l, &resp.Diagnostics, "renew")
	resp.RenewAt = time.Now().Add(l.Interval)
}

func (e *requestEphemeral) Close(ctx context.Context, req ephemeral.CloseRequest, resp *ephemeral.CloseResponse) {
	l := loadLease(ctx, req.Private, &resp.Diagnostics)
	e.follow(ctx, l.Close, l, &resp.Diagnostics, "close")
}
