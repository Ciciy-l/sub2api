import type {UsageLog} from '@/types'
export function timing(r:UsageLog){
  const first=r.first_token_ms, total=r.duration_ms
  const valid=first!=null && total!=null && Number.isFinite(first) && Number.isFinite(total) && first>=0 && first<=total
  const tail=valid?total-first:null
  const streaming=r.request_type==='stream'||r.request_type==='ws_v2'||(!r.request_type&&r.stream)
  const text=(!r.billing_mode||r.billing_mode==='token')&&!r.image_count&&!r.image_output_tokens
  const speed=streaming && text && tail!=null && tail>0 && Number.isSafeInteger(r.output_tokens) && r.output_tokens>1
    ? (r.output_tokens-1)*1000/tail:null
  return {tail,speed,percent:valid&&total>0?100*first/total:null}
}
export function hitRate(r:UsageLog){
  const parts=[r.input_tokens,r.cache_read_tokens,r.cache_creation_tokens]
  if(!parts.every(n=>Number.isSafeInteger(n)&&n>=0))return null
  if(!r.cache_creation_tokens && [r.cache_creation_5m_tokens,r.cache_creation_30m_tokens,r.cache_creation_1h_tokens,r.cache_creation_12h_tokens].some(n=>n&&n>0))return null
  const total=parts.reduce((a,b)=>a+b,0)
  return total>0 && Number.isSafeInteger(total)?100*r.cache_read_tokens/total:null
}
export const topics=['errors','slow','billing','cache','payment','client'] as const
export type Topic=typeof topics[number]
export function safeSummary(topic:Topic,r?:UsageLog){
  const summary:Record<string,string|number>={topic:topics.includes(topic)?topic:'errors'}
  if(r)for(const key of ['duration_ms','first_token_ms','input_tokens','output_tokens','cache_read_tokens','cache_creation_tokens'] as const){
    const n=r[key]
    if(n!=null&&Number.isSafeInteger(n)&&n>=0)summary[key]=n
  }
  return JSON.stringify(summary,null,2)
}
