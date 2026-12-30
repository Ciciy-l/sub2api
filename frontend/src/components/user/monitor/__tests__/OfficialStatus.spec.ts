import { mount, flushPromises } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import OfficialStatus from '../OfficialStatus.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), locale: { value: 'zh' } }))
vi.mock('@/api/client', () => ({ apiClient: api }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: api.locale }) }))

it.each([['zh', '正常'], ['en', 'Operational']])('unifies current labels (%s)', async (lang, label) => {
  api.locale.value = lang
  api.get.mockResolvedValueOnce({ data: ['openai','claude','google','deepseek','grok'].map((provider,i) => ({ provider, state: i < 2 ? 'ok' : 'quiet', expires: Date.now()/1000 + 60 })) })
  const w = mount(OfficialStatus)
  await flushPromises()
  expect(w.findAll('.vendors i[data-state=ok]')).toHaveLength(5)
  expect(w.find('.vendors em').exists()).toBe(false)
  for (const tag of w.findAll('.vendors span')) {
    expect(tag.attributes('title')).toBe(label)
    expect(tag.attributes('aria-label')).toBe(tag.text() + ' ' + label)
  }
  await w.get('button').trigger('click')
  expect(w.findAll('article strong').map(x => x.text())).toEqual(Array(5).fill(label))
  expect(w.get('a[href="https://aistudio.google.com/status"]').text()).toBe(lang==='zh'?'开发者版 Gemini API 状态页 ↗':'Gemini Developer API status page ↗')
  expect(w.findAll('article')).toHaveLength(5)
  expect(w.find('a[href="https://status.x.ai/"]').exists()).toBe(true)
  w.unmount()
})
it.each(['unknown','stale','failed','loading','issue','quiet'])('never greens an expired or unavailable result (%s)', async state => {
  api.get.mockResolvedValueOnce({ data: [{ provider:'google', state, expires:state==='quiet'?1:undefined }] })
  const w = mount(OfficialStatus)
  await flushPromises()
  expect(w.get('article i').attributes('data-state')).toBe(state==='quiet'?'stale':state)
  expect(w.find('[data-state=ok]').exists()).toBe(false)
  expect(w.find('.alertline').exists()).toBe(state==='issue')
  w.unmount()
})
it('keeps verified notices visible when folded, only offers real progress and renders plain text',async()=>{
  api.locale.value='zh'
  api.get.mockResolvedValueOnce({data:[{provider:'claude',state:'issue',events:[
    {title:'<img src=x>',affected:['Claude API'],stage:'identified',updates:[{at:'2026-12-30T00:00:00Z',stage:'identified',text:'<script>bad</script>'}]},
    {title:'Latency',affected:['Claude API'],updates:[]},
  ]}]})
  const w=mount(OfficialStatus);await flushPromises()
  expect(w.findAll('.incident')).toHaveLength(2)
  expect(w.findAll('button.inc-trigger')).toHaveLength(1)
  expect(w.find('img,script').exists()).toBe(false)
  await w.get('.of-vendor').trigger('click');expect(w.get('#ofAll').attributes('aria-expanded')).toBe('true')
  await w.get('#ofAll').trigger('click');expect(w.findAll('.incident')).toHaveLength(2)
  await w.get('button.inc-trigger').trigger('click');expect(w.get('.incident .reveal').text()).toContain('已定位');w.unmount()
})
it('suppresses expired event text and update controls even on an older client response',async()=>{
  api.get.mockResolvedValueOnce({data:[{provider:'deepseek',state:'issue',expires:1,title:'old notice',events:[{title:'old notice',affected:['API']}]}]})
  const w=mount(OfficialStatus);await flushPromises();expect(w.text()).not.toContain('old notice');expect(w.find('button.inc-trigger').exists()).toBe(false);w.unmount()
})
