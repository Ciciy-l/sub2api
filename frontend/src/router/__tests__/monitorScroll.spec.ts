import { describe, it, expect, vi } from 'vitest'
import type { RouteLocationNormalized } from 'vue-router'
import router from '@/router'
const ctx = vi.hoisted(() => ({ v2: true }))
vi.mock('@/utils/featureFlags', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/utils/featureFlags')>()),
  isChannelMonitorV2Mode: () => ctx.v2
}))
const from = {
  path: '/monitor',
  name: 'ChannelStatus',
  hash: '',
  query: { range: '24h' }
} as unknown as RouteLocationNormalized
const to = { ...from, query: { range: '7d', group: '3' } }
const scroll = router.options.scrollBehavior!
describe('channel page scrolling', () => {
  it('leaves V2 query updates at the current position, including legacy tab cleanup', () => {
    expect(scroll(to, from, null)).toBe(false)
    expect(scroll(to, { ...from, query: { tab: 'errors' } }, null)).toBe(false)
  })
  it('prefers the browser history position and keeps other navigation unchanged', () => {
    const saved = { left: 0, top: 550 }
    expect(scroll(to, from, saved)).toBe(saved)
    expect(scroll(to, { ...from, name: 'Other', path: '/keys' }, null)).toEqual({ top: 0 })
    expect(scroll({ ...to, hash: '#info' }, from, null)).toEqual({ top: 0 })
    ctx.v2 = false
    expect(scroll(to, from, null)).toEqual({ top: 0 })
    ctx.v2 = true
  })
})
