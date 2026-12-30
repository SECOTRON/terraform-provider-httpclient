# Contributing

Thank you for helping. For a larger change, open an issue first, so that we can agree on the approach.

## Working on the code

You need Go, golangci-lint, Node.js, and Terraform or OpenTofu. No API or account is needed: the acceptance tests run a
real CLI against a test server inside the test process.

| Command | What it does |
| --- | --- |
| `make check` | Formatting, linters and unit tests |
| `make testacc`, `make testacc-tofu` | Acceptance tests with Terraform and OpenTofu |
| `make docs-check` | Rebuilds `docs/` and checks `website/` |
| `make diagrams` | Exports the diagrams in `website/diagrams/` (needs the draw.io desktop application) |
| `make package` | Builds every platform into `out/` (needs GoReleaser) |

| Folder | Content |
| --- | --- |
| `internal/httpx` | HTTP client: authentication, TLS, retries, masking of secrets |
| `internal/expr` | JMESPath and `{captured.name}` |
| `internal/object` | Comparing and merging JSON values |
| `internal/engine` | Create, read, update and delete, without Terraform types |
| `internal/provider` | Schemas, plans and state |
| `internal/fakeapi` | The API that the tests talk to |
| `docs`, `website` | Generated reference; guides for docs.secotron.eu |

Write the test first and see it fail. A change in behaviour needs an acceptance test.

**Do not port code from TerraCurl or other providers.** This provider was written independently. Describing behaviour is
fine; copying source is not.

## Guides and diagrams

The guides in `website/` follow the other products on docs.secotron.eu. Keep a page short: one sentence, a diagram if
there is a flow or a decision, one example, then a table. Attributes are described in the generated reference, not here.

A diagram is one `website/diagrams/<name>.drawio`. Draw only its `dark` page, in the colours listed in
`scripts/diagrams.py`, then run `make diagrams` and show both versions:

```md
![What the diagram says](../diagrams/<name>.light.svg#gh-light-mode-only)
![What the diagram says](../diagrams/<name>.dark.svg#gh-dark-mode-only)
```

## Commits and releases

Every commit follows [Conventional Commits](https://www.conventionalcommits.org/): `type(scope): description`. Scopes may
be nested, as in `feat(provider/object): ...`. Pull requests are rebased or squashed, so each commit must make sense by
itself. [release-please](https://github.com/googleapis/release-please) derives the version from the commits:

| Commit | Before 1.0 | From 1.0 |
| --- | --- | --- |
| `fix`, `perf`, `revert`, `refactor`, `chore` | patch | patch |
| `feat` | minor | minor |
| `!` or `BREAKING CHANGE` | minor | major |
| `docs`, `ci`, `test`, `build` | no release | no release |

A change is breaking when it removes or renames an attribute, makes one required, changes a default, forces a replacement
where there was none, changes the import ID, or raises the minimum Terraform or OpenTofu version.

The release pull request must be opened with the repository secret `RELEASE_TOKEN`: a fine-grained token for this
repository only, with read and write access to contents and pull requests. GitHub runs no checks on pull requests opened
with the built-in token, so without it the required `CI gate` never reports. If the token has expired, close and reopen
the pull request by hand to start the checks.

Releases are signed with the SECOTRON release key. `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE` are secrets of the environment
`release-signing`, which only `main` can use. The repository variable `GPG_FINGERPRINT` holds the fingerprint of the key;
the release stops when the key does not match it.

To release, merge the open release pull request. The workflow builds, signs and attests the files before it publishes
the release. A manual run of the Release workflow builds and signs without publishing.

## Workflow credentials

Release and docs workflows use short-lived tokens of two GitHub Apps owned by SECOTRON. The apps trust the workflow itself
(workload federation, a GitHub public preview), so no private key is stored. Without an app they fall back
to the tokens `RELEASE_TOKEN` and `DOCS_DISPATCH_TOKEN`.

| App           | Installed on                  | Permissions                                     | Set in this repository           |
| ------------- | ----------------------------- | ----------------------------------------------- | -------------------------------- |
| release       | the repositories that release | Contents, Pull requests, Issues: read and write | variable `RELEASE_APP_CLIENT_ID` |
| docs-dispatch | `SECOTRON/docs` only          | Contents: read and write                        | variable `DOCS_APP_CLIENT_ID`    |

Each app has one workload federation policy per repository (app settings, Credentials, Workload federation), with
issuer GitHub Actions and branch `main`:

| App           | Workflow file                         | Events                      | `environment` claim |
| ------------- | ------------------------------------- | --------------------------- | ------------------- |
| release       | `.github/workflows/release.yml`       | `push`                      | `release-app`       |
| docs-dispatch | `.github/workflows/docs-dispatch.yml` | `push`, `workflow_dispatch` | `docs-dispatch`     |

Change the policy together with a workflow file name, branch or environment. A run that matches no policy fails; it
does not fall back to the token. Both environments allow only `main`.

The release signing key (GPG) does expire: the maintainers keep a calendar reminder six months ahead.
