# Security policy

This provider handles credentials and deletes things in other systems, so security reports are taken seriously.

## Supported versions

| Version | Supported |
| --- | --- |
| Latest release | yes, fixes are released as a new version |
| Older releases | no, upgrade to the latest release |

## Reporting a vulnerability

Please **do not open a public issue**. Use GitHub's private reporting
([Report a vulnerability](https://github.com/SECOTRON/terraform-provider-httpclient/security/advisories/new)) or email
[support@secotron.eu](mailto:support@secotron.eu). Include the version, the impact you expect, and a configuration that
shows the problem. Do not include real credentials.

**Response targets**: acknowledgement within 3 business days, an assessment within 10 business days, and a fix or
mitigation plan for confirmed issues as soon as possible. Please allow time for a fix before you disclose the problem. We
credit you in the advisory unless you prefer otherwise.

## What matters most

- A credential or write-only value that ends up in state, a plan, a log, an error message, or at another host.
- A request that changes or deletes another object than the one in the configuration.
- A response that makes the provider do something its configuration does not describe.

What the provider stores by design is listed in
[State and secrets](https://docs.secotron.eu/httpclient/concepts/state-and-secrets/).
