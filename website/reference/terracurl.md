---
title: "Compared with TerraCurl"
description: "What differs from TerraCurl, and how to move."
---

[TerraCurl](https://github.com/devops-rob/terraform-provider-terracurl) covers similar ground. This provider was written
separately, with a schema of its own. Compared with the documentation and issues of TerraCurl 2.11.0:

| Capability | TerraCurl | httpclient |
| --- | --- | --- |
| Object, data source, ephemeral resource, action | yes | yes |
| Update in place | no | yes |
| Drift | whole response minus ignored fields, then replace | per field, repaired in place |
| Lists compared without order | no | yes |
| Polling | no ([#60](https://github.com/devops-rob/terraform-provider-terracurl/issues/60)) | yes |
| Success judged from the response content | no | yes |
| Values from the create response in later calls | destroy only | read, update, delete |
| Paginated reads | no | yes |
| OAuth2 client credentials, AWS SigV4 | no ([#114](https://github.com/devops-rob/terraform-provider-terracurl/issues/114)) | yes |
| Rotating a token | can replace the resource ([#67](https://github.com/devops-rob/terraform-provider-terracurl/issues/67)) | never touches resources |
| Write-only secrets | kept in private state | never kept |
| Import | ID only | full |
| TLS settings and credentials | per request | per provider alias |
| Caching a data source, local command before a request | no ([#111](https://github.com/devops-rob/terraform-provider-terracurl/issues/111), [#51](https://github.com/devops-rob/terraform-provider-terracurl/issues/51)) | no |

## Moving

The state of one provider cannot be read by the other, so there is no automatic conversion.

1. Write an `httpclient_object` for each object: the fields in `body`, the calls in `create`, `read`, `update` and
   `delete`.
2. Move credentials and TLS settings to the provider block.
3. Remove the old resource from state with a
   [`removed` block](https://developer.hashicorp.com/terraform/language/block/removed) that sets `destroy = false`.
4. [Import](../guides/import.md) the object into the new resource.
5. Run `terraform plan`. It should show no difference in `body`.
