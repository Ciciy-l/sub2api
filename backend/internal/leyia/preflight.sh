#!/usr/bin/env bash
# Offline check. Only temporary indexes and objects; no worktree/ref changes.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
base=6f0c5cd89e47ae5021455befc3eb77f64b51511f
up=998890b2d8841464191cea06a297b27d39adb2f6
tip=$(git rev-parse HEAD)
git merge-base --is-ancestor "$base" "$tip"
git diff --quiet HEAD || { echo 'Commit tracked changes before checking'; exit 1; }
d=$(mktemp -d); trap 'rm -r "$d"' EXIT
export GIT_INDEX_FILE="$d/index" GIT_ALTERNATE_OBJECT_DIRECTORIES="$(git rev-parse --path-format=absolute --git-path objects)" GIT_OBJECT_DIRECTORY="$d/objects"
mkdir "$GIT_OBJECT_DIRECTORY"
export GIT_AUTHOR_NAME=Preflight GIT_AUTHOR_EMAIL=check@example.invalid GIT_COMMITTER_NAME=Preflight GIT_COMMITTER_EMAIL=check@example.invalid
# Reviewed UI is a separate layer. Bind its allowlist to the exact merge source.
ui=3922d957df9c7332866c62924f8c757707fddbe9
git merge-base --is-ancestor "$ui" "$tip"
git diff --name-only "$base" "$ui" -- frontend > "$d/ui"
test "$(wc -l < "$d/ui")" -eq 16
git diff --name-only "$base" "$tip" > "$d/paths"
product=()
while IFS= read -r path; do
 case "$path" in
 .github/workflows/backend-ci.yml|backend/cmd/server/VERSION|deploy/compose.leyia.yml|docs/leyia-4.md)
   echo "Review release metadata separately: $path"; continue ;;
 backend/internal/leyia/*|backend/internal/*/leyia_*.go|backend/cmd/server/leyia_usage.go) ;;
 backend/internal/server/routes/user.go|frontend/src/components/admin/settings/OfficialStatusSettings.vue|frontend/src/components/user/monitor/OfficialStatus.vue) ;;
 frontend/src/views/user/ChannelStatusV2View.vue|frontend/src/components/user/monitor/StatusRows.vue|frontend/src/features/channel-monitor-v2/latencySpark.ts|frontend/src/features/channel-monitor-v2/__tests__/latencySpark.spec.ts|frontend/src/features/channel-monitor-v2/__tests__/traffic.spec.ts|frontend/src/features/channel-monitor-v2/__tests__/designSystem.structure.spec.ts|frontend/src/i18n/locales/??/channelMonitorV2.ts) ;;
 backend/internal/server/routes/admin.go|backend/internal/server/routes/leyia_settings.go|backend/internal/server/routes/leyia_settings_test.go) ;;
 frontend/src/views/admin/SettingsView.vue|frontend/src/components/admin/settings/LeyiaSettings.vue|frontend/src/components/admin/settings/__tests__/LeyiaSettings.spec.ts|frontend/src/i18n/locales/??/admin/settings.ts) ;;
 backend/cmd/server/main.go|frontend/src/components/admin/usage/__tests__/UsageTable.spec.ts|frontend/src/components/admin/usage/UsageTable.vue|frontend/src/views/admin/UsageView.vue|frontend/src/types/index.ts) ;;
 backend/internal/handler/admin/scoped_admin_usage_response.go|backend/internal/handler/usage_handler.go|backend/internal/handler/openai_gateway_handler.go|backend/internal/pkg/httputil/body.go|backend/internal/repository/http_upstream.go|backend/internal/repository/usage_log_repo_insert.go|backend/internal/service/gateway_service.go|backend/internal/service/gateway_usage_billing.go|backend/internal/service/gemini_messages_compat_service.go|backend/internal/service/openai_plugin_transport.go|backend/internal/service/openai_ws_forwarder_v2.go|frontend/src/i18n/locales/??/dashboard.ts) ;;
 *) grep -Fxq "$path" "$d/ui" || { echo "Unexpected file $path"; exit 1; };; esac
 product+=("$path")
done < "$d/paths"
# Include only prerequisites on these exact paths, never the entire fork.
git diff --binary "$up" "$base" -- "${product[@]}" > "$d/labels"
git diff --binary "$base" "$tip" -- "${product[@]}" > "$d/patch"
trial_apply(){
 git read-tree "$1" || return 2
 git apply --cached "$d/labels" || return 2
 if ! git apply --cached --check "$d/patch";then return 2;fi
 git apply --cached "$d/patch" || return 2
 git write-tree
}
trial=$(trial_apply "$up")
for path in "${product[@]}"; do
 git diff --quiet "$trial" "$tip" -- "$path" || { echo "Base mismatch $path"; exit 1; }
done
synthetic(){
 git read-tree "$up"
 blob=$(printf '%s\n' 'Synthetic forward check' |git hash-object -w --stdin)
 git update-index --add --cacheinfo "100644,$blob,$1"
 git commit-tree "$(git write-tree)" -p "$up" -m 'Synthetic forward check only'
}
if [[ $# == 1 && $1 == --self-test ]];then
 target=$(synthetic synthetic-forward.txt)
 expected=$(trial_apply "$target")
 git read-tree "$trial"
 git update-index --add --cacheinfo "100644,$(git rev-parse "$target:synthetic-forward.txt"),synthetic-forward.txt"
 test "$(git write-tree)" = "$expected"
 bad=$(synthetic backend/internal/pkg/httputil/body.go)
 if trial_apply "$bad" 2>"$d/error";then echo 'Missed conflict';exit 1;fi
 grep -q 'body.go' "$d/error"
 echo 'Synthetic forward tree matched; deliberate body.go conflict rejected';exit 0
fi
[[ $# == 1 && $1 =~ ^[0-9a-f]{40}$ && $1 != "$up" ]] || { echo 'Pass a verified newer official commit SHA or --self-test';exit 2; }
test "$(git cat-file -t "$1")" = commit
git merge-base --is-ancestor "$up" "$1"
git diff --name-only "$up" "$1" > "$d/changed"
echo 'Manually review overlapping paths, migrations and workflows:'
grep -Fx -f "$d/paths" "$d/changed" || :
grep -E '^(backend/(migrations/|ent/|go\.(mod|sum))|[.]github/workflows/|frontend/(package.json|pnpm-lock.yaml))' "$d/changed" || :
trial_apply "$1"
