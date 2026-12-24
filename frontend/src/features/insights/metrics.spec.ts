import {describe,it,expect} from 'vitest'
import type {UsageLog} from '@/types'
import {timing,hitRate,safeSummary} from './metrics'
const r={first_token_ms:500,duration_ms:2500,output_tokens:101,request_type:'stream',input_tokens:100,cache_read_tokens:60,cache_creation_tokens:40} as UsageLog
describe('request evidence',()=>{
 it('separates timing and avoids double counting cache',()=>{
  expect(timing(r)).toEqual({tail:2000,speed:50,percent:20})
  expect(hitRate({...r,cache_creation_5m_tokens:40})).toBe(30)
  expect(hitRate({...r,cache_creation_tokens:0,cache_creation_5m_tokens:40})).toBeNull()
  expect(hitRate({...r,cache_read_tokens:0})).toBe(0)
 })
 it.each([{first_token_ms:null},{duration_ms:500},{duration_ms:250},{image_count:1},{billing_mode:'per_request'},{output_tokens:1},{output_tokens:0},{request_type:'sync'}])('hides unsupported speed %o',patch=>{
  expect(timing({...r,...patch} as UsageLog).speed).toBeNull()
 })
 it('copies only explicitly listed counters',()=>{
  const info=JSON.parse(safeSummary('slow',{...r,model:'private',request_id:'private',user_agent:'private',ip_address:'private',input_tokens:NaN}))
  expect(Object.keys(info).sort()).toEqual(['cache_creation_tokens','cache_read_tokens','duration_ms','first_token_ms','output_tokens','topic'])
 })
})
