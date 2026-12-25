<template>
  <section class="health-list card" :class="{'traffic-list':coverage}">
    <header><strong>{{ probes ? (zh?'渠道探测':'Probes') : (zh?'请求健康度':'Traffic health') }}</strong><small>{{ period }} · {{ probes ? (zh?'最近探测':'Recent checks') : coverage?.bucket_seconds+'s / '+(zh?'格':'bucket') }}</small></header>
    <div class="health-row health-label"><span>{{ zh?'渠道':'Channel' }}</span><span>{{ zh?'状态':'Status' }}</span><span>{{ metric }}</span><span>{{ zh?'历史 → 最近':'Earlier → Now' }}</span><span>{{ ratioLabel }}</span></div>
    <article v-for="row in rows" :key="row.key" class="health-row">
      <div class="health-name"><button v-if="row.probe" @click="emit('detail',row.probe)">{{ row.name }} ↗</button><strong v-else>{{ row.name }}</strong><small>{{ row.subtitle }}</small></div>
      <span class="health-pill" :data-state="row.state">{{ status(row.state) }}</span>
      <div v-if="row.chart" class="spark" :aria-label="metric">
        <svg viewBox="0 0 100 28" preserveAspectRatio="none" aria-hidden="true">
          <g fill="none" stroke="currentColor" stroke-width="1.7">
            <path :d="row.chart.solid" vector-effect="non-scaling-stroke" />
            <path :d="row.chart.bridge" stroke-dasharray="3 3" vector-effect="non-scaling-stroke" />
          </g>
          <circle v-for="dot in row.chart.dots" :key="dot.x" :cx="dot.x" :cy="dot.y" r="2" fill="currentColor" />
        </svg>
        <b>{{ seconds(row.latency) }}</b>
      </div>
      <div v-else class="spark"><svg viewBox="0 0 100 28" preserveAspectRatio="none"><path :d="row.line" fill="none" stroke="currentColor" stroke-width="1.7" vector-effect="non-scaling-stroke" /></svg><b>{{ ms(row.latency) }}</b></div>
      <div class="ribbon" :class="{traffic:coverage}" :style="coverage ? {gap:Math.min(2,80/row.points.length)+'px'} : undefined" @mouseleave="active=''" @keydown.esc="active=''">
        <button v-for="(point,i) in row.points" :key="i" :class="point.color" :data-state="point.state" :aria-label="hint(point)" @focus="active=row.key+i" @blur="active=''" @mouseenter="active=row.key+i" @click="active=row.key+i">
        </button>
        <template v-if="active.startsWith(row.key)">
          <span v-if="row.points[Number(active.slice(row.key.length))]" role="tooltip">{{ hint(row.points[Number(active.slice(row.key.length))]) }}</span>
        </template>
        <small v-if="!row.points.length">{{ status('unknown') }}</small>
      </div>
      <strong class="interval-rate"><small>{{ ratioLabel }}</small>{{ row.rate==null?'—':row.rate.toFixed(2)+'%' }}</strong>
    </article>
    <p v-if="!rows.length" class="p-6 text-center">{{ status('unknown') }}</p>
  </section>
</template>
<script setup lang="ts">
import {computed,ref} from 'vue'
import {useI18n} from 'vue-i18n'
import type {UserMonitorView,UserMonitorDetail} from '@/api/channelMonitor'
import type {MonitorMatrixRow,MonitorMetric,MonitorHealth,MonitorCoverage} from '@/api/channelMonitorV2'
import { alignRows, coverageStarts } from '@/features/channel-monitor-v2/pulseGrid'
import { latencySpark } from '@/features/channel-monitor-v2/latencySpark'
import { formatMonitorPercent, healthModeScore, healthScoreClass, type HealthDisplayMode } from '@/features/channel-monitor-v2/monitorFormat'
const props=defineProps<{probes?:UserMonitorView[]; cache?:Record<number,UserMonitorDetail>; matrix?:MonitorMatrixRow[]; period:string; coverage?:MonitorCoverage; starts?:string[]; mode?:HealthDisplayMode}>()
const emit=defineEmits<{detail:[item:UserMonitorView]}>()
const {locale,t}=useI18n(), zh=computed(()=>locale.value==='zh'),active=ref('')
const metric=computed(()=>props.probes?(zh.value?'探测延迟':'Probe latency'):(zh.value?'首字 P50':'TTFT P50'))
const ratioLabel=computed(()=>props.probes?(zh.value?'可用率':'Availability'):(zh.value?'成功率':'Success'))
const seconds=(n:number|null)=>n==null?'—':(n/1000).toFixed(1)+'s'
const status=(s:string)=>['idle','lowSample','unrated'].includes(s)?t('channelMonitorV2.'+s):zh.value?({healthy:'正常',operational:'正常',warning:'波动',degraded:'波动',failed:'失败',error:'异常',critical:'异常'} as Record<string,string>)[s]||'暂无数据':s
const ms=(n:number|null)=>n==null?'—':Math.round(n)+'ms'
type Point={state:string;time:string;value:number|null;color?:string;score?:number|null;empty?:boolean;cacheRate?:number|null}
function hint(p:Point){
  if(props.coverage){
    const start = new Date(p.time)
    const end = new Date(start.getTime()+props.coverage.bucket_seconds*1000)
    const time = start.toLocaleString(locale.value)+' – '+end.toLocaleTimeString(locale.value)
    if(p.empty)return t('channelMonitorV2.matrix.noTrafficAt',{time})
    return time+' · '+t('channelMonitorV2.matrix.scoreLine',{score:p.score==null?'—':Math.round(p.score)})+' · '+metric.value+' '+seconds(p.value)+' · '+t('channelMonitorV2.metrics.cacheRateValue',{value:p.cacheRate==null?'—':formatMonitorPercent(p.cacheRate)})
  }
  return new Date(p.time).toLocaleString()+' · '+status(p.state)+' · '+metric.value+' '+ms(p.value)}
