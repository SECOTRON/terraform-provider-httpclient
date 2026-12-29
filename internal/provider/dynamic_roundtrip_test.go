// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/tfjson"
)

// echoProvider adds a resource whose Read rebuilds body from JSON, as a refresh does.
type echoProvider struct{ httpclientProvider }

func (p *echoProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource { return &echoResource{} }}
}

type echoResource struct{}

func (*echoResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "httpclient_echo"
}

func (*echoResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Attributes: map[string]schema.Attribute{"body": schema.DynamicAttribute{Required: true}}}
}

func (*echoResource) Create(_ context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	resp.State.Raw = req.Plan.Raw
}

func (*echoResource) Update(_ context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.State.Raw = req.Plan.Raw
}

func (*echoResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {}

func (*echoResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var body types.Dynamic
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("body"), &body)...)
	j, err := tfjson.ToJSON(body)
	if err != nil {
		resp.Diagnostics.AddError("to JSON", err.Error())
		return
	}
	v, err := tfjson.FromJSON(j, body)
	if err != nil {
		resp.Diagnostics.AddError("from JSON", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("body"), v)...)
}

func TestAccDynamicRoundTrip(t *testing.T) {
	factories := map[string]func() (tfprotov6.ProviderServer, error){
		"httpclient": providerserver.NewProtocol6WithError(func() provider.Provider { return &echoProvider{} }()),
	}
	for name, body := range map[string]string{
		"object":       `{ a = "x", n = 1.5, b = true }`,
		"tuple":        `["a", 1]`,
		"typed list":   `{ l = tolist(["a", "b"]) }`,
		"typed set":    `{ l = toset(["b", "a"]) }`,
		"typed map":    `tomap({ k = "v" })`,
		"big integer":  `{ id = 9007199254740993 }`,
		"decimal":      `{ n = 0.1, m = 1.10, third = 1 / 3 }`,
		"null":         `{ x = null }`,
		"typed null":   `{ x = tostring(null) }`,
		"empty tuple":  `{ e = [] }`,
		"empty list":   `{ e = tolist([]) }`,
		"empty object": `{ e = {} }`,
		"nested":       `{ o = { t = [{ k = "v" }, { k = "w", x = null }] } }`,
		"list objects": `{ o = tolist([{ k = "v" }, { k = "w" }]) }`,
	} {
		t.Run(name, func(t *testing.T) {
			tfresource.Test(t, tfresource.TestCase{
				ProtoV6ProviderFactories: factories,
				Steps: []tfresource.TestStep{{
					Config: "provider \"httpclient\" { base_url = \"http://127.0.0.1\" }\nresource \"httpclient_echo\" \"t\" { body = " + body + " }",
					ConfigPlanChecks: tfresource.ConfigPlanChecks{
						PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					},
				}},
			})
		})
	}
}
