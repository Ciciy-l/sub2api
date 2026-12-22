#!/usr/bin/env bash
set -euo pipefail

# Read-only host-side worker verification. docker top supplies host PIDs and the
# host reads /proc/<host-pid>/exe. This never changes container or app permissions.

NAME="$(basename "$0")"
CONTAINER=""
WORKER_SHA=""
SUPERVISOR_SHA=""
WAIT=10
SAMPLES=2
INTERVAL=1

usage() {
    cat <<EOF
Usage: $NAME --container NAME --expected-worker-sha SHA [options]
  --container NAME              container name or ID
  --expected-worker-sha SHA     expected SHA-256 of every worker executable
  --expected-supervisor-sha SHA optional SHA-256 for PID 1 supervisor
  --wait-seconds N              retry window for worker replacement (default 10)
  --samples N                   matching snapshots required (default 2)
  --interval-seconds N          delay between snapshots (default 1)
EOF
}
fail() { printf '[ERROR] %s\n' "$*" >&2; exit 1; }
sha_ok() { [[ "$1" =~ ^[0-9a-fA-F]{64}$ ]]; }
num_ok() { [[ "$1" =~ ^[0-9]+$ ]]; }

while (($#)); do
    case "$1" in
        --container) (($# >= 2)) || fail "--container needs a value"; CONTAINER="$2"; shift 2;;
        --expected-worker-sha) (($# >= 2)) || fail "--expected-worker-sha needs a value"; WORKER_SHA="$(printf '%s' "$2" | tr '[:upper:]' '[:lower:]')"; shift 2;;
        --expected-supervisor-sha) (($# >= 2)) || fail "--expected-supervisor-sha needs a value"; SUPERVISOR_SHA="$(printf '%s' "$2" | tr '[:upper:]' '[:lower:]')"; shift 2;;
        --wait-seconds) (($# >= 2)) || fail "--wait-seconds needs a value"; WAIT="$2"; shift 2;;
        --samples) (($# >= 2)) || fail "--samples needs a value"; SAMPLES="$2"; shift 2;;
        --interval-seconds) (($# >= 2)) || fail "--interval-seconds needs a value"; INTERVAL="$2"; shift 2;;
        -h|--help) usage; exit 0;;
        *) fail "unknown argument: $1";;
    esac
done

[[ -n "$CONTAINER" ]] || fail "--container is required"
sha_ok "$WORKER_SHA" || fail "worker SHA must be 64 hex characters"
[[ -z "$SUPERVISOR_SHA" ]] || sha_ok "$SUPERVISOR_SHA" || fail "supervisor SHA must be 64 hex characters"
num_ok "$WAIT" && num_ok "$SAMPLES" && num_ok "$INTERVAL" || fail "timing options must be non-negative integers"
(( 10#$SAMPLES >= 1 )) || fail "--samples must be at least 1"
command -v docker >/dev/null 2>&1 || fail "docker is required"
state="$(docker inspect --format '{{.State.Status}}' "$CONTAINER" 2>/dev/null)" || fail "cannot inspect container"
[[ "$state" == running ]] || fail "container is not running (state=$state)"

# Records are role|host-pid|executable|sha256. The container init host PID is
# the supervisor. Workers are direct children of the supervisor and have
# comm=sub2api, so plugin children are not mistaken for workers.
snapshot() {
    local init_pid rows host_pid host_ppid comm role exe sha
    init_pid="$(docker inspect --format '{{.State.Pid}}' "$CONTAINER" 2>/dev/null)" || return 1
    [[ "$init_pid" =~ ^[0-9]+$ && "$init_pid" != 0 ]] || return 1
    rows="$(docker top "$CONTAINER" -eo pid,ppid,comm 2>/dev/null | awk 'NR > 1 && $1 ~ /^[0-9]+$/ {print $1 "|" $2 "|" $3}')" || return 1
    [[ -n "$rows" ]] || return 1
    while IFS='|' read -r host_pid host_ppid comm; do
        [[ -n "$host_pid" ]] || continue
        if [[ "$host_pid" == "$init_pid" ]]; then
            role=supervisor
        else
            [[ "$host_ppid" == "$init_pid" && "$comm" == sub2api ]] || continue
            role=worker
        fi
        [[ -r "/proc/$host_pid/exe" ]] || {
            printf 'ERROR|%s|executable_permission_denied|\n' "$host_pid"
            continue
        }
        exe="$(readlink "/proc/$host_pid/exe" 2>/dev/null || true)"
        [[ -n "$exe" ]] || {
            printf 'ERROR|%s|executable_link_unavailable|\n' "$host_pid"
            continue
        }
        sha="$(sha256sum "/proc/$host_pid/exe" 2>/dev/null | awk 'NR == 1 {print $1}' || true)"
        printf '%s|%s|%s|%s\n' "$role" "$host_pid" "$exe" "$sha"
    done <<< "$rows"
}

deadline=$((SECONDS + 10#$WAIT))
stable=0
reason="no matching worker snapshot"
while :; do
    data="$(snapshot)" || { data=""; reason="docker top or host /proc inspection failed"; }
    sc=0; spid=""; sexe=""; ssha=""; wc=0; wpids=""; wexes=""; wshas=""; err=""
    while IFS='|' read -r role pid exe sha; do
        [[ -n "$role" ]] || continue
        if [[ "$role" == ERROR ]]; then err="pid=$pid reason=$exe"; continue; fi
        sha_ok "$sha" || { err="pid=$pid reason=invalid_sha256"; continue; }
        if [[ "$role" == supervisor ]]; then
            ((sc+=1)); spid="$pid"; sexe="$exe"; ssha="$(printf '%s' "$sha" | tr '[:upper:]' '[:lower:]')"
        elif [[ "$role" == worker ]]; then
            ((wc+=1)); wpids="$wpids$pid "; wexes="$wexes$exe "; wshas="$wshas$sha "
            [[ "$sha" == "$WORKER_SHA" ]] || err="worker_pid=$pid sha=$sha expected=$WORKER_SHA"
        else err="unknown_role=$role"; fi
    done <<< "$data"
    if [[ -n "$err" ]]; then stable=0; reason="$err"
    elif (( sc != 1 )); then stable=0; reason="expected one supervisor, found $sc"
    elif [[ "$spid" != "$(docker inspect --format '{{.State.Pid}}' "$CONTAINER" 2>/dev/null)" ]]; then stable=0; reason="supervisor PID changed during snapshot"
    elif [[ -n "$SUPERVISOR_SHA" && "$ssha" != "$SUPERVISOR_SHA" ]]; then stable=0; reason="supervisor SHA mismatch"
    elif (( wc < 1 )); then stable=0; reason="no direct sub2api worker process found"
    else
        ((stable+=1))
        if (( stable >= 10#$SAMPLES )); then
            printf 'PASS container=%s supervisor_pid=%s supervisor_exe=%s supervisor_sha=%s worker_pids=%s worker_exes=%s worker_shas=%s stable_samples=%s\n' "$CONTAINER" "$spid" "$sexe" "$ssha" "$wpids" "$wexes" "$wshas" "$stable"
            exit 0
        fi
    fi
    (( SECONDS >= deadline )) && break
    sleep "$INTERVAL"
done
printf '[ERROR] worker verification failed: %s\n' "$reason" >&2
printf '[ERROR] container=%s supervisor_pid=%s supervisor_sha=%s worker_pids=%s worker_shas=%s\n' "$CONTAINER" "$spid" "$ssha" "$wpids" "$wshas" >&2
exit 1
