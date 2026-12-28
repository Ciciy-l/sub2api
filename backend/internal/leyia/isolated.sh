#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
d=$(mktemp -d)
net="leyia-v5-$$-$(date +%s)"
# Generated fixtures and output live outside the checkout. No published ports.
trap 'rm -r "$d"' EXIT
arch=$(docker version --format '{{.Server.Arch}}')
export CGO_ENABLED=0 GOOS=linux GOARCH=$arch
root=$PWD
go build -o "$d/app" ./cmd/server
go test -tags unit -c -o "$d/store" ./internal/leyia
go test -tags unit -c -o "$d/repo" ./internal/repository
docker network create --internal "$net" >/dev/null
cleanup(){
 docker rm -fv "$net-pg" "$net-cache" "$net-mock" "$net-app" >/dev/null 2>&1 || :
 docker network rm "$net" >/dev/null || :
 rm -r "$d"
}
trap cleanup EXIT
docker run -d --network "$net" --name "$net-pg" --network-alias leyia-pilot-pg -e POSTGRES_HOST_AUTH_METHOD=trust --tmpfs /var/lib/postgresql/data postgres:16-alpine >/dev/null
for i in {1..60}; do if docker exec "$net-pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null;then break;fi;sleep .5;done
for database in leyia_test leyia_review leyia_adapter leyia_ack leyia_controls;do docker exec "$net-pg" createdb -U postgres "$database";done
check(){ docker run --rm --network "$net" -v "$d/$1:/test:ro" -e LEYIA_DISPOSABLE_TEST=1 alpine:3.21 /test -test.timeout 90s -test.run "$2" -test.v; }
check store '^(TestMetricsPostgres|TestRetentionPressure)$'
check repo '^(TestLeyiaAdapterPostgres|TestReviewDroppedAck|TestLeyiaControls)$'
cp internal/leyia/testdata/* "$d/"
cd "$d"
export MASKS='111 001 010 011 101 110 100 000'
python3 -I seed.py >seed.sql
docker exec "$net-pg" createdb -U postgres bench
docker run --rm -d --name "$net-cache" --network "$net" --network-alias cache redis:7-alpine >/dev/null
docker run --rm -d --name "$net-mock" --network "$net" --network-alias mock -v "$d/cases.json:/cases.json:ro" -v "$d/upstream.cjs:/server.cjs:ro" node:24-alpine node /server.cjs >/dev/null
sql(){ docker exec -i "$net-pg" psql -XAtq -v ON_ERROR_STOP=1 -U postgres bench "$@"; }
launch(){
 local flags=(-e LEYIA_DISPOSABLE_TEST=1)
 if [[ $1 != default ]]; then
   flags=(-e LEYIA_REQUEST_METRICS="$1" -e LEYIA_UPSTREAM_ATTEMPTS="$2" -e LEYIA_UPSTREAM_BYTES="$3")
 fi
 docker run -d --rm --name "$net-app" --network "$net" --network-alias app -v "$d/app:/app/sub2api:ro" -v "$root/resources:/app/resources:ro" -w /app -e AUTO_SETUP=true \
   "${flags[@]}" \
   -e DATABASE_HOST=leyia-pilot-pg -e DATABASE_USER=postgres -e DATABASE_DBNAME=bench -e REDIS_HOST=cache \
   -e SECURITY_URL_ALLOWLIST_ALLOW_INSECURE_HTTP=true -e SECURITY_URL_ALLOWLIST_ALLOW_PRIVATE_HOSTS=true -e SECURITY_URL_ALLOWLIST_ENABLED=false \
   alpine:3.21 ./sub2api >/dev/null
 for i in {1..45}; do if docker exec "$net-app" wget -qO- http://127.0.0.1:8080/health >/dev/null 2>&1; then return;fi;sleep 1;done;return 1
}
launch default
docker stop -t 10 "$net-app" >/dev/null
sql <seed.sql
python3 -I access.py init | sql
probe(){
 python3 -I access.py "$1" "$known" "$size" "$old" | docker exec -i "$net-mock" node /access.cjs
}
docker cp access.cjs "$net-mock:/access.cjs"
old=0
for combo in $MASKS;do
 if [[ $combo == 111 ]]; then launch default; else launch "${combo:0:1}" "${combo:1:1}" "${combo:2:1}" >/dev/null; fi
 base=$(sql -c 'select coalesce(max(id),0) from usage_logs'); bal=$(sql -c 'select balance from users where id=1')
 docker exec -i "$net-mock" node - "$combo" 8 <matrix.cjs >"$combo.requests"
 # Wait for asynchronous usage and extension writes, then drain the process
 # before comparing both modes. Only the temporary app is stopped.
 for i in {1..60}; do
   rows=$(sql -c "SELECT count(*) FROM usage_logs WHERE id>$base")
   if [[ $rows == 90 ]]; then break; fi
   sleep .2
 done
 if [[ $combo == 100 || $combo == 111 ]]; then
   for i in {1..60}; do
     known=$(sql -c "select max(usage_log_id) from leyia.request_metrics where usage_log_id>$base")
     if [[ -n $known ]]; then break; fi
     sleep .1
   done
   size=$(sql -c "select request_body_bytes from leyia.request_metrics where usage_log_id=$known")
   probe "$combo"
 elif [[ $combo == 000 ]]; then
   old=$(sql -c 'select max(id) from usage_logs')
   probe 000
 fi
 docker stop -t 10 "$net-app" >/dev/null
 docker logs "$net-mock" >upstream.log
 sql -c "select id,request_id,inbound_endpoint,upstream_endpoint,account_id,actual_cost,api_key_id,model,upstream_model,stream from usage_logs where id>$base order by id" >"$combo.usage"
 sql -c "select '$combo', count(*),sum(actual_cost), $bal-(select balance from users where id=1) from usage_logs where id>$base" |tee "$combo.bill"
 sql -c "select usage_log_id,user_id,request_body_bytes,created_at,upstream_attempts,upstream_request_body_bytes from leyia.request_metrics where usage_log_id>$base order by usage_log_id" >"$combo.metrics"
 wc -l "$combo.requests" "$combo.usage" "$combo.metrics"
 python3 -I verify.py "$combo"
done
# With collection restored, historical samples return but unmeasured rows stay empty.
launch 1 1 1
probe 111
