import { describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import LeyiaSettings from '../LeyiaSettings.vue'
const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: api }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('Leyia settings', () => {
  const data = { body: true, attempts: false, upstream: true, days: 30, revision: 1, cleanup_only: false }
  it('keeps edits local and never reports a stale save as applied', async () => {
    api.get.mockResolvedValue({ data })
    const page = mount(LeyiaSettings,{global:{stubs:{OfficialStatusSettings:true}}})
    await flushPromises()
    await page.get('input[type=number]').setValue(0)
    expect(page.get('[role=alert]').exists()).toBe(true)
    await page.get('input[type=number]').setValue(45)
    expect(api.put).not.toHaveBeenCalled()
    api.put.mockRejectedValueOnce({ status: 409 })
    await page.get('button.btn-primary').trigger('click')
    await flushPromises()
    expect(page.get('[role=status]').text()).toContain('conflict')
    await page.get('button.btn-secondary').trigger('click')
    await flushPromises()
    await page.get('input[type=number]').setValue(45)
    api.put.mockResolvedValueOnce({ data: { ...data, days: 45, revision: 2 } })
    await page.get('button.btn-primary').trigger('click')
    await flushPromises()
    expect(page.get('[role=status]').text()).toContain('success')
    expect(api.put).toHaveBeenLastCalledWith('/admin/settings/leyia', { body: true, attempts: false, upstream: true, days: 45, revision: 1 })
  })
  it('disables editing in cleanup mode', async () => {
    api.get.mockResolvedValueOnce({ data: { ...data, cleanup_only: true } })
    const page = mount(LeyiaSettings,{global:{stubs:{OfficialStatusSettings:true}}})
    await flushPromises()
    expect(page.get('fieldset').attributes('disabled')).toBeDefined()
    expect(page.find('button.btn-primary').exists()).toBe(false)
  })
})

import OfficialStatusSettings from '../OfficialStatusSettings.vue'
it('saves only provider switches and interval using a separate revision',async()=>{
  const data={revision:2,enabled:true,openai:true,claude:true,google:true,deepseek:true,grok:true,interval:120}
  api.get.mockResolvedValueOnce({data})
  const w=mount(OfficialStatusSettings)
  await flushPromises()
  await w.get('select').setValue('300')
  await w.findAll('input')[1].setValue(false)
  api.put.mockRejectedValueOnce({status:409})
  await w.get('.btn-primary').trigger('click')
  await flushPromises()
  expect(api.put).toHaveBeenLastCalledWith('/admin/settings/leyia/official-status',{...data,openai:false,interval:300})
  expect(w.get('[role=status]').text()).toContain('conflict')
})
