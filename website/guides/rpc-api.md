---
title: "APIs that are not REST"
description: "Named operations, POST for everything, and errors inside a 200 response."
---

Some APIs have one URL per operation and report failure inside a successful response. Every request has its own method,
path and body, and you say what a response means.

![How the response to a read is judged, in this order: a status that means absent, 404 or your list, makes the object missing. Any other status outside the success list is a failure. If absent.when is true, the object is missing. If success_when is false, the read failed. Otherwise the object is found. A missing object is created by the plan, a failure is an error and nothing is planned.](../diagrams/read-result.light.svg#gh-light-mode-only)
![How the response to a read is judged, in this order: a status that means absent, 404 or your list, makes the object missing. Any other status outside the success list is a failure. If absent.when is true, the object is missing. If success_when is false, the read failed. Otherwise the object is found. A missing object is created by the plan, a failure is an error and nothing is planned.](../diagrams/read-result.dark.svg#gh-dark-mode-only)

```hcl
resource "httpclient_object" "registration" {
  body = {
    Name   = "example"
    Owners = [{ Id = "o1" }]
  }

  replace_on = ["Name"]
  list_keys  = { Owners = "Id" }
  capture    = { internal_id = "read.InternalId" }

  create = {
    path         = "/api/Register"
    success_when = "Success"
  }
  read = {
    method = "POST"
    path   = "/api/GetDetails"
    body   = { Name = "example" }
    absent = { when = "Error == 'NotFound'" }
  }
  update = {
    method       = "POST"
    path         = "/api/UpdateDetails"
    extra_body   = { InternalId = "{captured.internal_id}" }
    success_when = "Success"
  }
  delete = {
    path         = "/api/Remove"
    query        = { name = "example" }
    success_when = "Success"
  }
}
```

| Setting | What it does |
| --- | --- |
| `success_when` | Must be `true`, or the request fails and the error shows the response |
| `absent.when` | Says that a successful response means "does not exist". Match the exact message |
| `absent.status` | Says which statuses mean "does not exist" |
| `success_status` | Accepts other statuses, such as `[200, 422]`, so that `absent.when` can look at them |
| `extra_body` | Adds fields to one request without managing them. `"{captured.x}"` alone keeps its type |
| `capture` from `read` | Finds an ID that the create response does not contain |

- **A missing object and an outage can look alike.** With `absent = { status = [500] }`, a server failure looks like a
  missing object. Check unexpected creates before you apply.
- **A delete that fails is an error**, unless a read then shows that the object is gone. A 5xx status never proves that.
- Write `{{` and `}}` for literal braces.
