import type {
  MonitorCoverage,
  MonitorDimensions,
  MonitorFilter,
  MonitorMatrixRow,
  MonitorErrorRow,
  MonitorModelRow
} from '@/api/channelMonitorV2'

/** Never let an aggregate or a missing group ID turn into an unscoped admin query. */
export function channelFilter(row: MonitorMatrixRow, filter: MonitorFilter): MonitorFilter | null {
  const id = row.group_id
  if (!id || id <= 0 || !Number.isSafeInteger(id) || !row.platform?.trim() || !row.metrics.request_count)
    return null
  if (filter.groupIds.length && !filter.groupIds.includes(id)) return null
  if (filter.platforms.length && !filter.platforms.includes(row.platform)) return null
  return { range: filter.range, platforms: [row.platform], groupIds: [id], models: [...filter.models] }
}

// A request started on either side of a bucket boundary can refer to a different window.
export function sameWindow(a: MonitorCoverage, b: MonitorCoverage) {
  return (
    a.bucket_seconds === b.bucket_seconds &&
    Date.parse(a.requested_start) === Date.parse(b.requested_start) &&
    (!a.requested_end || !b.requested_end || Date.parse(a.requested_end) === Date.parse(b.requested_end))
  )
}

function selected(filter: MonitorFilter, row: { platform?: string; model?: string }) {
  return (
    row.platform === filter.platforms[0] &&
    !!row.model &&
    (!filter.models.length || filter.models.includes(row.model))
  )
}

export function activeModels(items: MonitorModelRow[], filter: MonitorFilter) {
  // getModels also returns every configured model as a zero-volume placeholder.
  return items.filter((item) => selected(filter, item) && item.metrics.request_count > 0)
}

// An upstream message may contain a URL, user input or an authorization header even after
// server redaction. Keep only recognised, non-identifying diagnostic phrases in the view model.
const diagnosticPhrase =
  /(?:upstream |gateway |request |connection )?(?:request timed out|timeout|timed out|deadline exceeded|rate limit(?: exceeded| reached)?|too many requests|service unavailable|bad gateway|internal server error|connection reset by peer|connection refused|unexpected eof|invalid api key|client cancel(?:led|ed)|context canceled|insufficient quota|overloaded|capacity exceeded|model not found|authentication failed)|(?:上游|网关|请求|连接)?(?:请求超时|超时|服务不可用|请求过于频繁|连接失败|连接被重置|限流|余额不足|认证失败|模型不可用)/i
export function diagnosticMessage(value?: string) {
  return value?.match(diagnosticPhrase)?.[0] ?? ''
}
export function errorBreakdown(items: MonitorErrorRow[], filter: MonitorFilter, failures: number) {
  if (!failures) return []
  return items
    .filter((item) => item.count > 0)
    .map((item) => ({
      category: item.category,
      count: item.count,
      ignored: item.ignored,
      // The existing rate divides by classified errors only. The denominator here is all failures.
      share: (100 * item.count) / failures,
      samples: (item.details ?? [])
        .filter((sample) => selected(filter, sample) && sample.count > 0)
        .map((sample) => ({
          platform: sample.platform,
          model: sample.model,
          count: sample.count,
          http: sample.status_code,
          upstream: sample.upstream_status_code,
          message: diagnosticMessage(sample.message)
        }))
    }))
    .sort((a, b) => b.count - a.count || Number(a.ignored) - Number(b.ignored))
}

// The current dimensions endpoint can emit platform + NUL + display model.
// All statistics endpoints compare the plain display model and take platform separately.
export function modelName(value: string) {
  return value.slice(value.lastIndexOf('\u0000') + 1)
}
export function modelChoices(items: MonitorDimensions['models'], platforms: Set<string>, other: string) {
  const choices = new Map<string, { label: string; providers: Set<string> }>()
  for (const item of items) {
    if (item.platform && platforms.size && !platforms.has(item.platform)) continue
    const value = modelName(item.value)
    if (!value) continue
    const label = value === '__other__' ? other : modelName(item.label || value)
    const entry = choices.get(value) ?? { label, providers: new Set<string>() }
    if (item.platform) entry.providers.add(item.platform)
    choices.set(value, entry)
  }
  return Array.from(choices, ([value, entry]) => ({
    value,
    label: entry.providers.size ? [...entry.providers].sort().join(' + ') + ' / ' + entry.label : entry.label
  }))
}
