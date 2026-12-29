# HTTP Client provider for Terraform and OpenTofu

A generic CRUD provider for HTTP APIs. Describe the requests that create, read, update and delete an object, and manage
it like any other resource: readable plans, updates in place, drift detection and import.

```hcl
provider "httpclient" {
  base_url = "https://api.example.com/v1"
  auth     = { bearer_token = var.token }
}

resource "httpclient_object" "project" {
  body    = { name = "Website", public = false }
  capture = { id = "created.id" }

  create = { path = "/projects" }
  read   = { path = "/projects/{captured.id}" }
  update = { method = "PATCH", path = "/projects/{captured.id}" }
  delete = { path = "/projects/{captured.id}" }
}
```

- Only the fields you manage are compared, so values the API adds never cause a change.
- Works with APIs that are not REST: `POST` for everything, errors inside a 200 response, IDs in headers, jobs to wait for.
- Bearer, basic, Digest, OAuth2 client credentials, AWS SigV4, API keys and mutual TLS. Credentials never reach state.
- Also reads paginated lists, sends one-off requests, and fetches short-lived tokens.

Guides are on [docs.secotron.eu](https://docs.secotron.eu/httpclient/). The reference is in [docs/](docs/index.md).

## Development

You need Go, golangci-lint, Node.js, and Terraform or OpenTofu.

| Command | What it does |
| --- | --- |
| `make check` | Formatting, linters and unit tests |
| `make testacc`, `make testacc-tofu` | Acceptance tests with a real CLI against a local test server |
| `make generate` | Rebuilds the reference in `docs/` |
| `make docs-check` | Checks that the reference is current and the guides are sound |

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems as described in [SECURITY.md](SECURITY.md).

Licensed under [MPL-2.0](LICENSE).
