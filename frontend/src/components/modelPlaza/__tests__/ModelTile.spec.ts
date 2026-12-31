import { mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import ModelTile from '../ModelTile.vue'

vi.mock('@/stores/auth',()=>({useAuthStore:()=>({user:null})}))
const copy = vi.hoisted(() => vi.fn())
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' } }) }))
function tile(intervals: object[] = []) {
  const group = { id: 1, rate_multiplier: 2, user_rate_multiplier: 1 } as ModelPlazaGroup
  const model = { name: 'Test', platform: 'openai',
    pricing: { billing_mode: 'token', input_price: 0, output_price: 5e-6, cache_write_price: 2e-6,
      cache_write_1h_price: 4e-6, cache_read_price: 1e-6, intervals: [{ min_tokens: 0, max_tokens: 100 }] },
    official_pricing: { input_price: 2e-6, output_price: 0, cache_write_price: 3e-6, cache_read_price: 1e-6, intervals }
  } as PlazaModel
  return mount(ModelTile, { props: { offers: [{ group, model }] }, global: { stubs: { PlatformIcon: true } } })
}
it('keeps zero values, crosses out only higher reference prices and copies without a dialog', async () => {
  const w = tile()
  expect(w.get('.price-grid b').text()).toBe('$0.00')
  expect(w.findAll('.price-grid s').map(s => s.text())).toEqual(['$2.00', '$3.00'])
  expect(w.text()).toContain('官方 $0.00')
  expect(w.find('dialog').exists()).toBe(false)
  await w.get('.tile-heading button').trigger('click')
  expect(copy).toHaveBeenCalledWith('Test')
  await w.get('select[aria-label="缓存写时长"]').setValue('cache_write_1h_price')
  expect(w.findAll('.price-grid s').map(s => s.text())).toEqual(['$2.00'])
})
it('requires a covering tier, keeping independent flat cache rates', () => {
  const partial = tile([{ min_tokens: 0, max_tokens: 50, input_price: 6e-6 }])
  expect(partial.findAll('.price-grid s').map(s => s.text())).toEqual(['$3.00'])
  const matched = tile([{ min_tokens: 0, max_tokens: 100, input_price: 6e-6 }])
  expect(matched.get('.price-grid s').text()).toBe('$6.00')
})

it.each(['image','video'] as const)('does not apply a personal rate to independent %s pricing',mode=>{
 const group={id:9,rate_multiplier:2,user_rate_multiplier:0,image_rate_independent:true,video_rate_independent:true,image_rate_multiplier:1.5,video_rate_multiplier:1.5} as ModelPlazaGroup
 const model={name:'Media',platform:'openai',pricing:{billing_mode:mode,per_request_price:2,intervals:[]}} as unknown as PlazaModel
 const w=mount(ModelTile,{props:{offers:[{group,model}]},global:{stubs:{PlatformIcon:true}}})
 expect(w.get('.price-grid b').text()).toBe('$3.00')
 expect(w.find('.rates s').exists()).toBe(false)
})
it('keeps the duration control next to the stable cache write label', async () => {
  const w = tile()
  const select = w.get('.price-grid .write-label select')
  await select.setValue('cache_write_1h_price')
  expect(w.get('.write-label').text()).toContain('缓存写')
  expect(w.findAll('.price-grid b')[2].text()).toBe('$4.00')
  expect(w.find('.price-extra select').exists()).toBe(false)
})
