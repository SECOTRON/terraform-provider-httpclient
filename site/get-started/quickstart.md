---
title: "Quick start"
description: "Manage your first API object in four requests."
---

This example manages a project in an API that returns an ID when the project is created.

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

1. **`body`** holds the fields you manage. They are sent on create and update.
2. **`create`** sends `POST /projects`. The default methods are `POST`, `GET`, `PUT` and `DELETE`.
3. **`capture`** keeps `id` from the response to the create request.
4. **`{captured.id}`** puts it in the paths of the other requests.

Run `terraform apply`. The provider creates the project and reads it back. Run `terraform plan`: it reports no changes,
even though the API returned more fields than you sent.

Now change `public` to `true`. The plan shows an update of that one field, and applying it sends one `PATCH`. If someone
changes `name` in the API's own console, the next plan shows that too.

## Next

- [REST objects](../guides/rest-object.md): lists, replacement and defaults set by the API
- [APIs that are not REST](../guides/rpc-api.md)
- [Authentication](../guides/authentication.md)
- [What is stored in state](../concepts/state-and-secrets.md)
