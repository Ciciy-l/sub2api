import { it, expect } from 'vitest'
import type { ApiKey } from '@/types'
import { handoffKey, takeKey, metadata } from './keyContext'
const target={owner:7,id:121}
const row={id:121,user_id:7,name:'same',key:'synthetic-marker',group_id:2,group:{id:2,name:'Grok',platform:'grok',status:'active'},status:'active'} as ApiKey
it('takes only an owner and id once, including superseded and canceled navigation',()=>{
  const clear=handoffKey(7,3)
  handoffKey(7,121);clear()
  expect(takeKey()).toEqual(target)
  expect(takeKey()).toBeUndefined()
  handoffKey(7,121)()
  expect(takeKey()).toBeUndefined()
})
it('projects only display metadata without the key',()=>{
  const item=metadata(row,target)
  expect(item?.group.platform).toBe('grok')
  expect(JSON.stringify(item)).not.toContain('synthetic-marker')
})
it.each([{id:3},{user_id:9},{status:'inactive'},{group_id:8},{group:null},{expires_at:'2000-01-01'},{quota:20,quota_used:20}])('rejects unusable or mismatched rows %o',patch=>{
  expect(metadata({...row,...patch} as ApiKey,target)).toBeUndefined()
})
