// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package provider maps the httpsmith engine to Terraform and OpenTofu.
package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

type httpsmithProvider struct{ version string }

// New returns the provider factory for the given version.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &httpsmithProvider{version: version} }
}

func (p *httpsmithProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "httpsmith"
	resp.Version = p.version
}

func (p *httpsmithProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage objects behind any HTTP API.",
		Attributes: map[string]schema.Attribute{
			"base_url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Base URL of the API. Operation paths are appended to it.",
			},
		},
	}
}

func (p *httpsmithProvider) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {
}

func (p *httpsmithProvider) Resources(context.Context) []func() resource.Resource { return nil }

func (p *httpsmithProvider) DataSources(context.Context) []func() datasource.DataSource { return nil }
