<template>
  <component :is="auth.isAuthenticated?AppLayout:'div'">
    <PlazaNavBar v-if="!auth.isAuthenticated" />
    <div class="connect">
      <h1 v-if="!auth.isAuthenticated">{{ t('nav.connect') }}</h1>
      <header class="manager-line">
        <nav class="managers" aria-label="CC Switch / Magpie">
          <router-link v-for="m in ['cc-switch','magpie']" :key="m" :to="'/connect/'+m" :aria-current="mag===(m==='magpie')?'page':undefined" :class="{picked:mag===(m==='magpie')}">{{m==='magpie'?'Magpie':'CC Switch'}}</router-link>
        </nav>
        <div class="guide-links">
          <router-link to="/help">{{ t('nav.helpDesk') }}</router-link>
          <router-link v-if="plaza" to="/model-plaza">{{ t('nav.modelPlaza') }} ↗</router-link>
        </div>
      </header>
      <KeySetup v-if="keyTarget" :target="keyTarget" :mag="mag" @exit="keyTarget=undefined" />
      <div v-else class="guide-grid">
        <nav class="tools">
          <button class="independent" :aria-pressed="!tool" @click="tool=undefined"><Icon name="grid" size="sm" />{{tr('独立导入','Direct import')}}</button>
          <span class="guide-label">{{tr('工具教程','Tool guides')}}</span>
          <button v-for="(info,id) in tools" v-show="id!=='magpie'" :key="id" :aria-pressed="tool===id" @click="tool=id"><Icon :name="id==='desktop'||id==='cherry'?'cpu':'terminal'" size="sm" />{{ info[0] }}</button></nav>
        <section class="space-y-4 min-w-0">
          <article class="setup"><header><h2>{{ tool ? tools[tool][0] : mag ? 'Magpie' : 'CC Switch' }}</h2>
            <button v-if="tool" class="back-link" @click="tool=undefined">← {{tr('独立导入','Direct import')}}</button></header>
            <p v-if="selected?.group" class="chosen">{{[selected.group, selected.model].filter(Boolean).join(' · ')}}</p>
            <ImportActions :key="auth.user?.id??'guest'" :mag="mag" :tool="tool" :root="root" :model="selected?.model||''" />
            <details v-if="tool" :key="tool" :open="tool==='cherry'"><summary>{{tr('手动配置与安装步骤','Manual setup and installation')}}</summary>
            <select v-model="os" class="input" aria-label="OS"><option>macOS</option><option>Windows</option><option>Linux</option></select>
            <p>{{ tips[tool] }}</p>
            <a :href="tools[tool][2]" target="_blank" rel="noopener noreferrer">{{ tr('查看安装与使用说明','Installation and usage') }} ↗</a>
            <h3>01&#x3000;{{ tr('核对模型与端点','Check model and endpoint') }}</h3>
            <div class="pair"><span>{{ selected?.model || 'YOUR_MODEL_ID' }} · {{ selected?.group || tr('按密钥所属分组','Key group') }}</span></div>
            <p>{{ tr('请核对密钥分组是否支持该模型和协议。这里只生成模板，不验证权限。','Verify group and protocol access. Templates do not verify access.') }}</p>
            <div class="pair"><code>{{ address || '—' }}</code><button :disabled="!root" @click="copyToClipboard(address)">{{ tr('复制地址','Copy URL') }}</button></div>
            <h3>02&#x3000;{{ tr('配置客户端','Configure client') }}</h3>
            <p>{{ tr('先备份，再合并所需字段。仅在本机替换占位符，切勿提交含密钥的文件。','Back up and merge only required fields. Replace placeholders locally. Never commit secrets.') }}</p>
            <div class="pair"><router-link :to="auth.isAuthenticated?'/keys':'/login'">{{ auth.isAuthenticated?t('nav.apiKeys'):t('home.login') }} ↗</router-link></div>
            <template v-if="root"><div class="pair"><code>{{ path }}</code><button @click="copyToClipboard(config[1])">{{ tr('复制模板','Copy template') }}</button></div><pre>{{ config[1] }}</pre></template>
            <p v-else>{{ tr('请联系管理员确认 API 地址。','Contact the administrator to verify the endpoint.') }}</p>
            <h3>03&#x3000;{{ tr('发送测试消息','Send a test message') }}</h3>
            <pre v-if="config[2] && root">{{ config[2] }}</pre>
            </details>
            <p>{{ tr('配置后发送测试消息，再按时间和模型核对记录。调用可能产生费用。','Restart the client, select the model and send a short greeting. Usage may be billed. Match the time and model in logs after processing.') }}</p>
            <router-link v-if="!auth.isSimpleMode" class="btn btn-secondary" :to="auth.isAuthenticated?'/usage':'/login'">{{ tr('查看请求记录','View usage') }} →</router-link>
          </article>
        </section>
      </div>
    </div>
  </component>
