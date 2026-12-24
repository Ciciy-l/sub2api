<template>
  <section class="import-box">
    <header><a :href="mag?'https://usemagpie.ai/#get':'https://ccswitch.io/zh/'" rel="noreferrer" target="_blank">{{tr('下载安装','Download')}} ↗</a></header>
    <p>{{mag?tr('添加共享服务商，应用与模型在 Magpie 中选择。','Add one provider. Select the app and model locally.'):tr('在 CC Switch 添加配置，备份后再启用。','Add a provider template for this tool. Back up settings before enabling.') }}</p>
    <div v-if="!mag && !tool" class="target-choice">
      <label>{{tr('目标应用','Target app')}}
        <select v-model="chosen" aria-label="Target app">
          <option value="" disabled>{{tr('选择应用','Choose an app')}}</option>
          <option v-for="app in apps" :key="app" :value="app">{{tools[app][0]}}</option>
        </select>
      </label>
    </div>
    <p v-if="needsModel && !model">{{tr('请从模型广场选择模型，再返回导入。','Select a model in the catalog before importing.')}}</p>
    <div class="target"><code>{{target || '—'}}</code></div>
    <div class="actions">
      <a v-if="link" class="btn btn-primary" :href="link" @click="attempted=true">{{tr('导入到','Open')}} {{mag?'Magpie':'CC Switch'}} ↗</a>
      <button v-else-if="!mag && (!client || (needsModel && !model))" disabled class="btn btn-primary opacity-50">{{tr('导入到 CC Switch','Open CC Switch')}}</button>
      <span v-else>{{tr('未找到匹配的导入协议，请使用手动配置。','Use manual setup for this tool.')}}</span>
      <router-link v-if="!auth.isAuthenticated" class="btn btn-secondary" to="/login">{{tr('登录管理密钥','Sign in to manage keys')}}</router-link>
    </div>
    <p>{{tr('导入后在本机填写密钥。浏览器询问时请核对应用名称。','Import first, paste the key locally. Verify the app name in the browser prompt. No real key is sent.')}}</p>
    <div v-if="auth.isAuthenticated" class="picker">
      <select aria-label="Key" v-model="id"><option :value="0">{{tr('选择已有密钥','Select key')}}</option><option v-for="k in keys" :key="k.id" :value="k.id">{{ k.name }} · {{k.group}}</option></select>
      <router-link to="/keys">{{tr('本机取用密钥','Manage keys')}} ↗</router-link>
      <button class="btn btn-secondary" @click="creating=!creating">{{creating?tr('取消','Cancel'):tr('新建密钥','New key')}}</button>
      <form v-if="creating" @submit.prevent="create">
        <input v-model.trim="name" class="input" maxlength="64" required :placeholder="tr('密钥名称','Key name')" />
        <select v-model="group" required><option value="" disabled>{{tr('选择授权分组','Select group')}}</option><option v-for="g in groups" :key="g.id" :value="g.id">{{g.name}}</option></select>
        <button :disabled="busy||!name||!group" class="btn btn-secondary">{{tr('确认创建','Confirm creation')}}</button>
      </form>
      <p v-if="id">{{tr('已选分组','Selected group')}} {{keys.find(k=>k.id===id)?.group}} · {{tr('仅供核对，不会传出密钥。','For reference only. The key stays local.')}}</p>
      <p role="status">{{notice}}</p>
    </div>
    <p v-if="attempted" role="status">{{tr('浏览器已接到打开请求。未安装、取消或未唤起？请下载应用，或选择工具教程手动配置。','Launch requested. If cancelled or unavailable, install the app or choose a tool guide.')}}</p>
  </section>
</template>
<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAuthStore} from '@/stores/auth'
import {keysAPI} from '@/api/keys'
import groupsAPI from '@/api/groups'
import {tools,managerLink,magpieLink,type Client} from './clients'
const props=defineProps<{tool?:Client;mag:boolean;root:string;model:string}>()
const auth=useAuthStore(),{locale}=useI18n(),tr=(a:string,b:string)=>locale.value==='zh'?a:b
const apps = ['claude','desktop','codex','gemini','opencode','pi','dsh'] as const
const chosen = ref<Client|''>('')
const client = computed(()=>props.tool || chosen.value)
const needsModel = computed(()=>!props.mag && (client.value==='pi'||client.value==='dsh'))
const link = computed(()=>{
  if (props.mag) return magpieLink(props.root)
  if (!client.value || (needsModel.value && !props.model)) return ''
  return managerLink(client.value,props.root,props.model)
})
const target=computed(()=>props.mag||!link.value?props.root:new URL(link.value).searchParams.get('endpoint'))
const creating=ref(false),busy=ref(false),attempted=ref(false),id=ref(0),group=ref<number|''>(''),name=ref(''),notice=ref('')
const keys=ref<{name:string;id:number;group:string}[]>([]),groups=ref<{name:string;id:number}[]>([])
watch(link,()=>attempted.value=false)
watch(()=>auth.isAuthenticated,loggedIn=>{if(loggedIn)void load()},{immediate:true})
async function load(){
 try{
 const [page,list]=await Promise.all([keysAPI.list(1,100,{status:'active'}),groupsAPI.getAvailable()])
 groups.value=list.map(g=>({id:g.id,name:g.name}))
 keys.value=page.items.map(k=>({id:k.id,name:k.name,group:k.group?.name||list.find(g=>g.id===k.group_id)?.name||'—'}))
 }catch{notice.value=tr('读取失败，请前往密钥页。','Please use the Keys page.')}
}
async function create(){
 if(!group.value||!name.value||busy.value)return
 busy.value=true
 try{
 const k=await keysAPI.create(name.value,group.value)
 keys.value.push({id:k.id,name:k.name,group:groups.value.find(g=>g.id===group.value)?.name||'—'})
 id.value=k.id;creating.value=false;notice.value=tr('已创建。点击上方导入，随后在本机填入密钥。','Key created. Import above, then paste the key locally.')
 }catch{notice.value=tr('创建未确认，请在密钥页核对。','Check the Keys page before retrying.')}
 finally{busy.value=false}
}
</script>
<style scoped>
.import-box{padding:12px 0 10px}header,.actions,.target,.picker,form{display:flex;align-items:center;flex-wrap:wrap;gap:10px}header{float:right;margin-left:12px;font-size:13px}.target{justify-content:space-between}p{font-size:13px;color:var(--leyia-quiet);margin:9px 0;line-height:1.6}a:not(.btn){color:var(--leyia-accent)}.target{margin:15px 0;overflow-wrap:anywhere;font-size:13px}.picker{border-top:1px solid var(--leyia-rule);padding-top:12px}.target-choice label{display:flex;align-items:center;gap:12px;font-size:14px}.target-choice select,.picker select{max-width:100%;background:var(--leyia-surface);padding:9px;border:1px solid var(--leyia-rule);border-radius:8px}
</style>
