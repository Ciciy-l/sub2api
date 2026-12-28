#!/usr/bin/env bash
# Offline check. Only temporary indexes and objects; no worktree/ref changes.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
up=efc24fdc0bc22376cb0c5652960c4637269155b9
tip=$(git rev-parse HEAD)
git merge-base --is-ancestor "$up" "$tip"
git diff --quiet HEAD || { echo 'Commit tracked changes before checking'; exit 1; }
d=$(mktemp -d); trap 'rm -r "$d"' EXIT
export GIT_INDEX_FILE="$d/index" GIT_ALTERNATE_OBJECT_DIRECTORIES="$(git rev-parse --path-format=absolute --git-path objects)" GIT_OBJECT_DIRECTORY="$d/objects"
mkdir "$GIT_OBJECT_DIRECTORY"
export GIT_AUTHOR_NAME=Preflight GIT_AUTHOR_EMAIL=check@example.invalid GIT_COMMITTER_NAME=Preflight GIT_COMMITTER_EMAIL=check@example.invalid
# Replay the complete shipped delta, including CI, UI and installer changes.
# The release version is intentionally reviewed separately on every upgrade.
git diff --name-only "$up" "$tip" > "$d/paths"
# Only descriptive metadata is reviewed outside the patch. Executable
# workflows, packaging logic, the asset matrix and source remain blocking.
paths=(. ':(exclude)backend/cmd/server/VERSION' ':(exclude)FORK_OPERATIONS.md' ':(exclude).github/release-tools/README.md')
git diff --binary "$up" "$tip" -- "${paths[@]}" > "$d/patch"
echo 'Review VERSION, FORK_OPERATIONS.md and release-tools/README.md separately'
trial_apply(){
 git read-tree "$1" || return 2
 if ! git apply --cached --check "$d/patch";then return 2;fi
 git apply --cached "$d/patch" || return 2
 git write-tree
}
trial=$(trial_apply "$up")
git diff --quiet "$trial" "$tip" -- "${paths[@]}" || { echo 'Base mismatch';exit 1; }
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
 for meta in backend/cmd/server/VERSION FORK_OPERATIONS.md .github/release-tools/README.md; do
   trial_apply "$(synthetic "$meta")" >/dev/null
 done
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
