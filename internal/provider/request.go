// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/tfjson"
)

// callAttributes are the inputs shared by everything named httpclient_request.
func callAttributes(defaultMethod string, extra map[string]schema.Attribute) map[string]schema.Attribute {
	out := operationAttributes(defaultMethod, map[string]schema.Attribute{
		"body":   bodyAttribute(),
		"select": optString("JMESPath expression that picks the output from the response."),
	})
	maps.Copy(out, extra)
	return out
}

// resultAttributes are the outputs shared by the data source and the resource.
func resultAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"sensitive":        optBool("Set to `true` to put the response in `sensitive_output` and leave `output` and `response_headers` empty."),
		"output":           schema.DynamicAttribute{Computed: true, MarkdownDescription: "The response body, or the part picked by `select`."},
		"sensitive_output": schema.DynamicAttribute{Computed: true, Sensitive: true, MarkdownDescription: "Same as `output`, hidden in plans, when `sensitive` is `true`."},
		"status_code":      schema.Int64Attribute{Computed: true, MarkdownDescription: "Status of the response."},
		"response_headers": schema.MapAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Response headers with lower-case names, without cookies."},
	}
}

func (f fields) call(defaultMethod string) engine.Request {
	return engine.Request{Op: f.operation(defaultMethod), Select: f.str("select")}
}

var (
	noCaptures     = scope{declared: []string{}, available: []string{}}
	outputCaptured = scope{declared: []string{"output"}, available: []string{"output"}}
)

// setter is the part of a state or result that attributes are written to.
type setter interface {
	SetAttribute(context.Context, path.Path, any) diag.Diagnostics
}

func outputValue(v any, diags *diag.Diagnostics) attr.Value {
	if v == nil {
		return types.DynamicNull()
	}
	c, err := tfjson.FromJSON(v, nil)
	if err != nil {
		diags.AddError("Cannot store the response", err.Error())
		return types.DynamicNull()
	}
	return types.DynamicValue(c)
}

func headersValue(headers map[string]string) attr.Value {
	values := make(map[string]attr.Value, len(headers))
	for k, v := range headers {
		values[k] = types.StringValue(v)
	}
	return types.MapValueMust(types.StringType, values)
}

func setResult(ctx context.Context, to setter, r engine.Result, sensitive bool, diags *diag.Diagnostics) {
	shown, hidden, headers := outputValue(r.Output, diags), attr.Value(types.DynamicNull()), headersValue(r.Headers)
	if sensitive {
		shown, hidden, headers = hidden, shown, types.MapNull(types.StringType)
	}
	for name, v := range map[string]attr.Value{"output": shown, "sensitive_output": hidden,
		"status_code": types.Int64Value(int64(r.Status)), "response_headers": headers} {
		diags.Append(to.SetAttribute(ctx, path.Root(name), v)...)
	}
}