</template>
<script setup lang="ts">
import KeySetup from './KeySetup.vue'
import { takeKey } from './keyContext'
import Icon from '@/components/icons/Icon.vue'
import ImportActions from './ImportActions.vue'
import {useRoute} from 'vue-router'
import {computed,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAppStore,useAuthStore} from '@/stores'
import {useClipboard} from '@/composables/useClipboard'
import AppLayout from '@/components/layout/AppLayout.vue'
import PlazaNavBar from '@/components/modelPlaza/PlazaNavBar.vue'
import {tools,selection,endpoint,manual,type Client} from './clients'
const app=useAppStore(), auth=useAuthStore(),{t,locale}=useI18n(),{copyToClipboard}=useClipboard()
const tr=(cn:string,en:string)=>locale.value==='zh'?cn:en
const plaza=computed(()=>app.cachedPublicSettings?.model_plaza_enabled===true)
// Model context belongs to this navigation entry, never to a previous tool choice.
const keyTarget = ref(takeKey())
const incoming = selection.value
selection.value = undefined
const pick: typeof incoming = keyTarget.value ? undefined : incoming ?? history.state?.leyiaModel
const selected = computed(() => pick?.owner === auth.user?.id &&
  (!pick?.model || (plaza.value && (auth.isAuthenticated || !app.cachedPublicSettings?.model_plaza_require_auth))) ? pick : undefined)
