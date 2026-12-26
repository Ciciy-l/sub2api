<template>
  <section class="key-setup">
    <header class="flex flex-wrap items-center gap-3">
      <label class="min-w-0">
        <select class="input max-w-full" :value="current" :aria-label="t('nav.apiKeys')" @change="select(Number(($event.target as HTMLSelectElement).value))">
          <option v-if="!options.has(current)" :value="current" disabled>{{ tr('正在核对密钥','Checking key') }}</option>
          <option v-for="item in options.values()" :key="item.id" :value="item.id">{{ item.name }} · {{ item.group.name }} · #{{ item.id }}</option>
        </select>
      </label>
      <button v-if="more" class="text-sm" :disabled="loading" @click="loadMore">{{ tr('更多密钥','More keys') }}</button>
      <button class="btn btn-secondary" :disabled="!active || copying" @click="copy">{{ tr('复制密钥','Copy key') }}</button>
      <button class="ml-auto text-sm" @click="emit('exit')">{{ tr('全部接入教程','All guides') }} →</button>
    </header>
    <p v-if="error" role="alert" class="my-3">{{ tr('密钥或分组已不可用，或读取失败。','Key or group unavailable, or loading failed.') }} <button @click="select(current)">{{tr('重试','Retry')}}</button> · <router-link to="/keys">{{t('nav.apiKeys')}}</router-link></p>
    <template v-if="active && root">
      <p class="my-3 text-sm text-gray-500">{{ tr('模板使用 YOUR_API_KEY，请在本机替换。','Replace YOUR_API_KEY locally.') }}</p>
      <UseKeyModal :key="active.id" embedded show api-key="YOUR_API_KEY" :base-url="root" :platform="active.group.platform" :claude-code-only="active.group.claude_code_only" :allow-messages-dispatch="active.group.allow_messages_dispatch">
        <template #actions="{client}">
          <div class="flex flex-wrap items-center gap-3">
            <h2>{{client==='grok'?'Grok CLI':client==='codex-ws'?'Codex WS':client==='codex'?'Codex HTTP':client==='claude'?'Claude Code':client==='opencode'?'OpenCode':client==='gemini'?'Gemini CLI':'System One'}}</h2>
            <a v-if="link(client)" class="btn btn-primary" :href="link(client)" @click="attempted=true">{{tr('导入到','Open')}} {{mag?'Magpie':'CC Switch'}} ↗</a>
            <span v-else class="text-sm">{{tr('请按下方步骤手动配置','Use manual setup below')}}</span>
          </div>
          <p v-if="attempted" role="status">{{tr('已请求打开应用。若未打开，请手动配置。','Launch requested. If unavailable, use manual setup.')}}</p>
        </template>
      </UseKeyModal>
      <router-link v-if="!auth.isSimpleMode" class="btn btn-secondary mt-4" to="/usage">{{tr('查看请求记录','View usage')}} →</router-link>
    </template>
    <p v-else-if="active">{{tr('请核对 API 地址','Check the API endpoint')}}</p>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import { keysAPI } from '@/api/keys'
import { useClipboard } from '@/composables/useClipboard'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'
import { endpoint, magpieLink, managerLink } from './clients'
import { metadata, type KeyTarget } from './keyContext'
import { buildCcSwitchImportDeeplink, CC_SWITCH_USAGE_SCRIPT } from '@/utils/ccswitchImport'
const props = defineProps<{target: KeyTarget; mag:boolean}>()
const emit = defineEmits<{exit:[]}>()
const {locale,t}=useI18n(), tr=(zh:string,en:string)=>locale.value==='zh'?zh:en
const auth=useAuthStore(), app=useAppStore(), {copyToClipboard}=useClipboard()
const root=computed(()=>endpoint(app.apiBaseUrl||location.origin))
type Choice=NonNullable<ReturnType<typeof metadata>>
const current=ref(props.target.id), active=ref<Choice>(), options=ref(new Map<number,Choice>())
const more=ref(true), loading=ref(false), error=ref(false), copying=ref(false), attempted=ref(false)
let page=0, seq=0, disposed=false
const owner=props.target.owner
const valid=()=>!disposed && auth.isAuthenticated && auth.user?.id===owner
onBeforeUnmount(()=>{disposed=true})
watch(()=>props.mag,()=>{attempted.value=false})
async function select(id:number){
  const request=++seq
  current.value=id; active.value=undefined; error.value=false; attempted.value=false
  try {
    if(!valid())throw Error()
    const item=metadata(await keysAPI.getById(id),{owner,id})
    if(!item||!valid())throw Error()
    if(request!==seq)return
    options.value.set(id,item);active.value=item
  }catch{if(request===seq)error.value=true}
}
async function loadMore(){
  if(!valid()||loading.value)return
  loading.value=true
  try {
    const list=await keysAPI.list(page+1,100,{status:'active'})
    if(!valid())return
    for(const k of list.items){
      const item=metadata(k,{id:k.id,owner})
      if(item && k.id!==current.value)options.value.set(k.id,item)
    }
    page++;more.value=page<list.pages
  }catch{app.showError(t('keys.failedToLoad'))}finally{loading.value=false}
}
async function copy(){
  if(!active.value||!valid()||copying.value)return
  copying.value=true
  const request=seq,id=current.value
  try{
    const k=await keysAPI.getById(id)
    if(!valid()||seq!==request)return
    const item=metadata(k,{owner,id})
    if(!item||item.group.id!==active.value?.group.id||!k.key)throw Error()
    await copyToClipboard(k.key)
  }catch{if(seq===request){active.value=undefined;error.value=true}}finally{copying.value=false}
}
function link(client:string){
  const g=active.value?.group
  if(!g||!root.value||client==='systemone')return ''
  const base=root.value+(g.platform==='antigravity'?'/antigravity':'')
  if(props.mag)return magpieLink(base)
  if(app.cachedPublicSettings?.hide_ccs_import_button)return ''
  if(client==='codex'||client==='codex-ws'||client==='grok'){
    if(client!=='grok' && !['openai','composite'].includes(g.platform))return ''
    return buildCcSwitchImportDeeplink({baseUrl:root.value,platform:g.platform,clientType:client==='codex-ws'?'codex-websocket':client==='grok'?'claude':'codex-http',providerName:'Leyia',apiKey:'YOUR_API_KEY',usageScript:CC_SWITCH_USAGE_SCRIPT})
  }
  if(client==='opencode' && ['gemini','antigravity'].includes(g.platform))return ''
  return client==='opencode'||client==='claude'||client==='gemini'?managerLink(client,base,''):''
}
void select(current.value)
void loadMore()
</script>
<style scoped>
.key-setup { max-width: 1000px; margin-inline:auto; overflow-wrap:anywhere }
.key-setup label {max-width:100%}
.key-setup header button:not(.btn), .key-setup p button {color:var(--leyia-accent)}
</style>