function spark(points:Point[]){
  const values=points.flatMap(p=>p.value==null?[]:[p.value]),min=Math.min(...values),span=Math.max(...values)-min||1
  return points.map((p,i)=>p.value==null?'':(points[i-1]?.value==null?'M':'L')+i*100/Math.max(1,points.length-1)+' '+(24-(p.value-min)*20/span)).join(' ')
}
function traffic(m:MonitorMetric,h:MonitorHealth){
  return Boolean(m.request_count || m.ttft.p50_ms!=null || m.duration?.p50_ms!=null || m.error_rate || m.cache_rate || h.score!=null || h.overall!=='unknown')
}
function health(m:MonitorMetric,h:MonitorHealth){
  // User responses redact counts but preserve latency, scores and rates.
  if(!traffic(m,h))return 'idle'
  if(h.overall==='unknown' && h.score==null)return (m.request_count===0 || m.request_count < (h.minimum_sample || h.thresholds?.minimum_sample || 0))?'lowSample':'unrated'
  return ({success:h.error_rate,ttft:h.ttft,cache:h.cache,overall:h.overall} as Record<string,string|undefined>)[props.mode||'overall']||'unknown'
}
const aligned = computed(()=>alignRows(props.matrix||[],props.starts??(props.coverage?coverageStarts(props.coverage):[])))
const rows=computed(()=>{
  if(props.probes)return props.probes.map(p=>{
    const model=props.cache?.[p.id]?.models.find(m=>m.model===p.primary_model)
    const points:Point[]=[...(p.timeline||[])].sort((a,b)=>Date.parse(a.checked_at)-Date.parse(b.checked_at)).map(b=>({time:b.checked_at,value:b.latency_ms,state:b.status}))
    return {key:p.id+'/',probe:p,chart:null,name:p.name,subtitle:p.group_name+' · '+p.primary_model,state:p.primary_status,latency:p.primary_latency_ms,rate:props.period==='7d'?p.availability_7d:props.period==='15d'?model?.availability_15d:model?.availability_30d,points,line:spark(points)}
  })
  const mode=props.mode??'overall'
  return aligned.value.map(({row:m,slots},i)=>{
    const points:Point[]=slots.map(({start,bucket})=>({
      time:start, empty:!bucket || !traffic(bucket.metrics,bucket.health), state:'',
      cacheRate:bucket?.metrics.cache_rate,
      value:bucket?.metrics.ttft.p50_ms??null,
      score:bucket?healthModeScore(bucket.health,mode):null,
      color:bucket?healthScoreClass(bucket.health,mode,bucket.metrics.request_count):'health-unknown pulse-cell is-empty'
    }))
    return {key:i+'/',probe:null,chart:latencySpark(points.map(p=>p.value)),name:m.group_name||m.platform,subtitle:[m.platform,m.model].filter(Boolean).join(' · '),state:health(m.metrics,m.health),latency:m.metrics.ttft.p50_ms,rate:traffic(m.metrics,m.health)&&m.metrics.error_rate!=null?(1-m.metrics.error_rate)*100:null,points,line:''}
  })
})
</script>
<style scoped src="../../../features/channel-monitor-v2/pulseColors.css"></style>
<style scoped>
.traffic-list { overflow:visible }
.traffic [role=tooltip] { white-space:normal; line-height:1.6; overflow-wrap:anywhere; box-shadow:0 4px 18px #0002 }
.traffic-list .health-row > * { min-width:0 }
.traffic-list .health-pill { --signal:var(--leyia-quiet) }
.traffic-list .health-pill[data-state=healthy] { --signal:#16a34a }
.traffic-list .health-pill[data-state=warning] { --signal:#eab308 }
.traffic-list .health-pill[data-state=critical] { --signal:#ef4444 }
@media(max-width:920px){
  .traffic [role=tooltip] { bottom:calc(100% + 60px) }
  .traffic-list .health-row { padding:12px; gap:8px; grid-template-columns:minmax(0,1fr) auto }
  .traffic-list .health-pill { justify-self:end }
  .traffic-list .interval-rate { text-align:right }
  .traffic-list .spark { max-width:100% }
}
</style>
