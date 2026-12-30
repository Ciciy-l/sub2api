import type {
  MonitorMetric,
  MonitorHealth,
  MonitorCoverage,
  MonitorMatrixBucket
} from '@/api/channelMonitorV2'
import { coverageStarts } from './pulseGrid'
export type Field = 'n' | 'lat' | 'success' | 'cache'
export type Signal = 'healthy' | 'critical' | 'warning' | 'idle' | 'low' | 'unknown'
export interface Measurement {
  state: Signal
  n: number | null
  lat: number | null
  success: number | null
  cache: number | null
}
const valid = (v?: number | null): v is number => typeof v === 'number' && Number.isFinite(v) && v >= 0
const rate = (v?: number) => (valid(v) && v <= 1 ? v * 100 : null)
export function empty(state: 'idle' | 'unknown', admin: boolean): Measurement {
  return { state, n: state === 'idle' && admin ? 0 : null, lat: null, success: null, cache: null }
}
export function measured(
  m: MonitorMetric,
  h: MonitorHealth,
  admin: boolean,
  coverage?: MonitorCoverage
): Measurement {
  // Absolute counters are always redacted on the user route. Older servers cannot disambiguate every zero.
  const present =
    m.has_requests ??
    (m.request_count > 0 ||
    valid(m.ttft?.p50_ms) ||
    valid(m.duration?.p50_ms) ||
    m.error_rate > 0 ||
    m.cache_rate > 0 ||
    h.score != null ||
    h.overall !== 'unknown'
      ? true
      : admin && m.request_count === 0
        ? false
        : undefined)
  if (!present) {
    const observed =
      !coverage ||
      (Date.parse(coverage.coverage_start) >= 0 &&
        Date.parse(coverage.coverage_start) <= Date.parse(coverage.requested_start) &&
        Date.parse(coverage.data_through) > Date.parse(coverage.requested_start))
    return empty(present === false && observed ? 'idle' : 'unknown', admin)
  }
  const n = admin && valid(m.request_count) && m.request_count > 0 ? m.request_count : null
  const success =
    n != null && valid(m.success_requests)
      ? rate(m.success_requests / n)
      : m.success_rate != null
        ? rate(m.success_rate)
        : valid(m.error_rate)
          ? rate(1 - m.error_rate)
          : null
  const cache =
    m.cache_rate_denominator > 0 && valid(m.cache_rate_numerator)
      ? rate(m.cache_rate_numerator / m.cache_rate_denominator)
      : m.has_cache_sample === true || (m.has_cache_sample == null && m.cache_rate > 0)
        ? rate(m.cache_rate)
        : null
  const lat = valid(m.ttft?.p50_ms) ? m.ttft.p50_ms / 1000 : null
  const state =
    h.overall === 'unknown' && h.score == null && (n == null || n < h.minimum_sample) ? 'low' : h.overall
  return { n, lat, success, cache, state }
}
export function samples(c: MonitorCoverage, buckets: MonitorMatrixBucket[], admin: boolean) {
  const available = Date.parse(c.coverage_start),
    through = Date.parse(c.data_through),
    step = c.bucket_seconds * 1000
  const values = new Map(buckets.map((b) => [Date.parse(b.bucket_start), b]))
  return coverageStarts(c).map((start) => {
    const at = Date.parse(start)
    const b = values.get(at)
    // SQL returns sparse rows. Only a fully covered empty interval proves there was no traffic.
    const covered = available >= 0 && available <= at && through >= at + step
    const item = b ? measured(b.metrics, b.health, admin) : empty(covered ? 'idle' : 'unknown', admin)
    if (!covered && item.state === 'idle') return { ...empty('unknown', admin), at }
    return { ...item, at }
  })
}
export function limits(series: Measurement[], key: Field, mini = false) {
  const v = series.flatMap((x) => x[key] ?? [])
  const min = v.reduce((a, b) => Math.min(a, b), Infinity),
    max = v.reduce((a, b) => Math.max(a, b), 0)
  if (mini) return [key === 'n' ? 0 : Math.min(min, max), max]
  if (key === 'lat') return [0, Math.max(1, Math.ceil(max / 5) * 5)]
  return [Math.floor(Math.min(key === 'success' ? 95 : 80, min) / 5) * 5, 100]
}
export function plot(points: Measurement[], key: Field, scale: number[]) {
  const [lo, hi] = scale,
    lines: string[] = [],
    bridges: string[] = [],
    dots: { x: number; y: number; i: number }[] = []
  let previous = -1
  points.forEach((p, i) => {
    const v = p[key]
    if (v == null) {
      if (p.state !== 'idle') previous = -1
      return
    }
    const x = (100 * (i + 0.5)) / points.length,
      y = hi === lo ? 50 : 90 - (80 * (v - lo)) / (hi - lo)
    if (previous >= 0) {
      const last = dots[dots.length - 1]
      ;(previous === i - 1 ? lines : bridges).push(`M${last.x} ${last.y}L${x} ${y}`)
    }
    dots.push({ x, y, i })
    previous = i
  })
  return { dots, solid: lines.join(' '), bridge: bridges.join(' ') }
}
export const fmt = (v: number | null | undefined, d = 0) =>
  valid(v) ? v.toLocaleString('en-US', { minimumFractionDigits: d, maximumFractionDigits: d }) : '—'
export const display = (a: Measurement, k: Field) =>
  a[k] == null
    ? '—'
    : k === 'n'
      ? fmt(a.n)
      : k === 'lat'
        ? fmt(a.lat, 1) + 's'
        : fmt(a[k], k === 'success' ? 2 : 1) + '%'
export const seconds = (v: number | null | undefined) => (valid(v) ? fmt(v / 1000, 1) + 's' : '—')
export const tones = {
  healthy: 'var(--ok)',
  critical: 'var(--bad)',
  warning: 'var(--warn)',
  idle: 'var(--hint)',
  low: 'var(--flat)',
  unknown: 'var(--mut)'
}
export const stateLabel = (s: Signal, zh: boolean) =>
  ({
    healthy: ['正常', 'Healthy'],
    critical: ['异常', 'Critical'],
    warning: ['波动', 'Warning'],
    low: ['样本不足', 'Few samples'],
    idle: ['无流量', 'Idle'],
    unknown: ['数据不可用', 'Unavailable']
  })[s]?.[zh ? 0 : 1] || '—'
