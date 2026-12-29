---
title: "EZCA domain registration"
description: "Manage certificate-authority domain registrations in Keytos EZCA."
---

[Keytos EZCA](https://www.keytos.io) issues certificates for domains registered with a certificate authority. This
example manages one registration. It was checked against a live EZCA tenant in December 2026.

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
    success_when = "Success || contains(not_null(Message, ''), 'was not found')"
  }
}

variable "ezca_token" {
  type      = string
  ephemeral = true
}
```

| EZCA | What the example does |
| --- | --- |
| Answers `{"Success": ..., "Message": ...}` with status 200 | `success_when` decides whether a write worked |
| Needs `DomainID` to update, but returns it only on read | `capture` from `read`, then `extra_body` |
| Answers status 400 without `TenantID` and `CAFriendlyName` | The read sends both. Find them with `GET /api/CA/GetCATemplates?caID=...` |
| Resets settings that an update leaves out | Put each one that must differ from the default in `body`, such as `NotifyCertRenewalInAkv` |
| Deletes with `DeleteDomain` for domain owners | `AdminDeleteDomain` is for PKI administrators |

The token is an Entra ID token for Azure Resource Manager, from `az account get-access-token`. It opens more than EZCA,
so treat it as a secret.

## A missing domain looks like an outage

EZCA answers a read of a missing domain with an empty status 500, hence `absent = { status = [500] }`. If EZCA itself
fails with status 500, the plan shows that the domain will be created. **Check every unexpected create before you apply
it**, and do not use this setting where plans are applied unseen. A delete that fails with status 500 stays an error.
