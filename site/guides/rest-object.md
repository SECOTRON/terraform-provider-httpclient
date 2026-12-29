---
title: "REST objects"
description: "Lists, forced replacement, wrapped responses, IDs in headers and secret fields."
---

The [quick start](../get-started/quickstart.md) covers the basic shape. This page covers what real APIs add to it.

## The response wraps the object

If the API returns `{"data": {...}}`, pick the object with `select`, a [JMESPath](https://jmespath.org) expression. It
can also rename fields, when the API returns them under other names than it accepts.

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

## The ID is only in a header

Capture it from `created_headers`, whose names are in lower case. Many APIs return the address of the new object in
`Location`. A path that is only a token may hold such an address, as long as it is on the same host:

```hcl
resource "httpclient_object" "queue" {
  body    = { depth = 10 }
  capture = { self = "created_headers.location" }

  create = { path = "/queues" }
  read   = { path = "{captured.self}" }
  delete = { path = "{captured.self}" }
}
```

Next to other text, as in `/queues/{captured.id}`, a value is escaped and stays one part of the path. A header name with
a dash needs quotes: `created_headers.\"x-queue-id\"`.

This object has no `update`, so every change replaces it.

## Some fields cannot change

List them in `replace_on`. A path covers everything below it: `network` covers `network.id`.

## The API returns lists in another order

Name the field that identifies an element in `list_keys`, or `*` for a list of plain values. See
[drift and lists](../concepts/drift-and-lists.md).

## The API needs a secret field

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

`secret_body` is merged over `body` when it is sent, and is never stored. Because it is not stored, Terraform cannot
see that it changed: raise `secret_body_version` to send a new value.

## The API cannot return the object

Set `detect_drift = false` and leave out `read`. Changes made outside Terraform then stay unseen.

## The object must survive Terraform

Set `on_destroy = "forget"` in place of `delete`. Destroying the resource then only removes it from state.

## The body is not JSON

A request can send `text`, `form`, `file` or `multipart` instead. `body` still says what to compare after reading.
