import {it,expect} from 'vitest'
import {managerLink,magpieLink,manual,endpoint} from './clients'
const base='https://example.invalid'
it.each(['claude','codex','gemini','opencode','pi','dsh','desktop'] as const)('targets %s without a real credential',tool=>{
 const link=new URL(managerLink(tool,base,'demo-id'))
 expect(link.protocol).toBe('ccswitch:')
 expect(link.searchParams.get('app')).toBe(tool==='desktop'?'claude-desktop':tool)
 expect(link.searchParams.get('apiKey')).toBe('YOUR_API_KEY')
 expect(link.searchParams.get('model')).toBe('demo-id')
})
it('sends only public provider metadata to Magpie',()=>{
 const u=new URL(magpieLink(base+'/v1'))
 expect(u.searchParams.has('apiKey')).toBe(false)
 expect(u.searchParams.get('gemini')).toBe(base+'/v1beta')
 expect(u.searchParams.get('responses')).toBe(base+'/v1')
 expect(u.searchParams.get('anthropic')).toBe(base)
})
it('avoids unsupported links and sensitive input',()=>{
 expect(managerLink('cherry',base,'test')).toBe('')
 expect(managerLink('pi',base,'')).toBe('')
 expect(endpoint('https://example.invalid/?token=demo')).toBe('')
 expect(manual('codex',base,'invalid\nvalue',true)[1]).toContain('YOUR_MODEL_ID')
})
it('does not substitute a fake model for an independent import',()=>{
 const url=new URL(managerLink('codex',base,''))
 expect(url.searchParams.get('app')).toBe('codex')
 expect(url.searchParams.has('model')).toBe(false)
 expect(managerLink('dsh',base,'')).toBe('')
 expect(new URL(magpieLink(base)).searchParams.has('app')).toBe(false)
})
