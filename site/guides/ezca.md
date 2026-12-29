---
title: "EZCA domain registration"
description: "Manage certificate-authority domain registrations in Keytos EZCA."
---

[Keytos EZCA](https://www.keytos.io) issues certificates for domains registered with one of its certificate
authorities. This example manages such a registration.

> **Not yet verified against a live EZCA tenant.** The requests follow EZCA's public API description. How EZCA reports a
> domain that does not exist is not documented there, so check `absent` before relying on it: read a domain that is not
> registered, and match its exact message with `when`.

```hcl
provider "httpclient" {
  base_url = "https://portal.ezca.io"
  auth     = { bearer_token = var.ezca_token }
}

locals {
  domain = "example.com"
}

resource "httpclient_object" "domain" {
  body = {
    CAID       = var.ca_id
    TemplateID = var.template_id
    Domain     = local.domain
    Owners     = [{ ObjectId = var.owner_id, FriendlyName = "PKI team", ObjectType = "Group" }]
  }

  replace_on = ["CAID", "TemplateID", "Domain"]
  list_keys  = { Owners = "ObjectId" }
  capture    = { domain_id = "read.DomainID" }

  create = {
    path         = "/api/CA/RegisterNewDomain"
    success_when = "Success"
  }
  read = {
    method = "POST"
    path   = "/api/CA/PKIAdminGetDomainDetails"
    body   = { CAID = var.ca_id, TemplateID = var.template_id, Domain = local.domain }
    absent = { status = [404] } # to be confirmed
  }
  update = {
    method       = "POST"
    path         = "/api/CA/UpdateDomainDetails"
    extra_body   = { DomainID = "{captured.domain_id}" }
    success_when = "Success"
  }
  delete = {
    path         = "/api/CA/DeleteDomain"
    query        = { caID = var.ca_id, templateID = var.template_id, domain = local.domain }
    success_when = "Success"
  }
}

variable "ezca_token" {
  type      = string
  ephemeral = true
}
```

- EZCA answers `{"Success": ..., "Message": ...}`, so `success_when` decides whether a write worked.
- The update needs `DomainID`, which only the read returns.
- Owners are compared by `ObjectId`, so their order does not matter. An owner added in the portal shows up in the next
  plan.