const tool = ref<Client | undefined>(incoming?.owner === auth.user?.id ? incoming?.client : undefined)
function retainContext() {
  const item = selected.value
  if (item?.model && item.group) {
    const {model,group,platform,owner} = item
    history.replaceState({...history.state, leyiaModel:{model,group,platform,owner}}, '')
  }
}
const os=ref(navigator.userAgent.includes('Win')?'Windows':navigator.userAgent.includes('Mac')?'macOS':'Linux')
const root=computed(()=>endpoint(app.apiBaseUrl||location.origin)+(selected.value?.platform==='antigravity'?'/antigravity':''))
const address=computed(()=>root.value&&!['claude','desktop','gemini','magpie'].includes(tool.value??'')?root.value+'/v1':root.value)
const config=computed(()=>tool.value ? manual(tool.value,root.value,selected.value?.model||'',os.value==='Windows',selected.value?.ws) : ['','',''])
const path=computed(()=>os.value==='Windows'?config.value[0].replace('~/','%USERPROFILE%\\').replace(/\//g,'\\'):config.value[0])
const route=useRoute()
watch(()=>route.fullPath,retainContext,{immediate:true,flush:'post'})
watch(() => auth.user?.id, () => { keyTarget.value = undefined })
watch(() => route.path, path => { if (path === '/connect') keyTarget.value = undefined })
const mag=computed(()=>route.params.manager==='magpie')
const tips=computed(()=>({
 claude:tr('安装 CLI 后合并设置，再启动新终端。','Install the CLI, merge settings and start a fresh terminal.'),
 desktop:tr('使用管理器的桌面路由。启用后完全退出并重开桌面应用。','Use desktop routing in the manager. Quit and relaunch after enabling.'),
 codex:tr('合并 TOML，在同一终端设置变量并启动 Codex。','Merge TOML, set the variable and run Codex in the same terminal.'),
 gemini:tr('选择 API Key 认证，CLI 自动添加 /v1beta，勿重复拼接。','Select API key authentication. The CLI appends /v1beta.'),
 opencode:tr('添加自定义供应商和模型映射，勿覆盖其他配置。','Merge the custom provider and model mapping.'),
 cherry:tr('打开设置 → 模型服务 → 添加 OpenAI 兼容服务，再添加模型。','Settings → Model providers → Add an OpenAI-compatible service and model.'),
 pi:tr('配置供应商，启动后用 /model 选择。','Configure the provider and choose it with /model.'),
 dsh:tr('从管理器安装 dsh，指定默认模型后打开新终端。','Install dsh in the manager, select a default model and reopen the terminal.'),
 magpie:tr('在本机添加服务商，逐个选择应用的原生协议和模型。','Add a local provider and select protocol and model for each app.')
}))
</script>
<style scoped>
.connect{width:min(1140px,94%);margin:0 auto;padding-bottom:48px}.workspace .connect{width:100%}.connect h1{font-size:28px;font-weight:650;margin-top:24px}.connect header,.pair{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap}.manager-line{margin:14px 0 26px;border-bottom:1px solid var(--leyia-rule);font-size:14px}.managers{display:flex;gap:24px}.managers a{display:block;padding:12px 4px;color:var(--leyia-quiet);border-bottom:3px solid transparent;font-weight:600}.managers a.picked{color:var(--leyia-accent);border-color:currentColor}.guide-grid{display:grid;grid-template-columns:210px minmax(0,1fr);gap:36px}.tools{display:flex;flex-direction:column;gap:4px}.tools button{display:flex;align-items:center;gap:9px;padding:12px;text-align:left;border-radius:8px;font-size:14px;font-weight:550}.tools small{display:block;color:var(--leyia-quiet);font-weight:400}.tools button[aria-pressed=true]{background:var(--leyia-wash);color:var(--leyia-accent)}.connect h2{font-size:22px;font-weight:650}.connect h3{font-weight:600;margin:18px 0 8px}.connect p{font-size:14px;color:var(--leyia-quiet);line-height:1.7;margin:10px 0}.connect select{width:auto}.connect summary{cursor:pointer;padding:14px 0;font-size:14px}.connect details{border-top:1px solid var(--leyia-rule)}.setup summary,.pair button,.guide-links a{color:var(--leyia-accent)}.connect pre{overflow:auto;background:#111832;color:#dce5ff;padding:16px;border-radius:8px;font:13px/1.7 monospace}.pair{margin:12px 0;font-size:14px;overflow-wrap:anywhere}.chosen{overflow-wrap:anywhere}
@media(max-width:760px){.guide-grid{grid-template-columns:1fr;gap:18px}.tools{flex-direction:row;white-space:nowrap;overflow:auto}.tools button{padding:10px}.tools small{display:none}.managers{gap:12px}.manager-line{margin-bottom:12px}.connect h2{font-size:19px}}
.guide-label{font-size:12px;color:var(--leyia-quiet);margin:16px 12px 4px}.back-link{font-size:14px;color:var(--leyia-accent)}.tools .independent{font-weight:650}
@media(max-width:760px){.guide-label{display:none}.tools .independent{position:sticky;left:0;background:var(--leyia-surface)}.tools .independent[aria-pressed=true]{background:var(--leyia-wash)}}
.guide-links {display:flex;align-items:center;gap:18px;margin-left:auto}
.guide-links a {padding:9px 0;white-space:nowrap}
.guide-links a:hover {text-decoration:underline;text-underline-offset:4px}
@media(max-width:540px){
  .connect .manager-line{gap:0 8px;font-size:13px}
  .guide-links {gap:12px}
  .managers {gap:8px}
  .managers a {padding-inline:0}
}
@media(max-width:380px){.guide-links{order:-1;width:100%;justify-content:flex-end}}
</style>
