---
title: "Drift and lists"
description: "How the provider decides that something changed."
---

After every read, the provider keeps the fields that appear in your `body` and drops the rest. The plan compares what is
left with your configuration.

| Situation | Plan |
| --- | --- |
| The API returns an extra field | no change |
| A managed field has another value | update of that field |
| A managed field is missing from the response | update, from `null` |
| `1` and `1.0`, or keys in another order | no change |
| The object is absent | create |
| The request fails | error, never a change |

If the API never returns a field, such as a password, use `secret_body`. If it returns the field in another form, list
the path in `ignore_drift`. Its remote value is then ignored, but changing it in the configuration still sends an update.

To ignore a field of your own configuration, for example a value that differs on every run, name just that field:

```terraform
lifecycle {
  ignore_changes = [body.path]
}
```

## Lists

Lists are compared in order, unless you name a key:

```hcl
resource "httpclient_object" "team" {
  body = {
    name    = "Platform"
    members = [{ user = "ann", role = "owner" }, { user = "bob", role = "viewer" }]
    tags    = ["a", "b"]
  }
  list_keys = {
    members = "user" # pair elements by this field
    tags    = "*"    # compare plain values as a set
  }
  capture = { id = "created.id" }

  create = { path = "/teams" }
  read   = { path = "/teams/{captured.id}" }
  update = { path = "/teams/{captured.id}" }
  delete = { path = "/teams/{captured.id}" }
}
```

An element that exists only in the API is drift. It is shown in the plan, and the next apply sends your list without it.

## Changing how requests are made

Refresh and destroy use the settings saved by the last apply, not the ones in your configuration. A change to a path or
header is an update in the plan, but sends no write. If `read` or `capture` changed, it sends one read.
