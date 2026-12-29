---
title: "State and secrets"
description: "What is stored, what is hidden, and what is never kept."
---

| Value | In state | In plans and output | In logs |
| --- | --- | --- | --- |
| Provider `auth`, `headers` and `tls` | never | hidden | never |
| `secret_body`, `secret_headers` | never | hidden | never |
| `body`, request settings, `captured` | **yes** | shown | never |
| `output` of a request | **yes** | shown | never |
| `sensitive_output` of a request | **yes** | hidden | never |
| Output of the ephemeral resource | never | hidden | never |

- **Do not capture secrets.** `captured` is stored in state. The same goes for a request that returns a key: with
  `sensitive = true` it is hidden from plans, but still stored.
- **Do not put credentials in `headers` of a request.** Use the provider's `headers` or `auth`.
- **`secret_body` works for create and update only.** Reading and deleting happen when the configuration may be gone, so
  they authenticate through the provider.

## Error messages

A failed request shows the start of the response, because that is usually where the reason is. Known secrets are replaced
by `***`. The provider knows its own credentials, and during a create or update also `secret_body` and `secret_headers`.
An API that repeats a secret field in a later read error would show it.

For the ephemeral resource, and for a request with `sensitive = true`, errors do not show the response at all.

## Logs

With `TF_LOG_PROVIDER=DEBUG`, the provider logs the method, host, path, status, duration and attempt of each request. It never logs
headers, query values or bodies.
