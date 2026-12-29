---
title: "Drift and lists"
description: "How the provider decides that something changed."
---

After every read, the provider keeps the fields in your `body` and compares only those.

![How a plan is decided: the object is read. A failed request is an error and nothing is planned. An absent object is created. If no field you manage differs, there is no change, and extra fields from the API are ignored. If one differs, the object is updated, or replaced when the field is in replace_on or there is no update request.](../diagrams/drift.light.svg#gh-light-mode-only)
![How a plan is decided: the object is read. A failed request is an error and nothing is planned. An absent object is created. If no field you manage differs, there is no change, and extra fields from the API are ignored. If one differs, the object is updated, or replaced when the field is in replace_on or there is no update request.](../diagrams/drift.dark.svg#gh-dark-mode-only)

| Situation | Result |
| --- | --- |
| A field you manage is missing from the response | update, from `null` |
| `1` and `1.0`, or keys in another order | no change |
| The API never returns the field, such as a password | use `secret_body` |
| The API returns the field in another form | list its path in `ignore_drift`: a change in your configuration is still sent |
| Your own value differs on every run | `lifecycle { ignore_changes = [body.path] }` |

## Lists

Lists are compared in order, unless you name a key. An element that exists only in the API is drift: the next apply sends
your list without it.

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

## Changing how requests are made

Refresh and destroy use the settings saved by the last apply. A changed path or header shows as an update in the plan, but
sends no write.
