<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
const {locale}=useI18n()
const tr=(cn:string,en:string)=>locale.value==='zh'?cn:en
const vendors=['OpenAI','Claude','Google','DeepSeek','Grok']
const urls=['https://status.openai.com/','https://status.claude.com/','https://status.cloud.google.com/','https://status.deepseek.com/','https://status.x.ai/']
const scopes=['Chat Completions · Responses · Images · Codex API · Embeddings','Claude API','Vertex Gemini API','V4 Pro API · V4.1 Flash API','Grok API · Chat · Imagine · Voice · Tools / Files / Batches']
type Entry={provider:string;expires?:number;state:string;checked?:number;updated?:string;title?:string}
const open=ref(false)
const data=ref<Entry[]>([])
const labels=computed<Record<string,string>>(()=>({failed:tr('获取失败','Fetch failed'),ok:tr('正常','Operational'),unknown:tr('未知','Unknown'),stale:tr('已过期','Stale'),issue:tr('异常','Incident'),loading:tr('更新中','Checking')}))
const now=ref(Date.now()/1000)
const rows=computed(()=>data.value.map(value=>{
  const i=vendors.findIndex(v=>v.toLowerCase()===value.provider)
  const name=vendors[i]
  const expired = value.expires != null && now.value >= value.expires
  const state = expired ? 'stale' : value.state === 'quiet' ? 'ok' : value.state
  return {...value,state,name,i}
}).filter(r=>r.i>=0).sort((a,b)=>Number(b.state==='issue')-Number(a.state==='issue')))
const alerts=computed(()=>rows.value.filter(r=>r.state==='issue'))
let timer:number,clock:number,stopped=false
async function refresh(){
  try {
    data.value=(await apiClient.get<Entry[]>('/channel-monitor-v2/official-status',{timeout:4000})).data
  } catch { data.value=[] }
  if(!stopped)timer=window.setTimeout(refresh,data.value.some(v=>v.state==='loading'||v.state==='stale')?3000:15000)
}
onMounted(()=>{void refresh();clock=window.setInterval(()=>now.value=Date.now()/1000,1000)})
onUnmounted(()=>{stopped=true;clearTimeout(timer);clearInterval(clock)})
const stamp=(date:number|string)=>new Date(date).toLocaleString(locale.value,{month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'})
const title=(r:Entry)=>r.title||tr('API 服务受影响','API disruption')
</script>
<template>
  <section v-if="rows.length" class="official" :class="{notice:alerts.length}" @keydown.esc="open=false">
    <div class="bar">
      <strong>{{tr('官方服务状态','Provider status')}}</strong>
      <div v-if="!alerts.length" class="vendors">
        <span v-for="r in rows" :key="r.name" :aria-label="r.name+' '+labels[r.state]" :title="labels[r.state]"><i :data-state="r.state"></i>{{r.name}}<em v-if="r.state!=='ok'">{{labels[r.state]}}</em></span>
      </div>
      <button type="button" :aria-expanded="open" aria-controls="official-list" @click="open=!open">{{open?tr('收起','Close'):tr('查看全部官方状态','All provider statuses')}} {{open?'⌃':'⌄'}}</button>
    </div>
    <div v-for="r in alerts" :key="r.name" class="alertline"><b><i data-state="issue"></i>{{r.name}}</b><span>{{title(r)}}</span><a :href="urls[r.i]" target="_blank" rel="noopener noreferrer">{{tr('官方状态页','Status page')}} ↗</a></div>
    <div v-show="open" id="official-list">
      <article v-for="r in rows" :key="r.name">
        <b><i :data-state="r.state"></i>{{r.name}}</b>
        <div><strong>{{labels[r.state]}}</strong><span v-if="r.state==='issue'"> · {{title(r)}}</span><p>{{scopes[r.i]}}</p>
          <a v-if="r.i===2" href="https://aistudio.google.com/status" target="_blank" rel="noopener noreferrer">{{tr('开发者版 Gemini API 状态页','Gemini Developer API status page')}} ↗</a>
        </div>
        <div class="times"><p v-if="r.checked">{{tr('获取','Fetched')}} {{stamp(r.checked*1000)}}</p><p v-if="r.updated && r.state!=='stale'">{{tr('官方更新','Published')}} {{stamp(r.updated)}}</p></div>
        <a :href="urls[r.i]" target="_blank" rel="noopener noreferrer">{{tr('官方状态页','Status page')}} ↗</a>
      </article>
    </div>
  </section>
</template>
<style scoped>
.official{font-size:13px;line-height:1.6;background:var(--leyia-surface);border:1px solid var(--leyia-rule);border-radius:12px;color:var(--leyia-ink);overflow-wrap:anywhere}
.bar,.vendors,.alertline{display:flex;flex-wrap:wrap;gap:8px 18px;align-items:center}
.bar,.alertline,article{padding:10px 16px}
p,em{font-size:12px;color:var(--leyia-quiet);font-style:normal}
em{margin-left:4px}
button,a{color:var(--leyia-accent);font-weight:500}
button{margin-left:auto;min-height:32px}
a:hover,button:hover{text-decoration:underline}
i{display:inline-block;width:8px;height:8px;margin-right:6px;background:#94a3b8;border-radius:50%;vertical-align:1px}
i[data-state=ok]{background:#16a879}i[data-state=issue]{background:#e67834}
.notice{border-color:color-mix(in srgb,#e67834 56%,var(--leyia-rule))}
.alertline{background:color-mix(in srgb,#f59744 9%,transparent)}
article{display:grid;grid-template-columns:130px 1fr 190px auto;align-items:center;gap:10px}
article{border-top:1px solid var(--leyia-rule)}
@media(max-width:800px){.bar,article,.alertline{padding:9px 12px}.bar,.vendors{gap:4px 10px}.vendors{width:100%;order:2;font-size:12px}article{grid-template-columns:1fr auto;gap:4px}article>div{grid-column:1/-1}article>a{grid-row:1;grid-column:2}.times{display:flex;gap:8px;flex-wrap:wrap}.alertline{gap:4px 10px}.alertline span{order:3;width:100%}}
</style>
