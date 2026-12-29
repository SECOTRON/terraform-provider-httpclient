---
title: "State and secrets"
description: "What is stored, what is hidden, and what is never kept."
---

Credentials and write-only fields are never stored. Everything else you set is.

![Where values go: auth, headers and tls of the provider, secret_body, secret_headers and the ephemeral request are used for the API only. The body and request settings go to the API and to the state file. Captured values and output from the API also go to the state file.](../diagrams/secrets.light.svg#gh-light-mode-only)
![Where values go: auth, headers and tls of the provider, secret_body, secret_headers and the ephemeral request are used for the API only. The body and request settings go to the API and to the state file. Captured values and output from the API also go to the state file.](../diagrams/secrets.dark.svg#gh-dark-mode-only)

| Value | In state | In plans and output |
| --- | --- | --- |
| Provider `auth`, `headers` and `tls` | never | hidden |
| `secret_body`, `secret_headers` | never | hidden |
| Output of the ephemeral resource | never | hidden |
| `body`, request settings, `captured`, `output` | **yes** | shown |
| `sensitive_output` of a request | **yes** | hidden |

- **Do not capture secrets**, and do not put credentials in the `headers` of a request.
- **`secret_body` works for create and update only.** Read and delete authenticate through the provider.

## Errors and logs

- A failed request shows the start of the response, with known secrets replaced by `***`. An API that repeats a secret
  field in a later read error would show it.
- For the ephemeral resource, and with `sensitive = true`, errors do not show the response.
- `TF_LOG_PROVIDER=DEBUG` logs the method, host, path, status, duration and attempt. It never logs headers, query values
  or bodies.
