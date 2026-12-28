import { apiClient } from './client'
export type Strategy = 'cost' | 'health' | 'speed' | 'balanced' | 'custom'
export interface SmartPolicy {
  enabled: boolean
  revision: number
  primary: number
  groups: number[]
  strategy: Strategy
  max_rate: number
  allow_higher: boolean
  sticky: boolean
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
  return { primary, enabled: true, revision: 0, groups: [primary], strategy: 'cost', max_rate: 0, allow_higher: false, sticky: true, weights: { cost: 35, health: 40, speed: 25 } }
}
export function eligibleGroups(groups: import('@/types').Group[], id?: number | null) {
  const base = groups.find(g => g.id === id && g.status === 'active')
  if (!base || !['openai','gemini','anthropic','grok','deepseek'].includes(base.platform)) return []
  return groups.filter(g => g.platform === base.platform && g.subscription_type === base.subscription_type && g.status === 'active')
}
export function validWeights(p: SmartPolicy) {
  const w = p.weights
  return [w.cost, w.health, w.speed].every(v => Number.isInteger(v) && v >= 0 && v <= 100) && w.cost + w.health + w.speed === 100
}
export function validPolicy(p: SmartPolicy, groups: import('@/types').Group[]) {
  const ids = new Set(eligibleGroups(groups,p.primary).map(g => g.id))
  return p.groups.length >= 2 && p.groups.length <= 8 && p.groups.includes(p.primary) && new Set(p.groups).size === p.groups.length && p.groups.every(id => ids.has(id)) && Number.isFinite(p.max_rate) && p.max_rate >= 0 && p.max_rate <= 100000 && (p.strategy !== 'custom' || validWeights(p))
}
