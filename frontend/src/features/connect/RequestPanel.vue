<template>
  <Teleport to="body">
    <dialog ref="panel" aria-labelledby="request-title" @keydown.left.prevent="move(-1)" @keydown.right.prevent="move(1)">
      <header><h2 id="request-title">{{tr('请求详情','Request details')}}</h2>
        <button :disabled="index<=0" @click="move(-1)" :aria-label="tr('上一条','Previous')">←</button>
        <small>{{index+1}} / {{rows.length}}</small>
        <button :disabled="index>=rows.length-1" @click="move(1)" :aria-label="tr('下一条','Next')">→</button>
        <button @click="panel?.close()" :aria-label="tr('关闭','Close')">×</button>
      </header>
      <article v-if="r && times">
        <h2>{{r.model}}</h2><small>{{new Date(r.created_at).toLocaleString()}} · {{r.inbound_endpoint||'—'}}</small>
        <h3>{{tr('响应耗时','Response time')}} <b>{{ms(r.duration_ms)}}</b></h3>
        <div v-if="times.percent!=null" class="bar"><i :style="{width:times.percent+'%'}"/></div>
        <div class="split"><span>{{tr('首字','First token')}}&#x3000;{{ms(r.first_token_ms)}}</span><span>{{tr('后续','Remaining')}}&#x3000;{{ms(times.tail)}}</span></div>
        <p v-if="times.speed!=null">{{tr('估算输出速度','Estimated output')}} ≈ {{times.speed.toFixed(1)}} tok/s · {{tr('首字后输出量除以后续时长','Tokens after first / remaining time')}}</p>
        <p v-if="times.percent!=null">{{ times.percent>=50 ? tr('等待首字占总耗时至少一半，建议对照同时段渠道首字表现。','At least half the time preceded the first token. Check channel latency.') : tr('首字后耗时占比更高。对比相同模型的输出长度和速度。','Most time followed the first token. Compare output length and speed for this model.') }}</p>
        <p v-else>{{tr('缺少有效分段时间，无法拆分耗时。','Timing breakdown unavailable.')}}</p>
        <h3>{{tr('历史账单','Historical charges')}} <small>{{r.billing_mode||'—'}} · USD</small></h3>
        <table><thead><tr><th>{{tr('项目','Item')}}</th><th>Tokens</th><th>{{tr('记录费用','Recorded cost')}}</th></tr></thead>
          <tbody><tr v-for="line in lines" :key="line.label"><td>{{line.label}}</td><td>{{line.count?.toLocaleString()??'—'}}</td><td>{{money(line.cost)}}</td></tr></tbody></table>
        <div class="split"><span>{{tr('缓存命中率','Cache hit rate')}}</span><b>{{ratio==null?'—':ratio.toFixed(2)+'%'}}</b></div>
        <small v-if="ttl">{{tr('创建明细（已计入合计）','Write buckets (not additive)')}}&#x3000;{{ttl}}</small>
        <p v-if="ratio===0">{{tr('本次未读取缓存。核对可复用前缀和有效期。','No cache reads. Check shared prefix and TTL.')}}</p>
        <p v-if="r.billing_mode && r.billing_mode!=='token'">{{tr('按次或媒体计费可能没有 Token 分项。','Request or media charges may not have a token breakdown.')}} {{r.image_count ? r.image_count+' × '+(r.image_size||'') : ''}}</p>
        <div class="split"><span>{{tr('标准费用','Standard')}}</span><b>{{money(r.total_cost)}}</b></div>
        <div class="split"><span>{{tr('记录倍率','Recorded rate')}}</span><b>{{r.rate_multiplier==null?'—':'×'+r.rate_multiplier}}</b></div>
        <div class="split"><span>{{tr('扣费来源','Billing source')}}</span><b>{{r.billing_type===0?tr('钱包余额','Wallet'):r.billing_type===1?tr('订阅套餐','Subscription'):'—'}}</b></div>
        <div class="split actual"><span>{{tr('实际费用','Actual cost')}}</span><strong>{{money(r.actual_cost)}}</strong></div>
        <small>{{tr('按历史记录展示，分项可能不完整。模型广场仅供查看当前价格。','Historical items may be partial. Catalog prices are current only.')}}</small>
        <nav><router-link v-if="monitor" to="/monitor">{{tr('渠道状态','Channels')}}</router-link><router-link v-if="plaza" to="/model-plaza?embedded=1">{{tr('模型价格','Pricing')}}</router-link>
          <router-link v-for="topic in (['slow','billing','cache'] as const)" :key="topic" :to="'/help/'+topic">{{names[topic]}} ↗</router-link></nav>
        <button class="btn btn-secondary" @click="copyToClipboard(safeSummary('slow',r))">{{tr('复制脱敏耗时与用量','Copy sanitized timing and counts')}}</button>
      </article>
    </dialog>
  </Teleport>
