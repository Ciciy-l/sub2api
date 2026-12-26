import type { ApiKey } from '@/types'

export type KeyTarget = { owner: number; id: number }
let pending: KeyTarget | undefined
export function handoffKey(owner: number, id: number) {
  const target = {owner, id}
  pending = target
  return () => { if (pending === target) pending = undefined }
}
export function takeKey() {
  const target = pending
  pending = undefined
  return target
}

export function usable(k: ApiKey, target: KeyTarget) {
  return k.id === target.id && k.user_id === target.owner && k.status === 'active' &&
    (!k.expires_at || Date.parse(k.expires_at) > Date.now()) &&
    !(k.quota > 0 && k.quota_used >= k.quota)
}
export function metadata(k: ApiKey, target: KeyTarget) {
  if (!usable(k,target) || !k.group || !k.group_id || k.group.id !== k.group_id || k.group.status === 'inactive') return
  const {id,name,platform,claude_code_only,allow_messages_dispatch} = k.group
  return {id:k.id,name:k.name,group:{id,name,platform,claude_code_only,allow_messages_dispatch}}
}
