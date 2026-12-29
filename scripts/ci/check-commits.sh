#!/usr/bin/env bash
# Checks that commit subjects follow Conventional Commits, because release-please derives
# versions and the changelog from them. Rebase merges keep every commit of a pull request.
#
# Usage: check-commits.sh <base> <head>
#        check-commits.sh --subject <text>
set -euo pipefail
pattern='^(feat|fix|perf|revert|docs|refactor|chore|ci|test|build)(\([^()]+\))?!?: [^ ].*$'

if [ "${1:-}" = --subject ]; then
  subjects=${2-}
else
  subjects=$(git log --no-merges --format=%s "${1:?base commit}..${2:?head commit}")
  [ -n "$subjects" ] || { echo 'no commits to check'; exit 0; }
fi
failed=0
while IFS= read -r subject; do
  if ! [[ $subject =~ $pattern ]]; then
    printf 'not a Conventional Commit: %s\n' "$subject" >&2
    failed=1
  fi
done <<< "$subjects"
[ "$failed" -eq 0 ] || echo 'Write "type(scope): description". See CONTRIBUTING.md.' >&2
exit "$failed"