</template>
<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAppStore} from '@/stores/app'
import {useClipboard} from '@/composables/useClipboard'
import {timing,hitRate,safeSummary} from '@/features/insights/metrics'
import type {UsageLog} from '@/types'
const props=defineProps<{rows:UsageLog[]}>()
const {locale}=useI18n(),tr=(a:string,b:string)=>locale?.value==='zh'?a:b
const panel=ref<HTMLDialogElement>(),index=ref(-1),r=computed(()=>props.rows[index.value])
const {copyToClipboard}=useClipboard()
const monitor=ref(false),plaza=ref(false)
const times=computed(()=>r.value&&timing(r.value)),ratio=computed(()=>r.value?hitRate(r.value):null)
const names=computed(()=>({slow:tr('慢响应','Latency'),billing:tr('计费自检','Billing help'),cache:tr('缓存自检','Cache help')}))
const ms=(n?:number|null)=>n==null||n<0||!Number.isFinite(n)?'—':n+' ms'
const money=(n?:number)=>n==null||!Number.isFinite(n)?'—':'$'+n.toFixed(8)
const ttl=computed(()=>{const a=r.value;return [['5m',a.cache_creation_5m_tokens],['30m',a.cache_creation_30m_tokens],['1h',a.cache_creation_1h_tokens],['12h',a.cache_creation_12h_tokens]].filter(x=>x[1]).map(x=>x.join(' × ')).join(' · ')})
const lines=computed(()=>{
 const a=r.value
 const items=[{label:tr('输入','Input'),count:a.input_tokens,cost:a.input_cost},{label:tr('输出','Output'),count:a.output_tokens,cost:a.output_cost},{label:tr('缓存读取','Cache read'),count:a.cache_read_tokens,cost:a.cache_read_cost},{label:tr('缓存创建','Cache write'),count:a.cache_creation_tokens,cost:a.cache_creation_cost}]
 if(a.image_input_tokens || a.image_input_cost)items.push({label:tr('图像输入','Image input'),count:a.image_input_tokens,cost:a.image_input_cost})
 if(a.image_output_tokens || a.image_output_cost)items.push({label:tr('图像输出','Image output'),count:a.image_output_tokens,cost:a.image_output_cost})
 return items
})
function move(step:number){if(props.rows[index.value+step]){index.value+=step;panel.value?.scrollTo(0,0)}}
watch(()=>props.rows,()=>{if(panel.value?.open)panel.value.close()})
defineExpose({open(value:UsageLog){
 const settings=useAppStore().cachedPublicSettings
 monitor.value=settings?.channel_monitor_enabled!==false;plaza.value=settings?.model_plaza_enabled===true
 index.value=props.rows.findIndex(x=>x.id===value.id)
 if(index.value>=0){panel.value?.showModal();panel.value?.scrollTo(0,0)}
}})
</script>
<style scoped>
dialog{position:fixed;inset:0 0 0 auto;box-sizing:border-box;margin:0;padding:0;border:0;overflow-y:auto;overscroll-behavior:contain;width:min(540px,100%);max-width:100%;height:100vh;height:100dvh;max-height:none;background:var(--leyia-surface);color:var(--leyia-ink);font-size:14px;font-variant-numeric:tabular-nums}dialog::backdrop{background:#0a103160}article,header{padding:20px 24px;overflow-wrap:anywhere}header,.split,h3,nav{display:flex;justify-content:space-between;gap:9px;align-items:center;flex-wrap:wrap}header{position:sticky;top:0;z-index:1;background:var(--leyia-surface);border-bottom:1px solid var(--leyia-rule);padding-block:10px}header button{font-size:20px;width:38px;height:40px}button:disabled{opacity:.3}header h2{margin-right:auto}h2{font-size:19px;font-weight:650}h3{font-weight:600;margin:20px 0 10px}.split{padding:10px 0;border-bottom:1px solid var(--leyia-rule)}.bar{height:9px;background:#56b6b0;border-radius:8px;overflow:hidden}.bar i{display:block;height:100%;background:#5969f1}table{width:100%;font-size:13px}td,th{text-align:right;padding:8px 0}td:first-child,th:first-child{text-align:left}th,p,small{color:var(--leyia-quiet);font-size:12px;line-height:1.7}p,small{margin-top:8px}nav{justify-content:flex-start;margin:20px 0;gap:14px}a,.actual{color:var(--leyia-accent)}.actual strong{font-size:19px}@media(max-width:480px){header,article{padding:12px}header{gap:4px}}
</style>
