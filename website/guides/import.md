---
title: "Import"
description: "Bring existing objects under management."
---

An import cannot see your configuration, so the import ID tells the provider how to read the object.

```hcl
import {
  to = httpclient_object.project
  id = jsonencode({
    read     = { path = "/projects/{captured.id}" }
    body     = { name = null }
    captured = { id = "42" }
  })
}

resource "httpclient_object" "project" {
  body    = { name = "Website" }
  capture = { id = "created.id" }

  create = { path = "/projects" }
  read   = { path = "/projects/{captured.id}" }
  update = { path = "/projects/{captured.id}" }
  delete = { path = "/projects/{captured.id}" }
}
```

| Key | Content |
| --- | --- |
| `read` | The same `read` settings as in your configuration |
| `body` | The fields to manage. Values may be `null`: they are filled in from the API. For a list of objects, give one element |
| `captured` | Captured values that the requests need. Optional |

On the command line, the ID is the same document as JSON:

```bash
terraform import httpclient_object.project '{
  "read": {"path": "/projects/{captured.id}"},
  "body": {"name": null, "members": [{"user": null}]},
  "captured": {"id": "42"}
}'
```

## The first apply

The first plan shows an update, because state does not hold the other requests yet.

| The object | The first apply sends |
| --- | --- |
| Matches `body` | Nothing |
| Differs from `body` | One update, shown in the plan |
| Has a `secret_body_version` | No secret. Raise the version to send it |
