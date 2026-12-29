---
title: "Import"
description: "Bring existing objects under management."
---

An import cannot see your configuration, so the import ID tells the provider how to read the object. It is a JSON
document with three keys:

| Key | Content |
| --- | --- |
| `read` | The `read` settings, the same as in your configuration |
| `body` | The fields to manage. The values may be `null`; they are filled in from the API |
| `captured` | Captured values that `read` or later requests need. Optional |

```bash
terraform import httpclient_object.project '{
  "read": {"path": "/projects/{captured.id}"},
  "body": {"name": null, "members": [{"user": null}]},
  "captured": {"id": "42"}
}'
```

An `import` block can build the document with `jsonencode`:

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

## The first apply

The first plan after an import shows an update, because state does not hold the other requests yet. If the object
matches `body`, that apply sends nothing. If it differs, the plan shows the difference and the apply sends one update.

If you set `secret_body_version`, the first apply only records it and does not send the secret. The plan says so. Raise
the version to send it.

For a list of objects, give one element with the fields you manage. Every element in the API is read with those fields.
