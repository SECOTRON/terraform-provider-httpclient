---
title: "REST objects"
description: "Lists, forced replacement, wrapped responses, IDs in headers and secret fields."
---

What real APIs add to the [quick start](../get-started/quickstart.md), and the setting for each case.

| The API | Setting |
| --- | --- |
| Wraps the object: `{"data": {...}}` | `select` in `read`, [below](#a-wrapped-response) |
| Returns the ID only in a header | `capture` from `created_headers`, [below](#an-id-in-a-header) |
| Needs a password or key in the body | `secret_body`, [below](#a-secret-field) |
| Cannot change some fields | `replace_on = ["network"]`, which covers `network.id` too |
| Cannot change anything | leave out `update`: every change replaces the object |
| Returns lists in another order | [`list_keys`](../concepts/drift-and-lists.md#lists) |
| Cannot return the object | `detect_drift = false`, and leave out `read` |
| Must keep the object after destroy | `on_destroy = "forget"` in place of `delete` |
| Does not take JSON | `text`, `form`, `file` or `multipart` in the request |

## A wrapped response

`select` is a [JMESPath](https://jmespath.org) expression. It can also rename fields.

```hcl
resource "httpclient_object" "user" {
  body    = { mail = "ann@example.com" }
  capture = { id = "created.data.id" }

  create = { path = "/users" }
  read = {
    path   = "/users/{captured.id}"
    select = "data.{mail: email_address}"
  }
  update = { path = "/users/{captured.id}" }
  delete = { path = "/users/{captured.id}" }
}
```

`created` is the whole response to the create request. `read` is the object after `select`.

## An ID in a header

```hcl
resource "httpclient_object" "queue" {
  body    = { depth = 10 }
  capture = { self = "created_headers.location" }

  create = { path = "/queues" }
  read   = { path = "{captured.self}" }
  delete = { path = "{captured.self}" }
}
```

- Header names are in lower case. A name with a dash needs quotes: `created_headers.\"x-queue-id\"`.
- A path that is only a token may hold a full address, on the same host. Next to other text, as in
  `/queues/{captured.id}`, the value is escaped.

## A secret field

```hcl
resource "httpclient_object" "database" {
  body    = { name = "orders" }
  capture = { id = "created.id" }

  secret_body         = { admin_password = var.password }
  secret_body_version = 1

  create = { path = "/databases" }
  read   = { path = "/databases/{captured.id}" }
  update = { path = "/databases/{captured.id}" }
  delete = { path = "/databases/{captured.id}" }
}
```

`secret_body` is merged over `body` when it is sent, and is never stored. Terraform cannot see that it changed: raise
`secret_body_version` to send a new value.
