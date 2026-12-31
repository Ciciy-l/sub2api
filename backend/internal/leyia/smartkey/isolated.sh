#!/usr/bin/env bash
# Real gateway on a disposable, offline network. No production config or shared DB.
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
d=$(mktemp -d)
n="leyia-smart-$$-$(date +%s)"
cleanup(){
 docker rm -fv "$n-app" "$n-cache" "$n-mock" "$n-pg" >/dev/null 2>&1 || :
 docker network rm "$n" >/dev/null 2>&1 || :
 rm -r "$d"
}
trap cleanup EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=$(docker version --format '{{.Server.Arch}}') go build -o "$d/app" ./cmd/server
cd "$d"
docker network create --internal "$n" >/dev/null
docker run -d --network "$n" --name "$n-pg" --network-alias pg -e POSTGRES_HOST_AUTH_METHOD=trust --tmpfs /var/lib/postgresql/data postgres:16-alpine >/dev/null
docker run -d --network "$n" --name "$n-cache" --network-alias cache redis:7-alpine >/dev/null
docker run -d --network "$n" --name "$n-mock" --network-alias mock -v "$root/internal/leyia/testdata/upstream.cjs:/up.cjs:ro" node:24-alpine node /up.cjs >/dev/null
for i in {1..60};do if docker exec "$n-pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null;then break;fi;sleep .5;done
docker exec "$n-pg" createdb -U postgres lab
sql(){ docker exec -i "$n-pg" psql -XAtq -v ON_ERROR_STOP=1 -U postgres lab "$@"; }
launch(){
 docker run -d --name "$n-app" --network "$n" --network-alias app -v "$d/app:/app/sub2api:ro" -v "$root/resources:/app/resources:ro" -w /app -e AUTO_SETUP=true -e DATABASE_HOST=pg -e DATABASE_USER=postgres -e DATABASE_DBNAME=lab -e REDIS_HOST=cache -e SECURITY_URL_ALLOWLIST_ALLOW_INSECURE_HTTP=true -e SECURITY_URL_ALLOWLIST_ALLOW_PRIVATE_HOSTS=true -e SECURITY_URL_ALLOWLIST_ENABLED=false alpine:3.21 ./sub2api >/dev/null
 for i in {1..45};do if docker exec "$n-app" wget -qO- http://127.0.0.1:8080/health >/dev/null 2>&1;then return;fi;sleep 1;done;exit 1
}
launch
docker stop -t 10 "$n-app" >/dev/null
docker rm "$n-app" >/dev/null
sql < "$root/internal/leyia/smartkey/testdata/seed.sql"
python3 -I "$root/internal/leyia/testdata/access.py" init | sql
docker cp fixture.json "$n-mock:/fixture.json"
sql <<'SQL'
UPDATE accounts SET credentials=jsonb_set(credentials,'{model_mapping,gpt-4o-mini}','"gpt-4o-mini"') WHERE id IN (31,32,33);
SQL
launch
docker exec -i "$n-mock" node - < "$root/internal/leyia/smartkey/testdata/check.cjs"
for i in {1..50};do if [[ $(sql -c 'SELECT count(*) FROM usage_logs') == 3 ]];then break;fi;sleep .1;done
[[ $(sql -c 'SELECT count(*) FROM usage_logs WHERE api_key_id=1 AND group_id=31 AND rate_multiplier=0.3') == 2 ]]
[[ $(sql -c 'SELECT count(*) FROM usage_logs WHERE api_key_id=2 AND group_id=32 AND rate_multiplier=0.6') == 1 ]]
[[ $(sql -c 'SELECT group_id FROM api_keys WHERE id=1') == 32 ]]
[[ $(docker logs "$n-mock" 2>&1 | grep -c 'native_') == 3 ]]
[[ $(sql -c "SELECT count(*) FROM api_keys WHERE name='Atomic smart' AND deleted_at IS NULL") == 1 ]]
[[ $(sql -c 'SELECT sum(actual_cost) FROM usage_logs WHERE api_key_id=1') == $(sql -c 'SELECT sum(actual_cost) FROM usage_logs WHERE api_key_id=2') ]]
echo 'Smart key isolation, billing and pre-send failover passed.'

# Only the disposable lab has these fixtures. Retain the first success
# outside the 30-row page, then force a real selection on a different group.
for phase in start switch; do
 if [[ $phase == switch ]]; then
  sql -c "INSERT INTO leyia.routing_logs(user_id,key_id,group_id,model,strategy,reason,status,effective_rate,request_ref) SELECT 1,1,31,'gpt-4o','cost','cost',200,0.3,'fixture-'||n FROM generate_series(1,31)n"
 fi
 docker exec -i -e PHASE="$phase" "$n-mock" node - < "$root/internal/leyia/smartkey/testdata/session.cjs"
done
for i in {1..50};do if [[ $(sql -c 'SELECT count(*) FROM usage_logs') == 7 ]];then break;fi;sleep .1;done
[[ $(sql -c 'SELECT count(*) FROM usage_logs') == 7 ]]
[[ $(sql -c 'SELECT count(*) FROM usage_billing_dedup') == 7 ]]
[[ $(sql -c "SELECT count(*) FROM leyia.routing_logs WHERE length(session_tag)=64 AND session_tag NOT LIKE '%lab-a%'") == 3 ]]

