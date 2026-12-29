---
title: "Compared with TerraCurl"
description: "What differs from TerraCurl, and how to move."
---

[TerraCurl](https://github.com/devops-rob/terraform-provider-terracurl) covers similar ground. This provider was written
separately, with a schema of its own. The comparison is based on the documentation and issues of TerraCurl 2.11.0.

| Capability | TerraCurl | httpclient |
|---|---|---|
| Managed object, data source, ephemeral with renew and close, action | yes | yes |
| In-place update call | no | yes |
| Drift | whole response minus ignored fields, then replace | per field, repaired in place |
| Lists compared without order | no | yes |
| Asynchronous operations with polling | no ([#60](https://github.com/devops-rob/terraform-provider-terracurl/issues/60)) | yes |
| Success judged from response content | no | yes |
| Values from the create response or its headers used in later calls | destroy only | read, update, delete |
| JSON, text, file and multipart bodies; base64 responses | yes | yes, plus forms |
| Paginated reads | no | yes |
| Basic, bearer, Digest | headers or Digest | built in |
| OAuth2 client credentials, AWS SigV4 | no ([#114](https://github.com/devops-rob/terraform-provider-terracurl/issues/114)) | yes |
| Rotating a token | can replace the resource ([#67](https://github.com/devops-rob/terraform-provider-terracurl/issues/67)) | never touches resources |
| Proxy for `localhost` targets | no ([#178](https://github.com/devops-rob/terraform-provider-terracurl/issues/178)) | yes, when set explicitly |
| Write-only secrets | kept in private state | never kept |
| Usable import | ID only | full |

Two things TerraCurl allows are left out on purpose. TLS settings and long-lived credentials are set per provider alias
instead of per request. And read and delete cannot use a write-only secret of the resource, because that would mean
storing it.

These are not supported here either: caching a data source between runs
([#111](https://github.com/devops-rob/terraform-provider-terracurl/issues/111)) and running a local command before a
request ([#51](https://github.com/devops-rob/terraform-provider-terracurl/issues/51)). For a directory of CA
certificates, join the files: `ca_cert_pem = join("\n", [for f in fileset("certs", "*.pem") : file("certs/${f}")])`.

## Moving

There is no automatic conversion. The state of one provider cannot be read by the other.

1. Write an `httpclient_object` for each object: put the fields you manage in `body`, and the calls in `create`,
   `read`, `update` and `delete`.
2. Move credentials and TLS settings to the provider block.
3. Remove the old resource from state without destroying the object, with a
   [`removed` block](https://developer.hashicorp.com/terraform/language/block/removed) that sets `destroy = false`.
4. [Import](../guides/import.md) the object into the new resource.
5. Run `terraform plan`. It should show no difference in `body`.
