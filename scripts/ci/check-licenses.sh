#!/usr/bin/env bash
# Fails when a dependency that ships in the provider has a licence outside the allow-list.
set -euo pipefail

# go-jmespath is Apache-2.0, but its LICENSE holds only the notice, which the tool cannot
# classify. Verify that text here, so a change of licence is still noticed.
go mod download github.com/jmespath/go-jmespath # without it, a clean machine has no directory to list
jmespath=$(go list -m -f '{{.Dir}}' github.com/jmespath/go-jmespath)
grep -q 'Licensed under the Apache License, Version 2.0' "$jmespath/LICENSE"

go run github.com/google/go-licenses/v2@v2.0.1 check . \
  --ignore github.com/SECOTRON/terraform-provider-httpclient \
  --ignore github.com/jmespath/go-jmespath \
  --allowed_licenses=MPL-2.0,Apache-2.0,MIT,BSD-2-Clause,BSD-3-Clause,ISC
echo 'all licences are allowed'
