import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

import CacheReadRatio from '../CacheReadRatio.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

describe('CacheReadRatio', () => {
  it.each([
    [{ input_tokens: 4, cache_read_tokens: 54827, cache_creation_tokens: 4069 }, '93.08%'],
    [{ input_tokens: 200, cache_read_tokens: 300, cache_creation_tokens: 100 }, '50.00%'],
    [{ input_tokens: 200, cache_read_tokens: 300, cache_creation_tokens: 100, cache_creation_5m_tokens: 40, cache_creation_1h_tokens: 60 }, '50.00%'],
    [{ input_tokens: 500, cache_read_tokens: 0, cache_creation_tokens: 0 }, '0.00%'],
    [{ input_tokens: 0, cache_read_tokens: 500, cache_creation_tokens: 0 }, '100.00%'],
    [{ input_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 500 }, '0.00%'],
    [{ input_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0 }, null],
    [{ input_tokens: 20, cache_read_tokens: null, cache_creation_tokens: 0 }, null],
    [{ input_tokens: 20, cache_read_tokens: 10 }, null],
    [{ input_tokens: 20, cache_read_tokens: 10, cache_creation_tokens: 0, cache_creation_1h_tokens: 5 }, null],
    [{ input_tokens: -1, cache_read_tokens: 10, cache_creation_tokens: 0 }, null],
    [{ input_tokens: Number.NaN, cache_read_tokens: 10, cache_creation_tokens: 0 }, null],
    [{ input_tokens: Number.MAX_SAFE_INTEGER, cache_read_tokens: 1, cache_creation_tokens: 0 }, null],
  ])('renders the read share for %o', (row, expected) => {
    const badge = mount(CacheReadRatio, { props: { row } })
    const detail = mount(CacheReadRatio, { props: { row, variant: 'detail' } })
    if (expected !== null && (row.cache_read_tokens ?? 0) > 0) {
      expect(badge.get('[data-testid="cache-read-ratio-badge"]').text()).toBe('usage.cacheRatioBadge ' + expected)
    } else {
      expect(badge.find('[data-testid="cache-read-ratio-badge"]').exists()).toBe(false)
    }
    if (expected !== null) {
      expect(detail.get('[data-testid="cache-read-ratio-detail"]').text()).toBe('usage.cacheReadRatio' + expected)
    } else {
      expect(detail.find('[data-testid="cache-read-ratio-detail"]').exists()).toBe(false)
    }
    badge.unmount()
    detail.unmount()
  })
})
