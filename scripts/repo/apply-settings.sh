#!/usr/bin/env bash
# Applies repository settings, security features, rulesets, labels and the signing environment.
# Run it again after changing anything here or in .github/rulesets/. Failures are listed at the
# end and make the script fail.
#
# Usage: REPO=SECOTRON/terraform-provider-httpclient scripts/repo/apply-settings.sh
#        DRY_RUN=1 prints every call that would change something, and contacts nothing.
set -euo pipefail
cd "$(dirname "$0")/../.."
REPO="${REPO:?set REPO=owner/name}"
DRY_RUN="${DRY_RUN:-0}"
SIGNING=release-signing # main only; holds the GPG key
failures=()
ok() { printf '  ✓ %s\n' "$1"; }
fail() { printf '  ✗ %s\n' "$1" >&2; failures+=("$1"); }
# change <description> <command...>: run and report, or only print.
change() {
  local description=$1; shift
  if [ "$DRY_RUN" = 1 ]; then printf '  would: %s\n         %s\n' "$description" "$*"
  elif "$@"; then ok "$description"
  else fail "$description"; fi
}
# ask <fallback> <gh arguments...>: read something, or return the fallback in a dry run.
ask() { local fallback=$1; shift; if [ "$DRY_RUN" = 1 ]; then printf '%s\n' "$fallback"; else gh "$@"; fi; }

echo "==> repository"
change "issues, discussions, squash and rebase only, delete merged branches" \
  gh api -X PATCH "repos/$REPO" --silent \
  -F has_issues=true -F has_discussions=true -F has_projects=false -F has_wiki=false \
  -F allow_squash_merge=true -F allow_rebase_merge=true -F allow_merge_commit=false \
  -F allow_auto_merge=false -F delete_branch_on_merge=true -F allow_update_branch=true \
  -f squash_merge_commit_title=PR_TITLE -f squash_merge_commit_message=PR_BODY \
  -f description="Generic CRUD provider for Terraform and OpenTofu: manage objects behind any HTTP API" \
  -f homepage="https://docs.secotron.eu/httpclient/"
change "topics" gh api -X PUT "repos/$REPO/topics" --silent \
  -f 'names[]=terraform' -f 'names[]=opentofu' -f 'names[]=terraform-provider' -f 'names[]=http' \
  -f 'names[]=rest-api' -f 'names[]=crud'

echo "==> security"
if [ "$(ask true api "repos/$REPO" --jq '.visibility == "public"')" = true ]; then
  change "secret scanning" gh api -X PATCH "repos/$REPO" --silent \
    -f 'security_and_analysis[secret_scanning][status]=enabled'
  change "secret scanning push protection" gh api -X PATCH "repos/$REPO" --silent \
    -f 'security_and_analysis[secret_scanning_push_protection][status]=enabled'
  change "private vulnerability reporting" gh api -X PUT "repos/$REPO/private-vulnerability-reporting" --silent
else
  fail "the repository is private: secret scanning and private reporting need it public"
fi
change "Dependabot alerts" gh api -X PUT "repos/$REPO/vulnerability-alerts" --silent
change "Dependabot security updates" gh api -X PUT "repos/$REPO/automated-security-fixes" --silent
change "immutable releases" gh api -X PUT "repos/$REPO/immutable-releases" --silent
# release-please needs to open pull requests. main requires no approvals, so this bypasses nothing.
change "workflow tokens are read-only and may open pull requests" \
  gh api -X PUT "repos/$REPO/actions/permissions/workflow" --silent \
  -f default_workflow_permissions=read -F can_approve_pull_request_reviews=true
change "actions must be pinned to a commit" gh api -X PUT "repos/$REPO/actions/permissions" --silent \
  -F enabled=true -f allowed_actions=all -F sha_pinning_required=true
change "workflows of outside contributors need approval" \
  gh api -X PUT "repos/$REPO/actions/permissions/fork-pr-contributor-approval" --silent \
  -f approval_policy=all_external_contributors

echo "==> rulesets"
existing=$(ask '' api "repos/$REPO/rulesets" --jq '.[] | "\(.id)\t\(.name)"')
for file in .github/rulesets/*.json; do
  name=$(jq -r .name "$file")
  id=$(awk -F'\t' -v n="$name" '$2 == n { print $1 }' <<< "$existing")
  if [ -n "$id" ]; then
    change "ruleset '$name' updated" gh api -X PUT "repos/$REPO/rulesets/$id" --input "$file" --silent
  else
    change "ruleset '$name' created" gh api -X POST "repos/$REPO/rulesets" --input "$file" --silent
  fi
done

echo "==> labels"
label() { change "label $1" gh label create "$1" --repo "$REPO" --color "$2" --description "$3" --force; }
label triage fbca04 "Not looked at yet"
label dependencies 0366d6 "Dependency updates"
label go 00add8 "Go code"
label github-actions 000000 "Workflows"
label "autorelease: pending" fbca04 "release-please: release PR not yet released"
label "autorelease: tagged" 0e8a16 "release-please: released"

echo "==> environment $SIGNING, main only"
change "environment $SIGNING" gh api -X PUT "repos/$REPO/environments/$SIGNING" --silent \
  -F 'deployment_branch_policy[protected_branches]=false' -F 'deployment_branch_policy[custom_branch_policies]=true' \
  -F can_admins_bypass=false
policies=$(ask '' api "repos/$REPO/environments/$SIGNING/deployment-branch-policies" --jq '.branch_policies[] | "\(.id)\t\(.name)"')
grep -q $'\tmain$' <<< "$policies" ||
  change "environment $SIGNING: allow main" \
    gh api -X POST "repos/$REPO/environments/$SIGNING/deployment-branch-policies" --silent -f name=main -f type=branch
while IFS=$'\t' read -r id name; do
  if [ -n "$id" ] && [ "$name" != main ]; then
    change "environment $SIGNING: remove $name" \
      gh api -X DELETE "repos/$REPO/environments/$SIGNING/deployment-branch-policies/$id" --silent
  fi
done <<< "$policies"
secrets=$(ask '' secret list --repo "$REPO" --env "$SIGNING" --json name --jq '.[].name')
for secret in GPG_PRIVATE_KEY GPG_PASSPHRASE; do
  grep -qx "$secret" <<< "$secrets" ||
    echo "  ! set it yourself: gh secret set $secret --repo $REPO --env $SIGNING"
done
grep -qx GPG_FINGERPRINT <<< "$(ask '' variable list --repo "$REPO" --json name --jq '.[].name')" ||
  echo "  ! set it yourself: gh variable set GPG_FINGERPRINT --repo $REPO (the SECOTRON release key; the release stops if the key differs)"
grep -qx RELEASE_TOKEN <<< "$(ask '' secret list --repo "$REPO" --json name --jq '.[].name')" ||
  echo "  ! set it yourself: gh secret set RELEASE_TOKEN --repo $REPO (without it, release pull requests get no checks; see CONTRIBUTING.md)"

echo
if [ "${#failures[@]}" -gt 0 ]; then
  printf 'FAILED (%s):\n' "${#failures[@]}" >&2
  printf '  - %s\n' "${failures[@]}" >&2
  exit 1
fi
if [ "$DRY_RUN" = 1 ]; then echo "dry run: nothing was changed"; else echo "all settings applied"; fi
