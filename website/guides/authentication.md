---
title: "Authentication"
description: "Bearer tokens, basic, Digest, OAuth2, AWS signatures, API keys and mutual TLS."
---

Credentials belong in the provider block. They are never written to state, and changing one never changes a resource.

| Method | Setting |
| --- | --- |
| Bearer token | `auth = { bearer_token = var.token }` |
| Basic | `auth = { basic = { username = "u", password = var.password } }` |
| Digest | `auth = { digest = { username = "u", password = var.password } }` |
| OAuth2 client credentials | `auth = { oauth2_client_credentials = { ... } }`, [below](#oauth2-client-credentials) |
| AWS Signature Version 4 | `auth = { aws_sigv4 = { region = "eu-west-1", service = "execute-api" } }` |
| API key header | `headers = { "X-Api-Key" = var.key }` |
| Client certificate | `tls = { client_cert_pem = file("c.pem"), client_key_pem = var.key }` |
| A login call of the API | ephemeral resource, [below](#a-login-request) |

- Set at most one method in `auth`.
- AWS without `access_key_id` uses the standard credential chain: environment, profiles, roles.
- Credentials are sent only to the host in `base_url`. A redirect to another host does not carry them.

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

## A login request

![Life of a login token: open sends POST /session with your key, the token stays in memory, and the provider signs in with it. Renew sends POST /session/renew at every renew_interval, and close sends DELETE /session when the run ends. The token is not in state, in the plan file or in logs.](../diagrams/login.light.svg#gh-light-mode-only)
![Life of a login token: open sends POST /session with your key, the token stays in memory, and the provider signs in with it. Renew sends POST /session/renew at every renew_interval, and close sends DELETE /session when the run ends. The token is not in state, in the plan file or in logs.](../diagrams/login.dark.svg#gh-dark-mode-only)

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

The login can run more than once in a plan or apply, so it should have no side effects that matter.
