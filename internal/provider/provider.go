// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

// Package provider maps the httpclient engine to Terraform and OpenTofu.
package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	pschema "github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/SECOTRON/terraform-provider-httpclient/internal/engine"
	"github.com/SECOTRON/terraform-provider-httpclient/internal/httpx"
)

type httpclientProvider struct{ version string }

var (
	_ provider.ProviderWithValidateConfig     = (*httpclientProvider)(nil)
	_ provider.ProviderWithEphemeralResources = (*httpclientProvider)(nil)
	_ provider.ProviderWithActions            = (*httpclientProvider)(nil)
)

// providerData is shared with every resource. Its fields are nil while the
// provider configuration holds values that are not known yet.
type providerData struct {
	Engine *engine.Engine
	Client *httpx.Client
}

// New returns the provider factory for the given version.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &httpclientProvider{version: version} }
}

func (p *httpclientProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "httpclient"
	resp.Version = p.version
}

func (p *httpclientProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	login := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{"username": reqString("User name."), "password": reqSecret("Password.")}
	}
	resp.Schema = pschema.Schema{
		MarkdownDescription: "A generic CRUD provider for HTTP APIs: create, read, update and delete objects behind any API that has no " +
			"provider of its own. Configure one provider alias for each API.",
		Attributes: map[string]pschema.Attribute{
			"base_url": reqString("Base URL of the API, such as `https://api.example.com/v1`. The `path` of every operation is appended to it."),
			"headers":  headersAttribute("Headers sent with every request."),
			"timeout":  optString("Time limit for one attempt of a request. Default `30s`."),
			"max_concurrent_requests": optInt("Largest number of requests sent at the same time. Default: no limit beyond " +
				"the CLI's `-parallelism`."),
			"auth": optObject("How to authenticate. Set at most one method.", map[string]schema.Attribute{
				"bearer_token": optSecret("Token sent as `Authorization: Bearer <token>`."),
				"basic":        optObject("HTTP basic authentication.", login()),
				"digest":       optObject("HTTP digest authentication.", login()),
				"oauth2_client_credentials": optObject("OAuth2 client credentials grant. The token is requested once and reused.", map[string]schema.Attribute{
					"token_url":     reqString("Token endpoint."),
					"client_id":     reqString("Client ID."),
					"client_secret": reqSecret("Client secret."),
					"scopes":        optStrings("Requested scopes."),
				}),
				"aws_sigv4": optObject("AWS Signature Version 4. Without an access key, the standard AWS credential chain is used.", map[string]schema.Attribute{
					"region":            reqString("AWS region to sign for."),
					"service":           reqString("AWS service name to sign for, such as `execute-api`."),
					"access_key_id":     optString("Access key ID."),
					"secret_access_key": optSecret("Secret access key."),
					"session_token":     optSecret("Session token of temporary credentials."),
				}),
			}),
			"tls": optObject("TLS settings. Use `file()` to load certificates from disk.", map[string]schema.Attribute{
				"ca_cert_pem":          optString("CA certificates to trust besides the system's, in PEM form."),
				"client_cert_pem":      optString("Client certificate for mutual TLS, in PEM form."),
				"client_key_pem":       optSecret("Private key of the client certificate, in PEM form."),
				"insecure_skip_verify": optBool("Accept any server certificate. Anyone on the network path can then read and change requests."),
			}),
			"retry": retryAttribute("Retry limits. Reads, polls, deletes and `PUT` updates are retried after connection errors, 408, 429 and 5xx. " +
				"Other writes are retried only after 429, or when the connection failed before the request was sent."),
			"proxy": optObject("Proxy settings, which also apply to `localhost`. Without this block, the standard proxy environment variables apply.", map[string]schema.Attribute{
				"http":     optSecret("Proxy URL for `http://` targets."),
				"https":    optSecret("Proxy URL for `https://` targets."),
				"no_proxy": optString("Comma-separated hosts, domains and CIDR ranges to reach directly. `*` means all."),
			}),
		},
	}
}

var authMethods = []string{"bearer_token", "basic", "digest", "oauth2_client_credentials", "aws_sigv4"}

