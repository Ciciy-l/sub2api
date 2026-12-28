const assert=require('node:assert/strict')
const {password}=require('/fixture.json')
const url='http://app:8080'
async function request(path,auth,method='GET',body,status=200){const r=await fetch(url+path,{method,headers:{'content-type':'application/json',...(auth?{authorization:'Bearer '+auth}:{})},body:body?JSON.stringify(body):undefined,signal:AbortSignal.timeout(20000)});const result=await r.json();if(r.status!==status){console.log(path,r.status,result.message||result.error);throw Error('expected '+status)}return result.data??result}
async function login(email){return (await request('/api/v1/auth/login','','POST',{email:email+'@example.invalid',password})).access_token}
const ctrl='/api/v1/admin/settings/leyia/smart-keys',key='/api/v1/keys/1/smart',infer='/v1/chat/completions'
async function main(){
 const user=await login('fixture'),other=await login('full')
 const read=()=>request(key,user)
 if(process.env.MISSING_POLICY){
   const edit=(body,status=200)=>request('/api/v1/keys/2',user,'PUT',body,status)
   await edit({name:'No group'})
   await edit({name:'Same group',group_id:32})
   await edit({name:'Must not apply',group_id:31},503)
   const after=await request('/api/v1/keys/2',user)
   assert.equal(after.group_id,32);assert.equal(after.name,'Same group')
   return
 }
 if(process.env.RACE){
   const entry=await read()
   const move=request(key+'/v2',user,'PUT',{expected_group:32,policy:{...entry.policy,primary:31}})
   await new Promise(resolve=>setTimeout(resolve,250))
   const stale=request('/api/v1/keys/1',user,'PUT',{group_id:32},409)
   await Promise.all([move,stale]);const after=await read()
   assert.equal(after.base_group_id,31);assert.equal(after.policy.primary,31)
   await request(key+'/v2',user,'PUT',{expected_group:31,policy:{...after.policy,primary:32}})
   return
 }
 if(process.env.UNBOUND){
  const entry=await read()
  assert.equal(entry.base_group_id,0)
  const restore=await request(key+'/v2',user,'PUT',{expected_group:0,policy:entry.policy})
  assert.equal(restore.base_group_id,32);assert.equal(restore.policy.enabled,true)
  console.log('unbound -> rebind same key with policy OK');return
 }
 const current=await read()
 assert.equal(current.base_group_id,33);assert.equal(current.policy.primary,32)
 const put=(policy,expected_group,status=200,who=user)=>request(key+'/v2',who,'PUT',{policy,expected_group},status)
 await put({...current.policy,enabled:false},32,409)
 await put({...current.policy,enabled:false},33,404,other)
 await put({...current.policy,primary:35,groups:[35,33]},33,400)
 const synced=await put({...current.policy,primary:33},33)
 assert.equal(synced.policy.enabled,true);assert.equal(synced.policy.primary,33)
 await put({...current.policy,enabled:false},33,409)
 const moved=await put({...synced.policy,primary:32},33)
 assert.equal(moved.base_group_id,32);assert.equal(moved.policy.primary,32)
 assert.equal(moved.policy.sticky_minutes,10);assert.deepEqual(moved.policy.groups,current.policy.groups)
 assert.equal(moved.policy.max_rate,current.policy.max_rate);assert.equal(moved.policy.allow_higher,current.policy.allow_higher)
 await put({...moved.policy,enabled:false},33,409)
 assert.equal((await read()).policy.enabled,true)
 console.log('migration recovery, stale base and revision, permission checks, atomic base change OK')
}
main().catch(e=>{console.error(e.message);process.exitCode=1})
