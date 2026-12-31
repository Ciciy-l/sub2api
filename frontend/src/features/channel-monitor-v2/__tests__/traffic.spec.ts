import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi } from 'vitest'
import StatusRows from '@/components/user/monitor/StatusRows.vue'
import Channel from '@/views/user/ChannelStatusV2View.vue'
import type { MonitorMatrixRow } from '@/api/channelMonitorV2'
const ctx = vi.hoisted(()=>({isAdmin:false, replace:vi.fn(),query:{} as Record<string,string>,getModels:vi.fn(async()=>({items:[]}))}))
vi.mock('@/stores/auth',()=>({useAuthStore:()=>ctx}))
vi.mock('@/stores/app',()=>({useAppStore:()=>({})}))
vi.mock('vue-router',()=>({useRoute:()=>({query:ctx.query}),useRouter:()=>({replace:ctx.replace})}))
vi.mock('vue-i18n',async importOriginal=>({...await importOriginal<typeof import('vue-i18n')>(),useI18n:()=>({locale:{value:'zh'},t:(k:string,p?:{value:string})=>k+(p?.value??''),te:()=>true})}))
vi.mock('@/api/channelMonitorV2',()=>({getDimensions:async()=>({}),getSnapshot:async()=>null,getMatrix:async()=>null,getModels:ctx.getModels}))
vi.mock('@/components/layout/AppLayout.vue',()=>({default:{template:'<slot />'}}))
vi.mock('@/utils/featureFlags',()=>({isChannelMonitorThroughputHidden:()=>false}))
it('renders bucket rates independently of redacted sample counts',async()=>{
  const starts=[0,1,2].map(i=>new Date(i*300000).toISOString())
  const metrics={request_count:0,ttft:{sample_count:0,p50_ms:30000},error_rate:1/33,cache_rate:.9}
  const health={overall:'unknown',minimum_sample:50}
  const row={metrics,health,group_name:'DS',buckets:[0,null].map((cache_rate,i)=>({bucket_start:starts[i],metrics:{...metrics,cache_rate},health}))} as unknown as MonitorMatrixRow
  const w=mount(StatusRows,{props:{matrix:[row],period:'90m',starts,coverage:{bucket_seconds:300} as never}})
  expect(w.text()).toContain('30.0s')
  expect(w.text()).toContain('96.97%')
  expect(w.text()).toContain('lowSample')
  const cells=w.findAll('.ribbon button')
  await cells[0].trigger('focus')
  expect(w.get('[role=tooltip]').text()).toContain('0.00%')
  await cells[1].trigger('click')
  expect(w.get('[role=tooltip]').text()).toContain('cacheRateValue—')
  expect(cells[2].attributes('aria-label')).toContain('noTrafficAt')
  await cells[1].trigger('keydown.esc')
  expect(w.find('[role=tooltip]').exists()).toBe(false)
})
it.each([false,true])('never loads a page-level analysis panel (%s)',async admin=>{
  ctx.isAdmin=admin
  ctx.getModels.mockClear()
  ctx.query={}
  const w=mount(Channel,{global:{stubs:{Icon:true,OfficialStatus:{template:'<slot />'}}}})
  await flushPromises()
  expect(ctx.getModels).not.toHaveBeenCalled()
  expect(w.get('#range button[aria-pressed=true]').text()).toContain('24h')
  expect(w.find('[role=tablist]').exists()).toBe(false)
  expect(w.text()).not.toContain('advanced')
  w.unmount()
})
it('removes an obsolete bookmark tab without losing an explicit filter',async()=>{
  ctx.query={tab:'users',group:'3',platform:'anthropic',model:'sample',range:'7d'}
  const w=mount(Channel,{global:{stubs:{Icon:true,OfficialStatus:{template:'<slot />'}}}})
  await flushPromises()
  expect(ctx.replace).toHaveBeenLastCalledWith(expect.objectContaining({query:{group:'3',platform:'anthropic',model:'sample',range:'7d'}}))
  expect(w.get('#range button[aria-pressed=true]').text()).toContain('7d')
  expect(w.find('[role=tablist]').exists()).toBe(false)
  w.unmount()
})
