---
title: "Quick start"
description: "Manage your first API object in four requests."
---

Manage a project in an API that has no provider.

![How an ID is captured: create sends POST /projects, the API answers with id 42, capture keeps created.id, and the path /projects/{captured.id} then becomes GET, PATCH and DELETE /projects/42. The ID is kept in state, so refresh and destroy work without your configuration.](../diagrams/captured-id.light.svg#gh-light-mode-only)
![How an ID is captured: create sends POST /projects, the API answers with id 42, capture keeps created.id, and the path /projects/{captured.id} then becomes GET, PATCH and DELETE /projects/42. The ID is kept in state, so refresh and destroy work without your configuration.](../diagrams/captured-id.dark.svg#gh-dark-mode-only)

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

- `body` holds the fields you manage. It is sent on create and update.
- The default methods are `POST`, `GET`, `PUT` and `DELETE`.

## Try it

| Do this | You see |
| --- | --- |
| `terraform apply` | The project is created and read back |
| `terraform plan` | No changes, even if the API returned more fields than you sent |
| Set `public` to `true` and apply | An update of that field, sent as one `PATCH` |
| Change `name` in the API's own console and plan | The change, and an update that undoes it |

## Next

- [REST objects](../guides/rest-object.md)
- [APIs that are not REST](../guides/rpc-api.md)
- [Authentication](../guides/authentication.md)
- [What is stored in state](../concepts/state-and-secrets.md)