# All policy groups (31, 32, 33) have accounts supporting the model. Only
# channel pricing denies it. Restart the fixture to load the new catalogue.
docker stop -t 10 "$n-app" >/dev/null
docker rm "$n-app" >/dev/null
sql <<'SQL'
INSERT INTO channels(id,name,restrict_models) VALUES(71,'Model restriction',true);
INSERT INTO channel_groups(channel_id,group_id) VALUES(71,31),(71,32),(71,33);
INSERT INTO channel_model_pricing(channel_id,platform,models,input_price,output_price) VALUES(71,'openai','["gpt-4o"]',0.000001,0.000002);
SQL
launch
docker exec -i "$n-mock" node - <<'JS'
const assert = require('node:assert/strict')
async function check() {
  for (const name of ['smart', 'regular']) {
    for (const route of ['chat/completions', 'responses']) {
      const input = route === 'responses' ? {input:'test'} : {messages:[{role:'user',content:'test'}]}
      const res = await fetch('http://app:8080/v1/'+route, {
        method:'POST', headers:{authorization:'Bearer key-local-'+name,'content-type':'application/json'},
        body:JSON.stringify({model:'gpt-4o-mini', ...input})})
      assert.equal(res.status, 404, name+" "+route+" "+res.status)
      assert.equal(res.headers.has('retry-after'), false)
      const {error} = await res.json()
      assert.equal(error.type, 'model_not_found')
      assert.doesNotMatch(error.message, /smart|group|policy/i)
    }
  }
}
check().catch(err=>{console.error(err.message);process.exitCode=1})
JS
[[ $(docker logs "$n-mock" 2>&1 | grep -c 'native_') == 7 ]]
[[ $(sql -c 'SELECT count(*) FROM usage_logs') == 7 ]]
[[ $(sql -c 'SELECT count(*) FROM usage_billing_dedup') == 7 ]]
echo 'Channel-only denials: ordinary and smart 404 without forwarding or billing.'

# Simulate a binding change by an administrator. This runs only on the fresh lab.
[[ $(sql -c "SELECT count(*) FROM api_keys WHERE name='Lost receipt'") == 2 ]]
sql -c 'UPDATE api_keys SET group_id=33 WHERE id=1'
docker exec -i "$n-mock" node - < "$root/internal/leyia/smartkey/testdata/move.cjs"
[[ $(sql -c 'SELECT group_id FROM api_keys WHERE id=1') == 32 ]]
sql -c 'UPDATE api_keys SET group_id=NULL WHERE id=1'
docker exec -e UNBOUND=1 -i "$n-mock" node - < "$root/internal/leyia/smartkey/testdata/move.cjs"
[[ $(sql -c 'SELECT group_id FROM api_keys WHERE id=1') == 32 ]]
# Hold the credential row (only in this disposable DB) so both requests
# see the original binding before the smart transaction commits first.
sql -c 'BEGIN; SELECT id FROM api_keys WHERE id=1 FOR UPDATE; SELECT pg_sleep(2); COMMIT' >/dev/null & holder=$!
for i in {1..40};do
  [[ $(sql -c "SELECT count(*) FROM pg_stat_activity WHERE wait_event='PgSleep' AND datname='lab'") == 1 ]] && break
  sleep .03
done
docker exec -e RACE=1 -i "$n-mock" node - < "$root/internal/leyia/smartkey/testdata/move.cjs"
wait "$holder"
[[ $(sql -c "SELECT a.group_id=(k.policy->>'primary')::bigint FROM api_keys a JOIN leyia.smart_keys k ON k.key_id=a.id WHERE a.id=1") == t ]]
echo 'Legacy group update cannot overwrite a concurrent smart move.'
sql -c 'ALTER TABLE leyia.smart_keys RENAME TO inaccessible_policies'
docker exec -e MISSING_POLICY=1 -i "$n-mock" node - < "$root/internal/leyia/smartkey/testdata/move.cjs"
sql -c 'ALTER TABLE leyia.inaccessible_policies RENAME TO smart_keys'
echo 'Missing policies: same-group edit accepted, actual move refused.'
# Full policy lookup unavailable: membership remains authoritative.
for fault in join migration; do
docker stop -t 10 "$n-app" >/dev/null
docker rm "$n-app" >/dev/null
if [[ $fault == join ]];then
 sql -c 'ALTER TABLE leyia.smart_key_groups RENAME TO inaccessible'
else
 sql -c 'ALTER TABLE leyia.inaccessible RENAME TO smart_key_groups'
 sql -c "UPDATE leyia.migrations SET checksum='fault-injection' WHERE version=5"
fi
launch
docker exec -i "$n-mock" node - <<'JS'
const assert = require('node:assert/strict')
async function probe(name, status) {
  const r = await fetch('http://app:8080/v1/chat/completions', {
    method: 'POST', headers: {authorization: 'Bearer key-local-' + name, 'content-type':'application/json'},
    body: JSON.stringify({model:'gpt-4o',messages:[{role:'user',content:'MX111x'+Date.now()+'xO'}]})
  })
  assert.equal(r.status, status)
  await r.text()
}
probe('smart',503).then(()=>probe('regular',200)).catch(err=>{console.error(err.message);process.exitCode=1})
JS
echo "Broken $fault: smart blocked, ordinary available."
done
[[ $(docker logs "$n-mock" 2>&1 | grep -c 'native_') == 9 ]]
[[ $(sql -c 'SELECT count(*) FROM leyia.routing_logs WHERE key_id=2') == 0 ]]
