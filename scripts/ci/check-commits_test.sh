#!/usr/bin/env bash
# Tests check-commits.sh.
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/check-commits.sh"
failed=0
expect() { # expect <0|1> <subject>
  local got=0
  "$script" --subject "$2" > /dev/null 2>&1 || got=$?
  [ "$got" -eq "$1" ] || { echo "FAIL: '$2' exited $got, want $1"; failed=1; }
}
for s in 'feat(api/auth): x' 'fix!: x' 'fix(deps)!: x' 'ci(deps): Bump x' 'chore: release 0.1.0'; do expect 0 "$s"; done
for s in 'Update stuff' 'feat:x' 'feature(x): y' 'feat(): x' 'feat: ' ''; do expect 1 "$s"; done

repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
git init -q
commit() { git -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -q --allow-empty -m "$1"; }
commit 'before the range'
base=$(git rev-parse HEAD)
commit 'feat: good'
"$script" "$base" HEAD > /dev/null || { echo 'FAIL: a good range was rejected'; failed=1; }
commit 'bad one'
commit 'fix: good again'
if out=$("$script" "$base" HEAD 2>&1); then echo 'FAIL: a bad range was accepted'; failed=1; fi
grep -q 'bad one' <<< "$out" || { echo "FAIL: the bad subject is not named: $out"; failed=1; }
if "$script" nonsense HEAD > /dev/null 2>&1; then echo 'FAIL: an unknown base was accepted'; failed=1; fi
[ "$failed" -eq 0 ] && echo 'ok check-commits'
exit "$failed"
