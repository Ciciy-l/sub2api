const assert = require('node:assert/strict')
const {password} = require('/fixture.json')
const root = 'http://app:8080'
const path = '/api/v1/keys/1/smart'
async function call(route, auth, method, body, session) {
  const res = await fetch(root + route, {method, signal: AbortSignal.timeout(15000),
    headers: {'content-type': 'application/json', ...(auth && {authorization: 'Bearer '+auth}), ...(session && {'session-id': session})},
    body: body && JSON.stringify(body)})
  assert.equal(res.status, 200)
  const data = await res.json()
  return data.data ?? data
}
async function run() {
  const auth = (await call('/api/v1/auth/login', '', 'POST', {email:'fixture@example.invalid', password})).access_token
  const read = () => call(path, auth, 'GET')
  const ask = (n, session) => call('/v1/chat/completions','key-local-smart','POST',
    {model:'gpt-4o', messages:[{role:'user',content:'MX111x'+n+'xO'}]},session)
  const expectGroup = async (group, size=30) => {
    for (let retry=0;retry<60;retry++) {
      const {report} = await read()
      if (report.recent[0].group===group && report.recent.length===size) return report
      await new Promise(resolve=>setTimeout(resolve,50))
    }
    throw Error('missing successful route')
  }
  if (process.env.PHASE==='start') {
    await ask(9800,'lab-a'); await expectGroup(31,3); return
  }
  const {policy}=await read()
  const saved=await call(path+'/v2',auth,'PUT',{expected_group:32,policy:{...policy,groups:[32,33]}})
  await ask(9801,'lab-a')
  const report=await expectGroup(32)
  assert.equal(report.recent.length,30)
  assert.equal(report.recent[0].from,31)
  assert(!JSON.stringify(report).includes('lab-a'))
  assert(!JSON.stringify(report).includes('session_tag'))
  await call(path+'/v2',auth,'PUT',{expected_group:32,policy:{...policy,revision:saved.policy.revision}})
  await ask(9802,'lab-b'); await ask(9803)
  const recent=(await expectGroup(31).catch(async()=>{throw Error('missing return route')})).recent
  assert.equal(recent.filter(x=>x.from).length,1)
  console.log('Same-session cross-page source, unrelated session and untagged requests OK')
}
run().catch(e=>{console.error(e.message);process.exitCode=1})
