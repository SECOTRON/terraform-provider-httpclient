---
title: "Authentication"
description: "Bearer tokens, basic, Digest, OAuth2, AWS signatures, API keys and mutual TLS."
---

Credentials belong in the provider block. There they are never written to state, and changing one never changes a
resource. Set at most one method in `auth`.

| Method | Setting |
| --- | --- |
| Bearer token | `auth = { bearer_token = var.token }` |
| Basic | `auth = { basic = { username = "u", password = var.password } }` |
| Digest | `auth = { digest = { username = "u", password = var.password } }` |
| OAuth2 client credentials | `auth = { oauth2_client_credentials = { ... } }` |
| AWS Signature Version 4 | `auth = { aws_sigv4 = { region = "eu-west-1", service = "execute-api" } }` |
| API key header | `headers = { "X-Api-Key" = var.key }` |
| Client certificate | `tls = { client_cert_pem = file("c.pem"), client_key_pem = var.key }` |

## OAuth2 client credentials

```hcl
provider "httpclient" {
  base_url = "https://api.example.com"
  auth = {
    oauth2_client_credentials = {
      token_url     = "https://login.example.com/oauth2/token"
      client_id     = "terraform"
      client_secret = var.client_secret
      scopes        = ["api.write"]
    }
  }
}
```

## AWS

Without `access_key_id`, the standard AWS credential chain is used: environment variables, profiles, and roles.

## A login request

If the API has its own login call, fetch the token with the ephemeral resource. It is never stored.

```hcl
provider "httpclient" {
  alias    = "login"
  base_url = "https://api.example.com"
}

ephemeral "httpclient_request" "token" {
  provider       = httpclient.login
  method         = "POST"
  path           = "/session"
  body           = { key = var.key }
  select         = "token"
  renew          = { path = "/session/renew", body = { token = "{captured.output}" } }
  renew_interval = "10m"
  close          = { path = "/session", query = { token = "{captured.output}" } }
}

provider "httpclient" {
  base_url = "https://api.example.com"
  auth     = { bearer_token = ephemeral.httpclient_request.token.output }
}

variable "key" {
  type      = string
  ephemeral = true
}
```

The login request can run more than once in a plan or apply, so it should not have side effects that matter.

## Where credentials are sent

Only to the host in `base_url`. A redirect to another host does not carry them, and a pagination link to another host is
refused.
