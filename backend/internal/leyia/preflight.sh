#!/bin/sh
# Inspect this extension only. No network, checkout, branch update or merge command.
set -eu
if [ "$#" -ne 4 ]; then
  echo 'Usage: preflight.sh <before-extension> <with-extension> <older-official> <newer-official>' >&2
  exit 2
fi
cd "$(git rev-parse --show-toplevel)"
base=$(git rev-parse --verify --end-of-options "$1^{commit}")
tip=$(git rev-parse --verify --end-of-options "$2^{commit}")
old=$(git rev-parse --verify --end-of-options "$3^{commit}")
new=$(git rev-parse --verify --end-of-options "$4^{commit}")
git merge-base --is-ancestor "$base" "$tip" || { echo 'Invalid extension range'; exit 1; }
git merge-base --is-ancestor "$old" "$new" || { echo 'Official history diverged. Inspect tags.'; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_INDEX_FILE="$tmp/index"
export GIT_AUTHOR_NAME='Leyia local preflight' GIT_AUTHOR_EMAIL='preflight@leyia.invalid'
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"
git diff --no-renames --name-only "$base" "$tip" -- backend > "$tmp/paths"
while IFS= read -r path; do
  case "$path" in
    backend/internal/leyia/*|backend/cmd/server/leyia_usage.go|backend/internal/repository/leyia_usage.go|backend/internal/repository/leyia_fallback_test.go|backend/internal/repository/leyia_postgres_test.go|backend/internal/handler/leyia_usage_test.go|backend/internal/service/leyia_usage_test.go|backend/internal/service/leyia_upstream.go) ;;
    backend/internal/service/gateway_service.go|backend/internal/service/gemini_messages_compat_service.go|backend/internal/repository/http_upstream.go|backend/internal/service/openai_plugin_transport.go|backend/cmd/server/main.go|backend/internal/pkg/httputil/body.go|backend/internal/handler/openai_gateway_handler.go|backend/internal/service/gateway_usage_billing.go|backend/internal/repository/usage_log_repo_insert.go|backend/internal/handler/usage_handler.go|backend/internal/handler/admin/scoped_admin_usage_response.go)
      if ! git diff --quiet "$old" "$new" -- "$path"; then echo "Review upstream changes in $path"; fi ;;
    *) echo "Unexpected backend change: $path" >&2; exit 1 ;;
  esac
done < "$tmp/paths"
git diff --binary --no-renames "$base" "$tip" -- backend > "$tmp/feature.patch"
# A synthetic old fork with just this feature, and an independent replay on new.
git read-tree "$old"
git apply --cached "$tmp/feature.patch"
trial=$(git commit-tree "$(git write-tree)" -p "$old" -m 'Temporary Leyia baseline')
git read-tree "$new"
git apply --cached "$tmp/feature.patch"
expected=$(git write-tree)
if ! git merge-tree --write-tree "$trial" "$new" > "$tmp/merge"; then
  cat "$tmp/merge" >&2; exit 1
fi
merged=$(head -n1 "$tmp/merge")
[ "$expected" = "$merged" ] || { echo 'Merge diverged from clean replay'; exit 1; }
candidate=$(git commit-tree "$merged" -p "$trial" -p "$new" -m 'Temporary candidate, not a release')
if git merge-base --is-ancestor "$trial" "$new"; then echo 'Direct fast-forward: yes'; else echo 'Direct fast-forward: no'; fi
git merge-base --is-ancestor "$trial" "$candidate"
git merge-base --is-ancestor "$new" "$candidate"
echo "Replayed tree = merged tree: $merged"
echo 'Candidate descends from both simulated heads. No references moved.'
