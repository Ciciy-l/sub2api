import { shallowRef } from 'vue'
import { resolveCcSwitchImportConfig } from '@/utils/ccswitchImport'

export const tools = {
  claude: ['Claude Code','Messages','https://code.claude.com/docs/en/settings'],
  codex: ['Codex','Responses','https://developers.openai.com/codex/config-reference/'],
  gemini: ['Gemini CLI','Gemini','https://github.com/google-gemini/gemini-cli/blob/main/docs/get-started/configuration.md'],
  opencode: ['OpenCode','Chat Completions','https://opencode.ai/docs/providers/'],
  cherry: ['Cherry Studio','Chat Completions','https://docs.cherry-ai.com/'],
  pi: ['Pi','Chat Completions','https://github.com/badlogic/pi-mono/blob/main/packages/coding-agent/docs/models.md'],
  dsh: ['DeepSeek Harness','Chat Completions','https://github.com/deepseek-ai/DeepSeek-Harness'],
  desktop: ['Claude Desktop','Messages','https://claude.com/download'],
  magpie: ['magpie','Provider','https://api.binzzz.xyz/connect/magpie']
} as const
export type Client = keyof typeof tools
export const selection = shallowRef<{model:string; group:string; platform:string; client?:Client; ws?:boolean; owner?:number}>()
export function endpoint(raw:string) {
  try {
    const u=new URL(raw)
    if (u.username || u.password || u.search || u.hash || !/^https?:$/.test(u.protocol)) return ''
    if (u.protocol==='http:' && !['localhost','127.0.0.1','[::1]'].includes(u.hostname)) return ''
    if (!/^\/[a-zA-Z0-9._/-]*$/.test(u.pathname) || /sk-/i.test(u.pathname)) return ''
    return u.href.replace(/\/+$/,'').replace(/\/v1(beta)?$/,'')
  } catch { return '' }
}
export function safeModel(name:string) {
  return /^[a-z0-9][\w.:/-]{0,150}$/i.test(name) && !/^sk-/i.test(name) ? name : ''
}
export function manual(tool:Client,root:string,name:string,windows:boolean,ws=false) {
  const model=safeModel(name)||'YOUR_MODEL_ID', v1=root+'/v1'
  const env=(k:string,v:string)=> (windows?'$env:':'export ')+k+"='"+v+"'"
  const key='YOUR_API_KEY'
  const json=(obj:unknown)=>JSON.stringify(obj,null,2)
  switch(tool){
    case 'codex': return ['~/.codex/config.toml', ['model_provider = "leyia"','model = '+JSON.stringify(model),'','[model_providers.leyia]','name = "Leyia"','base_url = '+JSON.stringify(v1),'wire_api = "responses"','env_key = "LEYIA_API_KEY"','supports_websockets = '+ws].join('\n'),env('LEYIA_API_KEY',key)+'\ncodex']
    case 'claude':return ['~/.claude/settings.json',json({env:{ANTHROPIC_BASE_URL:root,ANTHROPIC_AUTH_TOKEN:key,ANTHROPIC_MODEL:model}}),'claude']
    case 'gemini':return ['~/.gemini/.env','GOOGLE_GEMINI_BASE_URL='+root+'\nGEMINI_API_KEY='+key+'\nGEMINI_MODEL='+model,'gemini']
    case 'opencode':return ['~/.config/opencode/opencode.json',json({provider:{leyia:{npm:'@ai-sdk/openai-compatible',name:'Leyia',options:{baseURL:v1,apiKey:'{env:LEYIA_API_KEY}'},models:{[model]:{name:model}}}}}),env('LEYIA_API_KEY',key)+'\nopencode']
    case 'pi':return ['~/.pi/agent/models.json',json({providers:{leyia:{baseUrl:v1,api:'openai-completions',apiKey:'LEYIA_API_KEY',models:[{id:model,name:model}]}}}),env('LEYIA_API_KEY',key)+'\npi']
    default:return ['Provider', ['Endpoint  '+(['desktop','magpie'].includes(tool)?root:v1),'Model     '+model,'API Key   '+key].join('\n'), '']
  }
}
export function managerLink(client:Client,root:string,model:string){
  if (!endpoint(root)||(model && !safeModel(model))||(!model && ['pi','dsh'].includes(client))||client==='magpie'||client==='cherry') return ''
  const config=resolveCcSwitchImportConfig('composite',client==='codex'?'codex-http':client==='gemini'?'gemini':'claude',endpoint(root))
  const params=new URLSearchParams({resource:'provider',app:client==='desktop'?'claude-desktop':client,name:'Leyia',homepage:endpoint(root),endpoint:config.endpoint+(['pi','opencode','dsh'].includes(client)?'/v1':''),apiKey:'YOUR_API_KEY',enabled:'false'})
  if (model) params.set('model',model)
  return 'ccswitch://v1/import?'+params.toString()
}

// Magpie imports the provider once. Its public link does not specify an agent or model.
export function magpieLink(raw:string) {
  const base=endpoint(raw)
  if(!base)return ''
  return 'magpie://import?'+new URLSearchParams({name:'Leyia',id:'leyia-'+new URL(base).hostname.replace(/\./g,'-'),chat:base+'/v1',responses:base+'/v1',anthropic:base,gemini:base+'/v1beta',website:location.origin,keys:location.origin+'/keys'}).toString()
}
