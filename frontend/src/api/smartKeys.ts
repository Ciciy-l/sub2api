import type { Group } from '@/types'
import { apiClient } from './client'
export type Strategy = 'cost' | 'health' | 'speed' | 'balanced' | 'custom'
export const stickyMinuteOptions = [5, 10, 15] as const
export type StickyMinutes = typeof stickyMinuteOptions[number]
export const defaultStickyMinutes: StickyMinutes = 15

export interface SmartPolicy {
  enabled: boolean
  revision: number
  primary: number
  groups: number[]
  strategy: Strategy
  max_rate: number
  allow_higher: boolean
  sticky: boolean
  sticky_minutes?: StickyMinutes
  weights: {cost: number; health: number; speed: number}
}
export interface SmartReport {
  compared: number
  savings: number | null
  shares: {group: number; count: number}[]
  recent: {time: string; group: number; status: number; model: string; reason: string; strategy: Strategy; rate: number; saving: number | null}[]
}
interface SmartResult { policy: SmartPolicy; available: boolean; report: SmartReport }
export async function smartIndex(ids: number[], signal: AbortSignal) {
  const params = new URLSearchParams()
  ids.forEach(id => params.append('id', String(id)))
  return (await apiClient.get<{available: boolean; active: Record<number, Strategy>}>('/keys/smart', { params, signal })).data
}
export async function smartDetail(id: number, policy?: SmartPolicy) {
  const route = '/keys/' + id + '/smart'
  return (policy ? await apiClient.put<SmartResult>(route, { policy }) : await apiClient.get<SmartResult>(route)).data
}

export function newSmartPolicy(primary: number): SmartPolicy {
  return { primary, enabled: true, revision: 0, groups: primary ? [primary] : [], strategy: 'cost', max_rate: 0, allow_higher: false, sticky: true, sticky_minutes: defaultStickyMinutes, weights: { cost: 35, health: 40, speed: 25 } }
}
const compatiblePlatforms = new Set(['openai','gemini','anthropic','grok','deepseek'])

// A platform may offer both subscriptions and pay-as-you-go groups.
export function creatableGroups(groups: Group[]) {
  const counts = new Map<string, number>()
  const bucket = (g: Group) => g.platform + '/' + g.subscription_type
  const active = groups.filter(g => g.status === 'active' && compatiblePlatforms.has(g.platform))
  for (const group of active) counts.set(bucket(group), (counts.get(bucket(group)) ?? 0) + 1)
  return active.filter(g => counts.get(bucket(g))! >= 2)
}

// Number inputs can temporarily contain an empty string. Never send a hidden,
// incomplete weight or cap when changing strategy or disabling a key.
export function policyPayload(p: SmartPolicy): SmartPolicy {
  if (!p.enabled) return { ...newSmartPolicy(p.primary), revision:p.revision, enabled:false, groups:[] }
  const weights = p.strategy !== 'custom' && !validWeights(p) ? newSmartPolicy(p.primary).weights : p.weights
  return { ...p, sticky_minutes: p.sticky_minutes ?? defaultStickyMinutes, groups: [...p.groups], weights: { ...weights } }
}

export function eligibleGroups(groups: Group[], id?: number | null) {
  const base = groups.find(g => g.id === id && g.status === 'active')
  if (!base || !compatiblePlatforms.has(base.platform)) return []
  return groups.filter(g => g.platform === base.platform && g.subscription_type === base.subscription_type && g.status === 'active')
}
export function validWeights(p: SmartPolicy) {
  const w = p.weights
  return [w.cost, w.health, w.speed].every(v => Number.isInteger(v) && v >= 0 && v <= 100) && w.cost + w.health + w.speed === 100
}
export function validPolicy(p: SmartPolicy, groups: Group[]) {
  if (!stickyMinuteOptions.includes(p.sticky_minutes ?? defaultStickyMinutes)) return false
  const ids = new Set(eligibleGroups(groups,p.primary).map(g => g.id))
  return p.groups.length >= 2 && p.groups.length <= 8 && p.groups.includes(p.primary) && new Set(p.groups).size === p.groups.length && p.groups.every(id => ids.has(id)) && Number.isFinite(p.max_rate) && p.max_rate >= 0 && p.max_rate <= 100000 && (p.strategy !== 'custom' || validWeights(p))
}

// The API returns at most 30 decisions for one key, newest first. The oldest
// visible decision has no predecessor, even when it reports a failover.
export function groupChanges(recent: SmartReport['recent']) {
  return recent.flatMap((entry, index) => {
    const previous = recent[index + 1]
    return previous && previous.group !== entry.group ? [{ ...entry, from: previous.group }] : []
  })
}

// Before creation the first selection supplies the required ordinary group.
// A saved key's group cannot be changed by the policy endpoint.
export function toggleCandidate(p: SmartPolicy, id: number, creating: boolean) {
  if (!creating && id === p.primary) return p
  const selected = p.groups.includes(id)
  if (!selected && p.groups.length >= 8) return p
  const groups = selected ? p.groups.filter(g => g !== id) : [...p.groups, id]
  const primary = groups.includes(p.primary) ? p.primary : (groups[0] ?? 0)
  return { ...p, groups, primary }
}
