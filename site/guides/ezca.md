---
title: "EZCA domain registration"
description: "Manage certificate-authority domain registrations in Keytos EZCA."
---

[Keytos EZCA](https://www.keytos.io) issues certificates for domains registered with one of its certificate
authorities. This example manages such a registration.

> Reading and import planning were checked against a live EZCA tenant in December 2026. Create, update and delete follow
> EZCA's public API description and are not verified yet.

```hcl
provider "httpclient" {
  base_url = "https://eu.ezca.io" # or https://portal.ezca.io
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
    body = {
      TenantID       = var.tenant_id
      CAID           = var.ca_id
      CAFriendlyName = var.ca_name
      TemplateID     = var.template_id
      Domain         = local.domain
    }
    absent = { status = [500] } # see below
  }
  update = {
    method       = "POST"
    path         = "/api/CA/UpdateDomainDetails"
    extra_body   = { DomainID = "{captured.domain_id}" }
    success_when = "Success"
  }
  delete = {
    path         = "/api/CA/AdminDeleteDomain"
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
- The read needs `TenantID` and `CAFriendlyName` too. Without them EZCA answers with an empty status 400. Both are in the
  answer of `GET /api/CA/GetCATemplates?caID=...`.
- The token is an Entra ID token for Azure Resource Manager, as returned by `az account get-access-token`. It is valid
  for more than EZCA, so treat it as a secret.
- `DeleteDomain` is for domain owners, `AdminDeleteDomain` for PKI administrators.

## A missing domain looks like an outage

EZCA answers a read of a domain that does not exist with an empty status 500, hence `absent = { status = [500] }`. If
EZCA itself fails with status 500, the plan therefore shows that the domain will be created. **Check every unexpected
create before you apply it**, and do not use this setting where plans are applied unseen.

A delete that fails with status 500 is still an error, and the domain stays in state.
