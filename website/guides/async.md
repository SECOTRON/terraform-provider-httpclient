---
title: "Asynchronous operations"
description: "Wait for work that continues after the response."
---

Add `poll` to a request that starts work and returns before it is done.

![How polling works: create answers 202 with a job. The provider requests the job at every interval. If fail_when is true or the timeout is reached, the apply fails and the object is tainted. If until is true, the object is read back. Otherwise the provider waits and polls again.](../diagrams/polling.light.svg#gh-light-mode-only)
![How polling works: create answers 202 with a job. The provider requests the job at every interval. If fail_when is true or the timeout is reached, the apply fails and the object is tainted. If until is true, the object is read back. Otherwise the provider waits and polls again.](../diagrams/polling.dark.svg#gh-dark-mode-only)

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

| Setting | Without it |
| --- | --- |
| `until` | Required, except for `delete`: there, poll the object itself until it is absent |
| `fail_when` | A failed job is only noticed when `timeout` passes |
| `timeout` | In `poll` it limits the whole wait. Elsewhere it limits one attempt |

If a tainted object turns out to be fine, run `terraform untaint` on it.

## Objects that appear late

Some APIs accept a create and return 404 for a few seconds. The provider reads again for up to 30 seconds. Change that
with `settle_timeout` in `read`.
