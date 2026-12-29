---
title: "Install"
description: "Add the provider to a Terraform or OpenTofu configuration."
---

Add the provider to your configuration and run `terraform init` or `tofu init`:

```hcl
terraform {
  required_providers {
    httpclient = {
      source  = "secotron/httpclient"
      version = "~> 0.1"
    }
  }
}

provider "httpclient" {
  base_url = "https://api.example.com/v1"
}
```

One provider block talks to one API. For several APIs, use an
[alias](https://developer.hashicorp.com/terraform/language/providers/configuration#alias-multiple-provider-configurations)
for each.

## Supported versions

| Feature | Terraform | OpenTofu |
| --- | --- | --- |
| Objects, requests, data source | 1.11 and later | 1.11 and later |
| Ephemeral resource and write-only secrets | 1.11 and later | 1.11 and later |
| Action | 1.14 and later | not available |

Releases are signed, and each archive has a build attestation. Check a downloaded archive with
`gh attestation verify <archive> --repo SECOTRON/terraform-provider-httpclient`.
