---
title: "APIs that are not REST"
description: "Named operations, POST for everything, and errors inside a 200 response."
---

Some APIs have one URL per operation, use `POST` for all of them and report failure inside a successful response. Every
request has its own method, path and body, so these need no workaround.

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

- **`success_when`** must be `true`, or the request counts as failed. The error shows the response.
- **`absent`** says how the API reports that an object does not exist. The default is status 404. Get this right first:
  if the API answers 200 with an error, a deleted object would otherwise be an error rather than something to create.
- **`extra_body`** adds fields to one request without managing them.
- **`capture` from `read`** finds the ID when the create response does not contain it.

A JSON value that is only a token, such as `"{captured.internal_id}"`, keeps its type: a number stays a number. Write
`{{` and `}}` for literal braces.