func (p *httpclientProvider) ValidateConfig(ctx context.Context, req provider.ValidateConfigRequest, resp *provider.ValidateConfigResponse) {
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	if auth, ok := f.object("auth"); ok {
		var set []string
		for _, m := range authMethods {
			if auth.set(m) {
				set = append(set, m)
			}
		}
		if len(set) > 1 {
			f.fail("auth", "More than one authentication method", "Set only one of: "+strings.Join(set, ", ")+".")
		}
	}
	if tls, ok := f.object("tls"); ok {
		if tls.set("client_cert_pem") != tls.set("client_key_pem") {
			f.fail("tls", "Incomplete client certificate", "client_cert_pem and client_key_pem must be set together.")
		}
		if tls.boolean("insecure_skip_verify") {
			resp.Diagnostics.AddAttributeWarning(path.Root("tls").AtName("insecure_skip_verify"), "Server certificates are not checked",
				"Anyone on the network path can read and change requests, including credentials. Prefer ca_cert_pem.")
		}
	}
}

func (p *httpclientProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	data := &providerData{}
	resp.ResourceData, resp.DataSourceData, resp.EphemeralResourceData, resp.ActionData = data, data, data, data
	if !req.Config.Raw.IsFullyKnown() {
		return
	}
	var config types.Object
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	f := newFields(config, &resp.Diagnostics)
	cfg := httpx.Config{
		BaseURL: f.str("base_url"), Headers: f.stringMap("headers"), Timeout: f.duration("timeout"),
		MaxConcurrent: f.integer("max_concurrent_requests"), UserAgent: "terraform-provider-httpclient/" + p.version,
		Auth: authConfig(f), OnAttempt: logAttempt,
	}
	if tls, ok := f.object("tls"); ok {
		cfg.TLS = httpx.TLS{CACertPEM: tls.str("ca_cert_pem"), ClientCertPEM: tls.str("client_cert_pem"),
			ClientKeyPEM: tls.str("client_key_pem"), InsecureSkipVerify: tls.boolean("insecure_skip_verify")}
	}
	if retry := f.retry("retry"); retry != nil {
		cfg.Retry = *retry
	}
	if proxy, ok := f.object("proxy"); ok {
		cfg.Proxy = &httpx.Proxy{HTTP: proxy.str("http"), HTTPS: proxy.str("https"), NoProxy: proxy.str("no_proxy")}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := httpx.New(cfg)
	if err != nil {
		resp.Diagnostics.Append(configError(err))
		return
	}
	data.Client, data.Engine = client, engine.New(client)
}

func configError(err error) diag.Diagnostic {
	const summary = "Invalid provider configuration"
	if strings.HasPrefix(err.Error(), "base URL") {
		return diag.NewAttributeErrorDiagnostic(path.Root("base_url"), summary, "The "+err.Error()+".")
	}
	return diag.NewErrorDiagnostic(summary, err.Error())
}

func authConfig(f fields) (out httpx.Auth) {
	auth, ok := f.object("auth")
	if !ok {
		return out
	}
	out.BearerToken = auth.str("bearer_token")
	if b, ok := auth.object("basic"); ok {
		out.Basic = &httpx.Basic{Username: b.str("username"), Password: b.str("password")}
	}
	if d, ok := auth.object("digest"); ok {
		out.Digest = &httpx.Digest{Username: d.str("username"), Password: d.str("password")}
	}
	if o, ok := auth.object("oauth2_client_credentials"); ok {
		out.OAuth2 = &httpx.OAuth2{TokenURL: o.str("token_url"), ClientID: o.str("client_id"),
			ClientSecret: o.str("client_secret"), Scopes: o.stringList("scopes")}
	}
	if s, ok := auth.object("aws_sigv4"); ok {
		out.SigV4 = &httpx.SigV4{Region: s.str("region"), Service: s.str("service"), AccessKeyID: s.str("access_key_id"),
			SecretAccessKey: s.str("secret_access_key"), SessionToken: s.str("session_token")}
	}
	return out
}

func logAttempt(ctx context.Context, a httpx.AttemptLog) {
	tflog.Debug(ctx, "HTTP request", map[string]any{"method": a.Method, "host": a.Host, "path": a.Path,
		"status": a.Status, "attempt": a.Attempt, "duration_ms": a.Duration.Milliseconds()})
}

func (p *httpclientProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{newObjectResource, newRequestResource}
}

func (p *httpclientProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{newRequestDataSource}
}

func (p *httpclientProvider) Actions(context.Context) []func() action.Action {
	return []func() action.Action{newRequestAction}
}

func (p *httpclientProvider) EphemeralResources(context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{newRequestEphemeral}
}
