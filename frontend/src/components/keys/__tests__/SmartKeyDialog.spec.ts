import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { ref } from 'vue'
import { groupChanges, toggleCandidate, newSmartPolicy, policyPayload, creatableGroups } from '@/api/smartKeys'
import SmartKeyDialog from '../SmartKeyDialog.vue'
import type { SmartReport } from '@/api/smartKeys'
import type { Group, ApiKey } from '@/types'
vi.mock('@/api/client', () => ({apiClient: {}}))
const smartDetail = vi.hoisted(() => vi.fn())
vi.mock('@/api/smartKeys', async (original) => ({...await original<typeof import('@/api/smartKeys')>(),smartDetail}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({locale: ref('zh')}) }))
const result = () => ({available:true,policy:{enabled:true,revision:7,primary:1,groups:[1,2],strategy:'health',max_rate:1,allow_higher:true,sticky:true,weights:{cost:35,health:40,speed:25}},report:{savings:.25,compared:1,shares:[{group:2,count:1}],recent:[{group:2,time:'2026-12-27T12:00:00Z',model:'gpt-4o',rate:.3,reason:'failover',strategy:'speed',status:200}]}})
function render(){
  const groups = [1,2,3,4,5].map(id=>({id, name:'线路'+id, status:id===4?'inactive':'active', platform:id===3?'gemini':'openai',subscription_type:id===5?'subscription':'standard',rate_multiplier:0.5})) as Group[]
  return mount(SmartKeyDialog,{props:{apiKey:{id:123,name:'Test',group_id:1} as ApiKey, groups,rates:{2:0.3},initial:false},global:{stubs:{BaseDialog:{template:'<div><slot/><slot name="footer"/></div>'}}}})
}
describe('Smart key editor',()=>{
  beforeEach(() => { smartDetail.mockReset() })
  it('defaults legacy keys to 15 minutes and saves the selected duration explicitly', async () => {
    const saved = result()
    smartDetail.mockResolvedValueOnce(result()).mockResolvedValueOnce({
      ...saved, policy: { ...saved.policy, revision: 8, sticky_minutes: 5 },
    })
    const w = render()
    await flushPromises()
    const duration = () => w.get('[data-testid="sticky-duration"]')
    const selected = () => duration().get('[aria-pressed="true"]').text()
    expect(selected()).toBe('15 分钟')
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    expect(duration().findAll('button').map(b => b.text())).toEqual(['5 分钟','10 分钟','15 分钟'])
    await duration().findAll('button')[0].trigger('click')
    expect(selected()).toBe('5 分钟')
    const toggle = w.get('[aria-label="会话保持"]')
    await toggle.trigger('click')
    expect(w.find('[data-testid="sticky-duration"]').exists()).toBe(false)
    await toggle.trigger('click')
    expect(selected()).toBe('5 分钟')
    expect(smartDetail).toHaveBeenCalledTimes(1)
    await w.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(smartDetail).toHaveBeenLastCalledWith(123, expect.objectContaining({sticky:true,sticky_minutes:5,revision:7}))
    expect(selected()).toBe('5 分钟')
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
  })

  it('remembers a saved duration when affinity is disabled and re-enabled', async () => {
    const data = result()
    smartDetail.mockResolvedValueOnce({ ...data, policy: { ...data.policy, sticky:false, sticky_minutes:10 } })
    const w = render()
    await flushPromises()
    expect(w.find('[data-testid="sticky-duration"]').exists()).toBe(false)
    await w.get('[aria-label="会话保持"]').trigger('click')
    expect(w.get('[data-testid="sticky-duration"] [aria-pressed="true"]').text()).toBe('10 分钟')
    await w.get('[aria-label="会话保持"]').trigger('click')
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    expect(smartDetail).toHaveBeenCalledTimes(1)
  })

  it('only offers authorized compatible groups, validates weights and submits by key ID',async()=>{
    smartDetail.mockResolvedValueOnce(result()).mockResolvedValueOnce(result())
    const w=render();await flushPromises()
    expect(w.text()).not.toMatch(/线路[345]/)
    expect(w.text()).toContain('0.3×')
    await w.findAll('button').find(b=>b.text()==='自定义')!.trigger('click')
    const field=w.get('input[type="number"]')
    await field.setValue(50);expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    await field.setValue(35);await w.get('.btn-primary').trigger('click');await flushPromises()
    expect(smartDetail).toHaveBeenLastCalledWith(123, expect.objectContaining({strategy:'custom',revision:7,groups:[1,2]}))
    expect(w.emitted('saved')).toHaveLength(1)
  })
  it('displays the skip reason and group share; rejects stale writes',async()=>{
    const data = result()
    data.report.recent.push({ ...data.report.recent[0], group:1, time:'2026-12-27T11:00:00Z' })
    smartDetail.mockResolvedValueOnce(data).mockRejectedValueOnce({status:409})
    const w=render();await flushPromises()
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    await w.get('[aria-label="会话保持"]').trigger('click')
    await w.get('.btn-primary').trigger('click');await flushPromises()
    expect(w.emitted('saved')).toBeUndefined()
    expect(w.get('[role=alert]').text()).toContain('刷新')
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    await w.findAll('button').find(b=>b.text()==='切换记录')!.trigger('click')
    for (const word of ['25.0%','100.0%','发送前换组','HTTP 200']) expect(w.text()).toContain(word)
  })
  it('only counts transitions, including a return to a previous group', () => {
    const event: SmartReport['recent'][number] = { ...result().report.recent[0], strategy:'speed',saving:null }
    const series = [2,2,1,1,2,2].map((group,i) => ({...event,group,model:String(i),status: i===3 ? 503:200}))
    expect(groupChanges(series).map(e=>[e.from,e.group,e.model])).toEqual([[1,2,'1'],[2,1,'3']])
    expect(groupChanges([])).toEqual([])
    expect(groupChanges(series.slice(0,2))).toEqual([])
  })
  it('keeps failures accessible without implying a change on the first or repeated call',async()=>{
    const data=result()
    data.report.recent.push({...data.report.recent[0],status:502})
    smartDetail.mockResolvedValueOnce(data)
    const w=render();await flushPromises()
    await w.findAll('button').find(b=>b.text()==='切换记录')!.trigger('click')
    expect(w.findAll('[data-testid=group-change]')).toHaveLength(0)
    expect(w.get('details').text()).toContain('HTTP 502')
  })
  it('keeps drafts across report refreshes and asks before discarding',async()=>{
    smartDetail.mockResolvedValue(result())
    const w=render();await flushPromises()
    const click=async (name:string)=>w.findAll('button').find(b=>b.text()===name)!.trigger('click')
    await w.get('[data-testid=smart-enable]').trigger('click')
    expect(w.text()).toContain('清除当前策略')
    await click('切换记录');await click('刷新');await flushPromises();await click('调度设置')
    expect(w.get('[data-testid=smart-enable]').attributes('aria-checked')).toBe('false')
    expect(smartDetail).toHaveBeenLastCalledWith(123,undefined)
    await click('关闭');expect(w.emitted('close')).toBeUndefined()
    await click('继续编辑');await click('关闭');await click('放弃修改')
    expect(w.emitted('close')).toHaveLength(1)
    expect(smartDetail).toHaveBeenCalledTimes(2)
  })
  it('never sends two updates during a pending save', async()=>{
    let done!: (value: ReturnType<typeof result>) => void
    smartDetail.mockResolvedValueOnce(result()).mockReturnValueOnce(new Promise(resolve=>{done=resolve}))
    const w=render();await flushPromises()
    await w.get('[aria-label="会话保持"]').trigger('click')
    await w.get('.btn-primary').trigger('click');await w.get('.btn-primary').trigger('click')
    expect(smartDetail).toHaveBeenCalledTimes(2)
    expect(w.get('fieldset').attributes('disabled')).toBeDefined()
    done(result());await flushPromises()
    expect(w.emitted('saved')).toHaveLength(1)
  })
  it('preserves the saved base and the eight-group cap',()=>{
    const p={...newSmartPolicy(1),groups:[1,2,3,4,5,6,7,8]}
    expect(toggleCandidate(p,1,false)).toBe(p)
    expect(toggleCandidate(p,9,true)).toBe(p)
    expect(toggleCandidate(p,1,true).primary).toEqual(2)
  })
  it('retains the draft after an uncertain write and requires a read before retrying', async()=>{
    smartDetail.mockResolvedValueOnce(result()).mockRejectedValueOnce({status:0}).mockResolvedValueOnce(result())
    const w=render();await flushPromises()
    await w.get('[aria-label="会话保持"]').trigger('click')
    await w.get('.btn-primary').trigger('click');await flushPromises()
    expect(w.get('[role=alert]').text()).toContain('修改已保留')
    expect(w.get('[aria-label="会话保持"]').attributes('aria-checked')).toBe('false')
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    await w.get('.refresh').trigger('click')
    expect(smartDetail).toHaveBeenCalledTimes(2)
    await w.get('.btn-primary').trigger('click');await flushPromises()
    expect(smartDetail).toHaveBeenLastCalledWith(123,undefined)
    expect(w.get('[aria-label="会话保持"]').attributes('aria-checked')).toBe('true')
  })
  it('only allows switching back to a regular key when the site is paused', async()=>{
    const current=result();current.available=false
    const saved=result();saved.available=false;saved.policy.enabled=false;saved.policy.groups=[]
    smartDetail.mockResolvedValueOnce(current).mockResolvedValueOnce(saved)
    const w=render();await flushPromises()
    await w.get('[data-testid=smart-enable]').trigger('click')
    await w.get('.btn-primary').trigger('click');await flushPromises()
    expect(smartDetail).toHaveBeenLastCalledWith(123,expect.objectContaining({enabled:false,groups:[],revision:7}))
    expect(w.get('[data-testid=smart-enable]').attributes('disabled')).toBeDefined()
    await w.get('.link').trigger('click')
    expect(w.emitted('editGroup')).toHaveLength(1)
  })
  it('does not send invalid numeric fields hidden after switching mode',()=>{
    const policy = newSmartPolicy(1)
    policy.weights.cost=Number.NaN
    expect(policyPayload(policy).weights.cost).toBe(35)
    policy.enabled=false;policy.max_rate=Number.NaN
    expect(policyPayload(policy).max_rate).toBe(0)
  })
  it('only offers pools with two compatible active groups',()=>{
    const base={status:'active',platform:'openai',subscription_type:'standard'}
    const groups=[base,base,{...base,status:'inactive'},{...base,subscription_type:'subscription'},{...base,platform:'gemini'}].map((g,id)=>({...g,id:id+1})) as Group[]
    expect(creatableGroups(groups).map(g=>g.id)).toEqual([1,2])
  })
})
