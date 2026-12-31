const assert=require('node:assert/strict')
const {password}=require('/fixture.json')
const url='http://app:8080'
async function request(path,auth,method='GET',body,status=200){const r=await fetch(url+path,{method,headers:{'content-type':'application/json',...(auth?{authorization:'Bearer '+auth}:{})},body:body?JSON.stringify(body):undefined,signal:AbortSignal.timeout(20000)});const result=await r.json();if(r.status!==status){console.log(path,r.status,result.message||result.error);throw Error('expected '+status)}return result.data??result}
async function login(email){return (await request('/api/v1/auth/login','','POST',{email:email+'@example.invalid',password})).access_token}
const ctrl='/api/v1/admin/settings/leyia/smart-keys',key='/api/v1/keys/1/smart',infer='/v1/chat/completions'
async function main(){
 const user=await login('fixture'),admin=await login('full')
 await request(ctrl,admin,'GET',null,423)
 await request(key,admin,'GET',null,404)
 const initial=await request(key,user);let p={...initial.policy,primary:32,groups:[31,32,33,34],enabled:true,allow_higher:true,strategy:'cost',max_rate:1}
 assert.equal(initial.policy.sticky_minutes,15)
 await request(key,user,'PUT',{policy:{...p,groups:[32,35]}},400)
 for (const sticky_minutes of [0,-5,7,30,10.5,'10']) {
   await request(key,user,'PUT',{policy:{...p,sticky_minutes}},400)
 }
 async function save(change){const result=await request(key+'/v2',user,'PUT',{expected_group:32,policy:{...p,...change}});p=result.policy;return p}
 const create = {name:'Atomic smart',group_id:32,smart_policy:{...p,revision:0,groups:[31,32],sticky_minutes:5}}
 await request('/api/v1/keys',user,'POST',{...create,smart_policy:{...create.smart_policy,groups:[32,35]}},400)
 await request('/api/v1/keys',user,'POST',{...create,smart_policy:{...create.smart_policy,sticky_minutes:9}},400)
 const retryBody={...create,name:'Lost receipt',smart_request_id:'03b552d7-7326-4964-9192-5d148e182f2b'}
 const lost=await request('/api/v1/keys',user,'POST',retryBody)
 const retry=await request('/api/v1/keys',user,'POST',retryBody)
 assert.equal(lost.id,retry.id,'retry committed a duplicate smart key')
 assert.ok(!('key' in retry))
 const createPath='/api/v1/keys/smart/create'
 const op=require('node:crypto').randomUUID()
 const concurrent={...retryBody,smart_request_id:op}
 const ids=await Promise.all(Array.from({length:5},()=>request(createPath,user,'POST',concurrent)))
 assert.ok(ids.every(x=>x.id===ids[0].id && !('key' in x)))
 assert.notEqual(ids[0].id,lost.id)
 await request(createPath,user,'POST',{...concurrent,name:'Different payload'},409)
 const legacyLookup='/api/v1/keys/smart/receipt?operation='+op
 // Older drafts accepted any 200 response as proof of the current content.
 await request(legacyLookup,user,'GET',null,409)
 await request(legacyLookup+'&intent=verify',user,'GET',null,409)
 const receipt=legacyLookup+'&intent=lookup'
 assert.equal((await request(receipt,user)).id,ids[0].id)
 await request(receipt,admin,'GET',null,404)
 // A GET is informational. A lost response must be verified with the exact
 // typed creation snapshot, including limits, access controls and custom key.
 const verify='/api/v1/keys/smart/receipt'
 const proof=await request(verify,user,'POST',concurrent)
 assert.equal(proof.verified,true);assert.equal(proof.id,ids[0].id)
 assert.deepEqual(Object.keys(proof).sort(),['contract','id','verified'])
 assert.equal((await request(receipt,user)).verified,false)
 await request(verify,admin,'POST',concurrent,404)
 for(const change of [{name:'changed'},{quota:1},{expires_in_days:1},{rate_limit_5h:1},{rate_limit_1d:2},{rate_limit_7d:3},
   {ip_whitelist:['192.0.2.1']},{ip_blacklist:['192.0.2.2']},{custom_key:'synthetic-field-for-comparison'},
   {group_id:31},{smart_policy:{...concurrent.smart_policy,sticky_minutes:15}},{smart_policy:{...concurrent.smart_policy,allow_higher:false}}]) {
   await request(verify,user,'POST',{...concurrent,...change},409)
 }
 console.log('full receipt comparison, owner and limit mismatch OK')
 console.log('lost reply, same name independent, five concurrent, changed request and receipt owner OK')
 const created=await request('/api/v1/keys',user,'POST',create)
 const detail=await request('/api/v1/keys/'+created.id+'/smart',user)
 assert.equal(detail.policy.enabled,true);assert.equal(detail.policy.revision,1)
 assert.equal(detail.policy.sticky_minutes,5)
 assert.deepEqual(detail.policy.groups,[31,32]);assert.equal(created.group_id,32)
 await request('/api/v1/keys/'+created.id,user,'PUT',{group_id:31},409)
 // Exercise old clients that do not send a duration, then check per-key persistence.
 delete p.sticky_minutes
 assert.equal((await save({})).sticky_minutes,15)
 for(const minutes of [5,10,15,10]) {
   assert.equal((await save({sticky_minutes:minutes})).sticky_minutes,minutes)
   assert.equal((await request(key,user)).policy.sticky_minutes,minutes)
 }
 assert.equal((await save({sticky:false})).sticky,false)
 assert.equal((await save({sticky:true})).sticky_minutes,10)
 assert.equal((await request('/api/v1/keys/'+created.id+'/smart',user)).policy.sticky_minutes,5)
 console.log('atomic creation, group lock and per-key session duration OK')
 await request(key,user,'PUT',{policy:{...p,revision:p.revision-1}},409)
 const ask=(tag,credential='key-local-smart',status=200)=>request(infer,credential,'POST',{model:'gpt-4o',messages:[{role:'user',content:'MX111x'+tag+'xO'}]},status)
 const stamp=String(Date.now());await ask(stamp+'1');await ask(stamp+'2','key-local-regular')
 await save({max_rate:0.1});await ask(stamp+'3','key-local-smart',503)
 await save({max_rate:1,allow_higher:false});await ask(stamp+'4','key-local-smart',503)
 await request(key,user,'PUT',{policy:{...p,allow_higher:true}},409)
 const legacy={...p};delete legacy.sticky_minutes
 const unchanged=await request(key,user,'PUT',{policy:legacy});p=unchanged.policy
 assert.equal(p.sticky_minutes,10);assert.equal(p.allow_higher,false)
 await save({groups:[31,32,33],allow_higher:true,strategy:'custom',weights:{cost:100,health:0,speed:0}});await ask(stamp+'5')
 console.log('smart index',await request('/api/v1/keys/smart?id=1&id=2',user))
 for(let i=0;i<50;i++) {
   const {report}=await request(key,user)
   if(report.recent.length===2){
     assert.equal(report.recent[0].group,31)
     assert.equal(report.recent[1].reason,'failover')
     assert.equal(report.savings,.5)
     return
   }
   await new Promise(resolve=>setTimeout(resolve,50))
 }
 throw Error('missing routing decisions')
}
main().catch(e=>{console.error(e.message);process.exitCode=1})
