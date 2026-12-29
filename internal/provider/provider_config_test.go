// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type tm = map[string]any

var unknown = struct{}{}

// tfValue builds a value of type t, with null for everything not in v.
func tfValue(t tftypes.Type, v any) tftypes.Value {
	switch v {
	case nil:
		return tftypes.NewValue(t, nil)
	case unknown:
		return tftypes.NewValue(t, tftypes.UnknownValue)
	}
	switch t := t.(type) {
	case tftypes.Object:
		out := map[string]tftypes.Value{}
		for k, at := range t.AttributeTypes {
			out[k] = tfValue(at, v.(tm)[k])
		}
		return tftypes.NewValue(t, out)
	case tftypes.Map:
		out := map[string]tftypes.Value{}
		for k, e := range v.(tm) {
			out[k] = tfValue(t.ElementType, e)
		}
		return tftypes.NewValue(t, out)
	}
	return tftypes.NewValue(t, v)
}

// configure validates and configures a provider with v.
func configure(t *testing.T, v tm) (*providerData, diag.Diagnostics) {
	t.Helper()
	ctx := context.Background()
	p := New("test")().(*httpclientProvider)
	var s fwprovider.SchemaResponse
	p.Schema(ctx, fwprovider.SchemaRequest{}, &s)
	cfg := tfsdk.Config{Schema: s.Schema, Raw: tfValue(s.Schema.Type().TerraformType(ctx), v)}
	var vr fwprovider.ValidateConfigResponse
	p.ValidateConfig(ctx, fwprovider.ValidateConfigRequest{Config: cfg}, &vr)
	if vr.Diagnostics.HasError() {
		return nil, vr.Diagnostics
	}
	var cr fwprovider.ConfigureResponse
	p.Configure(ctx, fwprovider.ConfigureRequest{Config: cfg}, &cr)
	data, _ := cr.ResourceData.(*providerData)
	if cr.DataSourceData != cr.ResourceData || cr.EphemeralResourceData != cr.ResourceData || cr.ActionData != cr.ResourceData {
		t.Error("every kind of resource must get the same data")
	}
	return data, append(vr.Diagnostics, cr.Diagnostics...)
}

func TestProviderConfig(t *testing.T) {
	const url = "https://h.example"
	basic := tm{"username": "u", "password": "p"}
	for _, c := range []struct {
		name   string
		config tm
		err    string // "path: text"
	}{
		{"minimal", tm{"base_url": url}, ""},
		{"full", tm{"base_url": url, "headers": tm{"X-A": "a"}, "timeout": "10s", "max_concurrent_requests": 2,
			"auth": tm{"basic": basic}, "retry": tm{"max_attempts": 2, "min_wait": "1s", "max_wait": "2s"},
			"proxy": tm{"http": "http://p:1", "no_proxy": "x"}}, ""},
		{"bearer", tm{"base_url": url, "auth": tm{"bearer_token": "t"}}, ""},
		{"digest", tm{"base_url": url, "auth": tm{"digest": basic}}, ""},
		{"oauth2", tm{"base_url": url, "auth": tm{"oauth2_client_credentials": tm{"token_url": url, "client_id": "i", "client_secret": "s"}}}, ""},
		{"sigv4", tm{"base_url": url, "auth": tm{"aws_sigv4": tm{"region": "r", "service": "s", "access_key_id": "a", "secret_access_key": "b"}}}, ""},
		{"empty auth", tm{"base_url": url, "auth": tm{}}, ""},
		{"two methods", tm{"base_url": url, "auth": tm{"bearer_token": "t", "basic": basic}}, "auth: one"},
		{"two methods, one unknown", tm{"base_url": url, "auth": tm{"bearer_token": unknown, "basic": basic}}, "auth: one"},
		{"certificate without key", tm{"base_url": url, "tls": tm{"client_cert_pem": "x"}}, "tls: client_key_pem"},
		{"bad URL", tm{"base_url": "h.example"}, "base_url: http"},
		{"bad timeout", tm{"base_url": url, "timeout": "10"}, "timeout: 30s"},
		{"negative wait", tm{"base_url": url, "retry": tm{"min_wait": "-1s"}}, "retry.min_wait: 30s"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data, diags := configure(t, c.config)
			if c.err == "" {
				if diags.HasError() || data == nil || data.Engine == nil || data.Client == nil {
					t.Errorf("%v %+v", diags, data)
				}
				return
			}
			at, text, _ := strings.Cut(c.err, ": ")
			if len(diags.Errors()) != 1 {
				t.Fatalf("%v", diags)
			}
			d, ok := diags.Errors()[0].(diag.DiagnosticWithPath)
			if !ok || d.Path().String() != at || !strings.Contains(d.Detail(), text) {
				t.Errorf("%v", diags)
			}
		})
	}
}

func TestProviderConfigUnknown(t *testing.T) {
	for name, c := range map[string]tm{
		"URL":   {"base_url": unknown},
		"token": {"base_url": "https://h", "auth": tm{"bearer_token": unknown}},
		"auth":  {"base_url": "https://h", "auth": unknown},
	} {
		data, diags := configure(t, c)
		if len(diags) != 0 || data == nil || data.Engine != nil {
			t.Errorf("%s: %v %+v", name, diags, data)
		}
	}
}

func TestInsecureWarns(t *testing.T) {
	_, diags := configure(t, tm{"base_url": "https://h", "tls": tm{"insecure_skip_verify": true}})
	if diags.HasError() || diags.WarningsCount() != 1 {
		t.Errorf("%v", diags)
	}
}
