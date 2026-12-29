---
title: "HTTP Client provider"
description: "A generic CRUD provider for Terraform and OpenTofu: manage objects behind any HTTP API that has no provider of its own."
---

**httpclient** is a generic CRUD provider for Terraform and OpenTofu. You describe the requests that create, read,
update and delete an object, and Terraform manages it like any other resource: with a readable plan, updates in
place, drift detection and import.

**Start here:** [install](get-started/install.md) the provider, then follow the
[quick start](get-started/quickstart.md).

## What is in it

| Type | Use it for |
| --- | --- |
| `httpclient_object` resource | An object with a life of its own: a project, a domain registration, a user |
| `httpclient_request` resource | A call to send once, and again when a trigger changes |
| `httpclient_request` data source | Reading a value or a paginated list |
| `httpclient_request` ephemeral resource | A short-lived token that must not be stored |
| `httpclient_request` action | A call without state (Terraform 1.14 and later) |

## Why it differs from a request wrapper

- **Only your fields count.** Drift is worked out per field, on the fields you manage. Timestamps and other values the
  API adds never cause a change.
- **Updates are updates.** A change sends your update request. The object is replaced only where you say so.
- **Success is what the API says.** Many APIs answer 200 with `{"Success": false}`. One expression turns that into an
  error.
- **Reads come back after writes.** Every write is followed by a read, so problems show up in the apply that caused
  them.
- **Secrets stay out.** Credentials belong to the provider and never reach state. Secret fields can be write-only.

Use a dedicated provider when there is one. It knows its API better than any generic provider can.
