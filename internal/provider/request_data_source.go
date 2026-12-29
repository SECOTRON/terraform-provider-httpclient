// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
)

type requestDataSource struct{ data *providerData }

var (
	_ datasource.DataSourceWithConfigure      = (*requestDataSource)(nil)
	_ datasource.DataSourceWithValidateConfig = (*requestDataSource)(nil)
)

func newRequestDataSource() datasource.DataSource { return &requestDataSource{} }

func (d *requestDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "httpclient_request"
}

func (d *requestDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	d.data, _ = req.ProviderData.(*providerData)
}

func (d *requestDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := callAttributes("GET", resultAttributes())
	attributes["paginate"] = optObject("Collect a list that is spread over several pages. `select` must pick the list in each page.", map[string]schema.Attribute{
		"next": optString("JMESPath expression on the response body that returns the link to the next page, or nothing on the last page. " +
			"Default: the `Link` header with `rel=\"next\"`."),
		"param":     optString("Query parameter that takes the value of `next`, for APIs that return a cursor or page number instead of a link."),
		"max_pages": optInt("Fail when there are more pages than this. Default `100`."),
	})
	converted := make(map[string]dschema.Attribute, len(attributes))
	for k, v := range attributes {
		converted[k] = v
	}
	resp.Schema = dschema.Schema{
		MarkdownDescription: "Reads from an HTTP API. The request is repeated on every plan, so it should not change anything.",
		Attributes:          converted,
	}
}

func (d *requestDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	f.checkOperation(noCaptures)
	f.call("GET")
	if page, ok := f.object("paginate"); ok {
		page.checkExpression("next")
		if page.known("max_pages") && page.integer("max_pages") < 1 {
			page.fail("max_pages", "Invalid max_pages", "max_pages must be 1 or more.")
		}
		if page.set("param") && !page.set("next") {
			page.fail("param", "Missing next", "param needs next, the expression that returns its value.")
		}
	}
}

func (d *requestDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	r := f.call("GET")
	r.Safe, r.Hide = true, f.boolean("sensitive")
	if page, ok := f.object("paginate"); ok {
		r.Page = &engine.Page{Next: page.str("next"), Param: page.str("param"), MaxPages: page.integer("max_pages")}
	}
	if resp.Diagnostics.HasError() || !d.data.ready(&resp.Diagnostics) {
		return
	}
	out, err := d.data.Engine.Request(ctx, r, engine.Secret{})
	if err != nil {
		resp.Diagnostics.AddError("The request failed", err.Error())
		return
	}
	resp.State.Raw = req.Config.Raw
	setResult(ctx, &resp.State, out, f.boolean("sensitive"), &resp.Diagnostics)
}
