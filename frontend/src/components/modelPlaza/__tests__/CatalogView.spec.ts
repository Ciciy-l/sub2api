import { mount, RouterLinkStub } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { selection } from '@/features/connect/clients'
import { useCatalogView } from '../catalogView'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import ModelTile from '../ModelTile.vue'

const copy = vi.hoisted(() => vi.fn())
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true, user: { id: 8 } }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' }, t: (s: string) => s }) }))

const global = { stubs: { PlatformIcon: true, RouterLink: RouterLinkStub } }
const model = { name: 'Text-1', platform: 'openai',
  pricing: { billing_mode: 'token', input_price: 1e-6, output_price: 2e-6, cache_write_price: 3e-6,
    cache_write_1h_price: 4e-6, intervals: [{ min_tokens: 0, max_tokens: 100 }, { min_tokens: 100, max_tokens: null, input_multiplier: 3 }] },
  time_pricing: { timezone: 'Asia/Shanghai', periods: [{ start_time: '10:00', end_time: '12:00', multiplier: 2 }] },
  official_pricing: { input_price: 2e-6, output_price: 0 }
} as PlazaModel
const groups = [1, 2].map(id => ({ id, name: 'Group-' + id, rate_multiplier: 0.5,
  user_rate_multiplier: id === 1 ? 0 : undefined, models: [model, { ...model, name: 'Other' }]
} as ModelPlazaGroup))

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.removeItem('leyia.catalog.plaza.view')
  localStorage.removeItem('leyia.catalog.channels.view')
  selection.value = undefined
})

it('keeps filters, tier, cache duration, selected offer and actions through either view', async () => {
  const w = mount(ModelPlazaContent, { attachTo: document.body, props: { loading: false, response: { groups, description: '' } }, global })
  try {
    expect(w.findAll('.model-tile')).toHaveLength(2)
    await w.get('input[type=search]').setValue('Text')
    await w.get('[data-view=cards]').trigger('keydown', { key: 'ArrowRight' })
    expect(document.activeElement).toBe(w.get('[data-view=list]').element)
    expect(w.findAll('.model-row')).toHaveLength(1)
    expect(w.get('.price-grid b').text()).toBe('$0.00')
    expect(w.get('.reference-price s').text()).toBe('$2.00')
    expect(w.get('.rates b').text()).toBe('×0')
    await w.get('.copy-model').trigger('click')
    expect(copy).toHaveBeenCalledWith('Text-1')
    await w.get('.rates button').trigger('click')
    await w.findAll('[role=option]')[1].trigger('click')
    await w.get('.tile-choices select').setValue('1')
    await w.get('.write-label select').setValue('cache_write_1h_price')
    await w.get('.price-extra select').setValue('0')
    for (const mode of ['cards', 'list']) {
      await w.get('[data-view=' + mode + ']').trigger('click')
      expect(w.findAll('.price-grid b').map(b => b.text())).toEqual(['$3.00', '$2.00', '$4.00', '—'])
      expect(w.get('.rates button').text()).toContain('Group-2')
      expect(w.findAllComponents(ModelTile)).toHaveLength(1)
    }
    await w.get('.use-model').trigger('click')
    expect(selection.value).toMatchObject({ group: 'Group-2', model: 'Text-1', owner: 8 })
    expect(useCatalogView('plaza').value).toBe('list')
    expect(useCatalogView('channels').value).toBe('cards')
  } finally { w.unmount() }
})

it('does not apply a personal zero rate to channel-only base media prices', async () => {
  const image = { ...model, pricing: { ...model.pricing!, billing_mode: 'image' as const, per_request_price: 0.8, intervals: [] } }
  const w = mount(ModelTile, { props: { channelOnly: true, offers: [{ model: image, group: groups[0] }] }, global })
  for (const view of ['cards', 'list'] as const) {
    await w.setProps({ view })
    expect(w.get('.price-grid b').text()).toBe('$0.80')
    expect(w.text()).toContain('渠道基础单价')
    expect(w.find('.reference-price').exists()).toBe(false)
  }
})

it('uses only recognized preferences and stays usable when storage is denied', async () => {
  localStorage.setItem('leyia.catalog.channels.view', 'bad')
  expect(useCatalogView('channels').value).toBe('cards')
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied') })
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('denied') })
  const view = useCatalogView('channels')
  view.value = 'list'
  await nextTick()
  expect(view.value).toBe('list')
})
