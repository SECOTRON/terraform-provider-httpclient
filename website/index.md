---
title: "HTTP Client provider"
description: "A generic CRUD provider for Terraform and OpenTofu: manage objects behind any HTTP API that has no provider of its own."
---

**httpclient** is a generic CRUD provider for Terraform and OpenTofu. You describe the requests that create, read,
update and delete an object, and Terraform manages it like any other resource.

**Start here:** [install](get-started/install.md) the provider, then follow the
[quick start](get-started/quickstart.md).

![How the provider works: your configuration holds the fields to manage and four requests. On plan and apply, the httpclient provider signs in, retries, waits for jobs, compares your fields and hides secrets. It keeps the managed fields and captured IDs in state, without credentials, and calls any HTTP API over HTTPS to create, read, update and delete the object.](diagrams/architecture.light.svg#gh-light-mode-only)
![How the provider works: your configuration holds the fields to manage and four requests. On plan and apply, the httpclient provider signs in, retries, waits for jobs, compares your fields and hides secrets. It keeps the managed fields and captured IDs in state, without credentials, and calls any HTTP API over HTTPS to create, read, update and delete the object.](diagrams/architecture.dark.svg#gh-dark-mode-only)

## What you can do

| You want to | Use | Guide |
| --- | --- | --- |
| Manage an object: a project, a domain, a user | `httpclient_object` resource | [REST objects](guides/rest-object.md) |
| Manage it through an API that is not REST | `httpclient_object` resource | [APIs that are not REST](guides/rpc-api.md) |
| Wait for a job to finish | `poll` in a request | [Asynchronous operations](guides/async.md) |
| Adopt an object that exists | `import` | [Import](guides/import.md) |
| Fetch a login token without storing it | `httpclient_request` ephemeral resource | [Authentication](guides/authentication.md) |
| Read a value or a paginated list | `httpclient_request` data source | [Registry](https://registry.terraform.io/providers/SECOTRON/httpclient/latest/docs/data-sources/request) |
| Send a call once, or when a trigger changes | `httpclient_request` resource | [Registry](https://registry.terraform.io/providers/SECOTRON/httpclient/latest/docs/resources/request) |
| Send a call without state | `httpclient_request` action | [Registry](https://registry.terraform.io/providers/SECOTRON/httpclient/latest/docs/actions/request) |

If the API has a dedicated provider, use that. It knows the API better than a generic one can.
