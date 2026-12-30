import { describe, expect, it } from 'vitest'
import type { MonitorCoverage, MonitorHealth, MonitorMetric } from '@/api/channelMonitorV2'
import { display, limits, measured, plot, samples } from '../trafficMetrics'
const h = { overall: 'healthy', minimum_sample: 2 } as MonitorHealth
const m = {
  request_count: 10,
  success_requests: 9,
  success_rate: 0.9,
  error_rate: 0,
  cache_rate: 0,
  cache_rate_numerator: 99,
  cache_rate_denominator: 100,
  ttft: { p50_ms: 1234 }
} as MonitorMetric
const stamp = (i: number) => new Date(i * 3600_000).toISOString()
const coverage = {
  requested_start: stamp(0),
  coverage_start: stamp(1),
  requested_end: stamp(12),
  data_through: stamp(11),
  bucket_seconds: 3600
} as MonitorCoverage
const bucket = (i: number, metrics = m) => ({ bucket_start: stamp(i), metrics, health: h })
describe('channel V2 observations', () => {
  it('uses totals, not average percentages or policy error rate', () => {
    const row = measured(m, h, true)
    expect(row).toMatchObject({ success: 90, cache: 99, n: 10, lat: 1.234 })
    expect(display(row, 'lat')).toBe('1.2s')
  })
  it('distinguishes a measured zero even with private counts', () => {
    const hidden = {
      ...m,
      request_count: 0,
      success_requests: 0,
      success_rate: 0,
      has_requests: true,
      cache_rate_denominator: 0,
      cache_rate_numerator: 0,
      has_cache_sample: true
    }
    expect(measured(hidden, h, false)).toMatchObject({ n: null, success: 0, cache: 0 })
    expect(measured({ ...hidden, has_cache_sample: false }, h, false).cache).toBeNull()
    expect(measured({ ...hidden, has_requests: false }, h, false)).toMatchObject({
      state: 'idle',
      success: null,
      n: null
    })
  })
  it('does not infer zero volume or perfect success from old redacted zero counters', () => {
    const unknown = measured(
      { request_count: 0, cache_rate: 0, error_rate: 0 } as MonitorMetric,
      { overall: 'unknown' } as MonitorHealth,
      false
    )
    expect(unknown).toMatchObject({ n: null, success: null, cache: null, state: 'unknown' })
  })
  it('spans arbitrary covered gaps, never the leading or trailing unobserved intervals', () => {
    const a = samples(coverage, [bucket(1), bucket(2), bucket(10)], true)
    expect(a[0].state).toBe('unknown')
    expect(a[11].state).toBe('unknown')
    expect(a[9].state).toBe('idle')
    for (const k of ['lat', 'cache', 'success'] as const) {
      const x = plot(a, k, limits(a, k))
      expect(x.dots.map((d) => d.i)).toEqual([1, 2, 10])
      expect(x.bridge.match(/M/g)).toHaveLength(1)
      expect(x.solid.match(/M/g)).toHaveLength(1)
    }
  })
  it('does not bridge timing, coverage or denominator gaps and marks isolated points', () => {
    const a = samples(
      coverage,
      [
        bucket(1),
        bucket(3, { ...m, ttft: { ...m.ttft, p50_ms: null }, cache_rate_denominator: 0 }),
        bucket(7)
      ],
      true
    )
    for (const k of ['lat', 'cache'] as const) {
      const x = plot(a, k, limits(a, k))
      expect(x.bridge + x.solid).toBe('')
      expect(x.dots).toHaveLength(2)
    }
    a[3].state = 'unknown'
    expect(plot(a, 'lat', [0, 10]).bridge).toBe('')
    expect(plot(a.slice(0, 3), 'lat', [0, 10]).dots).toHaveLength(1)
  })
  it('does not score insufficient samples as errors', () => {
    expect(
      measured({ ...m, request_count: 1, success_requests: 0 }, { ...h, overall: 'unknown' }, true)
    ).toMatchObject({ state: 'low', success: 0 })
  })
})

it('does not infer a quiet period while rollups are unavailable', () => {
  const v = { ...m, has_requests: false, request_count: 0 }
  expect(measured(v, h, true, coverage)).toMatchObject({ state: 'unknown', n: null })
  expect(measured(v, h, true, { ...coverage, coverage_start: stamp(0) })).toMatchObject({
    state: 'idle',
    n: 0
  })
})
