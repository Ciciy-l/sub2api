import { describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { ref } from 'vue'
import SmartKeyDialog from '../SmartKeyDialog.vue'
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
    smartDetail.mockResolvedValueOnce(result()).mockRejectedValueOnce({status:409})
    const w=render();await flushPromises()
    await w.get('.btn-primary').trigger('click');await flushPromises();expect(w.emitted('saved')).toBeUndefined()
    expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
    await w.findAll('button').find(b=>b.text()==='选组记录')!.trigger('click')
    for (const word of ['25.0%','100.0%','发送前换组','HTTP 200']) expect(w.text()).toContain(word)
  })
})
