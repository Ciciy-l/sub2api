#!/usr/bin/env bash
set -euo pipefail

repo_root="$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)"

# The verifier intentionally reads host /proc. Run the process-tree fixture in
# Linux so the fake Docker API and /proc refer to the same PID namespace.
docker run --rm --name sub2api-worker-verify-test \
    -v "$repo_root:/repo:ro" ubuntu:24.04 bash -euc '
set -euo pipefail
mkdir -p /tmp/fake-bin
cp /bin/sleep /tmp/sub2api
cp /bin/sleep /tmp/sub2api-bad
printf x >> /tmp/sub2api-bad
cat >/tmp/supervisor <<"SUPERVISOR"
#!/bin/sh
while :; do
    /tmp/sub2api 300 &
    wait "$!"
done
SUPERVISOR
chmod +x /tmp/supervisor
/tmp/supervisor &
supervisor_pid=$!
export SUPERVISOR_PID="$supervisor_pid"
cat >/tmp/fake-bin/docker <<"DOCKER"
#!/bin/sh
set -eu
case "$1" in
  inspect)
    case "$*" in
      *State.Status*) echo running ;;
      *) printf "%s\\n" "$SUPERVISOR_PID" ;;
    esac
    ;;
  top)
    printf "PID PPID COMMAND\\n"
    ps -eo pid=,ppid=,comm=
    ;;
  *) echo "unexpected fake docker call: $*" >&2; exit 2 ;;
esac
DOCKER
chmod +x /tmp/fake-bin/docker
export PATH="/tmp/fake-bin:$PATH"
sha_good=$(sha256sum /tmp/sub2api | awk "{print \$1}")
sha_bad=$(sha256sum /tmp/sub2api-bad | awk "{print \$1}")

bash /repo/deploy/verify-worker-process.sh --container fixture --expected-worker-sha "$sha_good" --wait-seconds 3 --samples 2 --interval-seconds 1
if bash /repo/deploy/verify-worker-process.sh --container fixture --expected-worker-sha 0000000000000000000000000000000000000000000000000000000000000000 --wait-seconds 1 --samples 1 --interval-seconds 0 >/tmp/wrong.out 2>&1; then
  echo "wrong hash unexpectedly passed" >&2
  exit 1
fi
grep -q "worker_pid=" /tmp/wrong.out

# Replace the executable and restart the worker; the supervisor PID remains.
cp /tmp/sub2api-bad /tmp/sub2api
worker_pid=$(while read -r pid ppid comm; do [ "$ppid" = "$supervisor_pid" ] && [ "$comm" = sub2api ] && { echo "$pid"; break; }; done < <(ps -eo pid=,ppid=,comm=))
kill "$worker_pid"
sleep 1
bash /repo/deploy/verify-worker-process.sh --container fixture --expected-worker-sha "$sha_bad" --wait-seconds 5 --samples 2 --interval-seconds 1

# Roll back to the original executable and verify the replacement again.
cp /bin/sleep /tmp/sub2api
worker_pid=$(while read -r pid ppid comm; do [ "$ppid" = "$supervisor_pid" ] && [ "$comm" = sub2api ] && { echo "$pid"; break; }; done < <(ps -eo pid=,ppid=,comm=))
kill "$worker_pid"
sleep 1
bash /repo/deploy/verify-worker-process.sh --container fixture --expected-worker-sha "$sha_good" --wait-seconds 5 --samples 2 --interval-seconds 1
kill "$supervisor_pid" 2>/dev/null || true
wait "$supervisor_pid" 2>/dev/null || true
echo "verify-worker-process isolation tests passed"
'
