import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  MonitorCoverage,
  MonitorFilter,
  MonitorMatrixRow,
  MonitorMetric,
  MonitorSnapshot
} from '@/api/channelMonitorV2'
import ChannelDiagnostics from '../ChannelDiagnostics.vue'
import TrafficPanel from '../TrafficPanel.vue'
import { channelFilter, diagnosticMessage, modelChoices } from '@/features/channel-monitor-v2/channelDetails'
const api = vi.hoisted(() => ({ getErrors: vi.fn(), getModels: vi.fn() }))
vi.mock('@/api/channelMonitorV2', () => api)
vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key.split('.').pop(), te: () => true, locale: { value: 'zh' } })
}))
const coverage: MonitorCoverage = {
  bucket_seconds: 3600,
  requested_start: '2026-01-01T00:00:00Z',
  data_through: '2026-01-01T03:00:00Z',
  requested_end: '2026-01-01T03:00:00Z',
  coverage_start: '2026-01-01T00:00:00Z',
  aggregation_lag_seconds: 0,
  coverage_complete: true,
  computed_at: '2026-01-01T03:00:00Z'
}
const filter: MonitorFilter = {
  range: '24h',
  groupIds: [3, 7],
  platforms: ['anthropic', 'openai'],
  models: ['alpha', 'beta']
}
const metrics = {
  request_count: 10,
  success_requests: 6,
  error_requests: 4,
  ttft: { p50_ms: 1234, sample_count: 10 },
  cache_rate_numerator: 30,
  cache_rate_denominator: 40
} as MonitorMetric
const row = {
  platform: 'anthropic',
  group_id: 3,
  group_name: 'one',
  metrics,
  buckets: [],
  health: { overall: 'warning' }
} as unknown as MonitorMatrixRow
const props = { row, filter, coverage, refreshing: false }
const item = { platform: row.platform, model: 'alpha', metrics, health: row.health }
const sample = {
  platform: row.platform,
  model: 'alpha',
  status_code: 504,
  upstream_status_code: 503,
  message: 'timeout for private@example.test',
  count: 2
}
const details = [
  { category: 'authentication', ignored: true, count: 1 },
  { category: 'timeout', count: 2, rate: 0.9, details: [sample, { ...sample, model: 'out-of-scope' }] }
]
const global = { stubs: { Icon: true, TrafficChart: true } }
beforeEach(() => {
  api.getModels.mockReset().mockResolvedValue({
    coverage,
    items: [item, { ...item, model: 'beta', metrics: { ...metrics, request_count: 0 } }]
  })
  api.getErrors.mockReset().mockResolvedValue({ coverage, items: details })
})
describe('inline channel diagnosis', () => {
  it.each([undefined, 0, -3, 3.5, 20])('does not issue an aggregate or unauthorized query for %s', (id) => {
    expect(channelFilter({ ...row, group_id: id }, filter)).toBeNull()
  })
  it.each([false, true])('fetches only for the expanded admin channel (%s)', async (admin) => {
    const snapshot = { metrics, health: row.health, coverage, trend: [] } as unknown as MonitorSnapshot
    const wrapper = mount(TrafficPanel, {
      props: {
        admin,
        snapshot,
        coverage,
        filter,
        matrix: [row, { ...row, group_id: 7 }],
        refreshing: false,
        throughput: admin
      },
      global
    })
    expect(api.getModels).not.toHaveBeenCalled()
    expect(api.getErrors).not.toHaveBeenCalled()
    await wrapper.get('.more').trigger('click')
    await flushPromises()
    expect(wrapper.find('.expanded').exists()).toBe(true)
    expect(wrapper.find('.diagnostics').exists()).toBe(admin)
    expect(api.getModels).toHaveBeenCalledTimes(admin ? 1 : 0)
    expect(api.getErrors).toHaveBeenCalledTimes(admin ? 1 : 0)
    if (admin) {
      for (const method of [api.getModels, api.getErrors])
        expect(method).toHaveBeenCalledWith(
          { range: '24h', platforms: ['anthropic'], groupIds: [3], models: ['alpha', 'beta'] },
          true,
          expect.any(AbortSignal)
        )
    } else expect(wrapper.get('.expanded').text()).not.toMatch(/alpha|错误诊断|缓存读取 Token|30 ÷ 40/)
    wrapper.unmount()
  })
  it('uses the failed request denominator and keeps samples private until disclosure', async () => {
    const w = mount(ChannelDiagnostics, { props, global })
    await flushPromises()
    expect(w.find('.models').exists()).toBe(false)
    expect(w.text()).toContain('50.0%')
    expect(w.text()).toContain('已忽略')
    expect(w.text()).toContain('尚未分类')
    expect(w.text()).toContain('暂无样本')
    expect(w.find('.samples').exists()).toBe(false)
    await w.get('.failure button').trigger('click')
    expect(w.text()).toContain('HTTP 504 · 上游 503')
    expect(w.text()).not.toMatch(/private|example.test|out-of-scope/)
    w.unmount()
  })
  it('keeps unrecognised text out of the UI', () => {
    expect(diagnosticMessage('arbitrary personal content')).toBe('')
    expect(diagnosticMessage('Rate limit exceeded for id=7')).toBe('Rate limit exceeded')
  })
  it('skips error scans for healthy or latency-only rows and omits model placeholders', async () => {
    api.getModels.mockResolvedValueOnce({
      coverage,
      items: [
        item,
        { ...item, model: 'beta', metrics: { ...metrics, ttft: { p50_ms: null }, cache_rate_numerator: 0 } },
        { ...item, platform: 'other' },
        { ...item, model: 'gamma' }
      ]
    })
    const w = mount(ChannelDiagnostics, {
      props: { ...props, row: { ...row, metrics: { ...metrics, error_requests: 0 } } },
      global
    })
    await flushPromises()
    expect(api.getErrors).not.toHaveBeenCalled()
    expect(w.find('.diagnosis').exists()).toBe(false)
    expect(w.find('.model-grid').exists()).toBe(false)
    await w.get('.model-toggle').trigger('click')
    expect(w.findAll('.model-line:not(.labels)')).toHaveLength(2)
    expect(w.text()).toContain('75.0%')
    expect(w.text()).toContain('0.0%')
    expect(w.text()).toContain('—')
    expect(w.text()).not.toContain('gamma')
    w.unmount()
  })
  it('aborts an old refresh and ignores late responses even if the adapter disregards abort', async () => {
    let release!: (v: unknown) => void
    api.getModels.mockReturnValueOnce(
      new Promise((resolve) => {
        release = resolve
      })
    )
    const w = mount(ChannelDiagnostics, { props, global })
    await w.setProps({ refreshing: true })
    expect(api.getErrors.mock.calls[0][2].aborted).toBe(true)
    await w.setProps({ row: { ...row, group_id: 7 }, filter: { ...filter, range: '7d' }, refreshing: false })
    await flushPromises()
    release({ coverage, items: [{ ...item, model: 'beta' }] })
    await flushPromises()
    expect(w.get('.single').text()).toContain('alpha')
    expect(api.getModels.mock.calls[1][0]).toMatchObject({ range: '7d', groupIds: [7] })
    w.unmount()
    expect(api.getModels.mock.calls[1][2].aborted).toBe(true)
  })
  it('isolates errors, retries and rejects mismatched windows', async () => {
    api.getModels.mockRejectedValueOnce(new Error('private failure'))
    api.getErrors.mockResolvedValueOnce({ coverage: { ...coverage, bucket_seconds: 300 }, items: details })
    const w = mount(ChannelDiagnostics, { props, global })
    await flushPromises()
    expect(w.text()).toContain('重试')
    expect(w.text()).not.toMatch(/private|timeout/)
    await w.get('.missing button').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('timeout')
    w.unmount()
  })
  it('does not invent errors or models from empty responses', async () => {
    for (const fn of [api.getModels, api.getErrors]) fn.mockResolvedValueOnce({ coverage, items: [] })
    const w = mount(ChannelDiagnostics, { props, global })
    await flushPromises()
    expect(w.text()).toContain('暂无模型样本')
    expect(w.text()).toContain('暂无可用的错误分类')
    expect(w.find('.failure').exists()).toBe(false)
    w.unmount()
  })
})

it('separates compound dimension keys from real model query parameters', () => {
  const items = [
    { platform: 'a', label: 'a\u0000alpha', value: 'a\u0000alpha', request_count: 1 },
    { platform: 'b', label: 'alpha', value: 'alpha', request_count: 2 }
  ]
  expect(modelChoices(items, new Set(), 'Other')).toEqual([{ label: 'a + b / alpha', value: 'alpha' }])
  expect(modelChoices(items, new Set(['a']), 'Other')).toEqual([{ label: 'a / alpha', value: 'alpha' }])
})
