---
title: "Troubleshooting"
description: "Common errors and what to do about them."
---

Run with `TF_LOG_PROVIDER=DEBUG` to see each request, without headers, query values or bodies.

## Plans

| You see | Cause | Do this |
| --- | --- | --- |
| The same change in every plan | The API returns the field in another form | List it in `ignore_drift`, or write it the way the API does |
| | It returns the field under another name | Rename it with `select` in `read` |
| | It never returns the field | Move it to `secret_body` |
| | It returns the list in another order | Set [`list_keys`](../concepts/drift-and-lists.md#lists) |
| Every apply replaces the object | A field in `replace_on` is never returned, or returned in another form | Add it to `ignore_drift` too |
| A changed file is not sent | Only the path of a `file` is stored | `triggers = filesha256("app.zip")` |

## Requests

| You see | Cause | Do this |
| --- | --- | --- |
| "The object may exist" | The connection was lost after a create was sent | Look in the API. If it is there, [import](../guides/import.md) it. Otherwise apply again |
| The object is tainted | It was created, but waiting for it failed | If it is fine, `terraform untaint`. Otherwise the next apply replaces it |
| A captured value is null | The expression found nothing in the response | Check it against a real response |
| "The response is an HTML page" | A wrong address, a login page or a proxy | Correct it, or set `response_format = "text"` if HTML is expected |
| Too many requests | The API limits the rate | Set `max_concurrent_requests` in the provider |

## A wrong `read` or `delete`

Refresh and destroy use the settings from the last apply. Correct the configuration, then save it without a refresh:

```bash
terraform apply -refresh=false
```

## Which requests are sent again

| Request | Retried after |
| --- | --- |
| Read, poll, delete, update with `PUT` | connection errors, 408, 429, 5xx |
| Create, update with another method | 429, or a connection that failed before sending |

`Retry-After` is respected up to `retry.max_wait`. Turn retries off with `retry = { max_attempts = 1 }`.
