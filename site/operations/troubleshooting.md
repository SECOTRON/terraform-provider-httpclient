---
title: "Troubleshooting"
description: "Common errors and what to do about them."
---

## Every plan shows the same change

The API does not return what you sent. The plan names the field.

- It returns the field in another form: list it in `ignore_drift`, or write it the way the API does.
- It returns the field under another name: rename it with `select` in `read`.
- It never returns the field: move it to `secret_body`, or list it in `ignore_drift`.
- It returns a list in another order: set `list_keys`.

## Reading fails, and correcting `read` does not help

Refresh uses the settings from the last apply. Correct the configuration, then apply once without refresh:

```bash
terraform apply -refresh=false
```

## Destroying fails because `delete` is wrong

Destroy also uses the settings from the last apply. Correct `delete`, run `terraform apply`, then destroy.

## "The object may exist"

The connection was lost after a create was sent. The provider does not send it again, because that could make a second
object. Look in the API: if the object is there, [import](../guides/import.md) it. Otherwise apply again.

## The object is tainted after a create

The create request worked, but waiting for it failed or the object could not be found afterwards. Check it in the API.
If it is fine, run `terraform untaint` on it. Otherwise the next apply replaces it.

## A captured value is null

The expression found nothing in the response, so a request that needs the value fails before it is sent. Check the
expression against a real response. Changing a `read` capture reads the object again. A `created` capture cannot be
filled in later.

## "The response is an HTML page"

The address is probably wrong, or a login page or proxy answered in place of the API. If the API really answers with
HTML, set `response_format = "text"` on that request.

## Every apply replaces the object

A field in `replace_on` that the API never returns, or returns in another form, looks changed every time. The provider
warns about it after the create. Add the field to `ignore_drift`; changing it in the configuration still replaces the
object.

## A changed file is not sent again

Only the path of a `file` is stored, so the provider does not see new content. Add its hash to `triggers` of
`httpclient_request`: `triggers = filesha256("app.zip")`.

## Too many requests

Status 429 is retried, and `Retry-After` is respected up to `retry.max_wait`. If that is not enough, set
`max_concurrent_requests` in the provider.

## Which requests are sent again

| Request | Retried after |
| --- | --- |
| Read, poll, delete, update with `PUT` | connection errors, 408, 429, 5xx |
| Create, update with another method | 429, or a connection that failed before sending |

Turn retries off with `retry = { max_attempts = 1 }`.

## See what is sent

Run with `TF_LOG_PROVIDER=DEBUG`. It shows each request without headers, query values or bodies.
