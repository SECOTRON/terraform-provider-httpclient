---
title: "Asynchronous operations"
description: "Wait for work that continues after the response."
---

Add `poll` to a request that starts work and returns before it is done.

```hcl
resource "httpclient_object" "cluster" {
  body    = { name = "prod", nodes = 3 }
  capture = { id = "created.id", job = "created.job_id" }

  create = {
    path = "/clusters"
    poll = {
      path      = "/jobs/{captured.job}"
      until     = "state == 'done'"
      fail_when = "state == 'failed'"
      interval  = "10s"
      timeout   = "30m"
    }
  }
  read = { path = "/clusters/{captured.id}" }
  delete = {
    path = "/clusters/{captured.id}"
    poll = { path = "/clusters/{captured.id}" }
  }
}
```

- `until` ends the wait. `fail_when` stops it with an error. Without `fail_when`, a failed job is only noticed when
  `timeout` passes.
- For `delete`, `until` is optional: without it, poll the object itself, and the wait ends when it is absent
  as described by `read.absent`.
- In a `poll`, `timeout` limits the whole wait. Elsewhere it limits one attempt.

If waiting for a create fails, the object is saved as tainted, so the next apply replaces it. If it turns out to be
fine, run `terraform untaint` on it.

## Objects that appear late

Some APIs accept a create and return 404 for a few seconds. The provider reads again for up to 30 seconds. Change that
with `settle_timeout` in `read`.
