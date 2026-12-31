import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi } from 'vitest'
import { ref } from 'vue'
import SmartKeySettings from '../SmartKeySettings.vue'

const api = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: api }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({locale: ref('zh')}) }))

it('separates the admin switch from saving and reloads after a revision conflict', async () => {
  api.get.mockResolvedValueOnce({data: {enabled:true,revision:8}}).mockResolvedValueOnce({data: {enabled:true,revision:9}})
  api.put.mockRejectedValueOnce({status:409})
  const w = mount(SmartKeySettings)
  await flushPromises()
  await w.get('[role="switch"]').trigger('click')
  expect(api.put).not.toHaveBeenCalled()
  expect(w.text()).toContain('尚未保存')
  await w.get('.btn-primary').trigger('click')
  await flushPromises()
  expect(api.put).toHaveBeenCalledWith('/admin/settings/leyia/smart-keys', {enabled:false,revision:8})
  expect(w.get('.btn-primary').attributes('disabled')).toBeDefined()
  await w.get('.btn-secondary').trigger('click')
  await flushPromises()
  expect(w.get('[role="switch"]').attributes('aria-checked')).toBe('true')
  expect(api.put).toHaveBeenCalledTimes(1)
})
