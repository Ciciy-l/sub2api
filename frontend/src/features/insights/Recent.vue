<template><section class="card recent"><header><h2>{{zh?'近期请求':'Recent requests'}}</h2></header>
<p v-if="!rows.length">{{loading?t('common.loading'):t('dashboard.noUsageRecords')}}</p>
<template v-else><div class="summary">{{zh?'当前区间最近':'Latest in range'}} {{rows.length}} {{zh?'条，模型数':'requests · models'}} {{new Set(rows.map(r=>r.model)).size}}</div>
<div class="line labels"><span>{{t('usage.model')}}</span><span>{{zh?'首字 / 总耗时':'First / total'}}</span><span>{{zh?'缓存命中':'Cache hit'}}</span><span>{{zh?'实际费用':'Actual'}}</span></div>
<button v-for="r in rows" :key="r.id" class="line" @click="panel?.open(r)"><span><strong>{{r.model}}</strong><small>{{new Date(r.created_at).toLocaleString()}}</small></span><span>{{ms(r.first_token_ms)}} / {{ms(r.duration_ms)}}</span><span>{{hitRate(r)?.toFixed(1) ? hitRate(r)?.toFixed(1)+'%' : '—'}}</span><b>{{r.actual_cost==null?'—':'$'+r.actual_cost.toFixed(5)}} ›</b></button></template>
<RequestPanel ref="panel" :rows="rows"/></section></template>
<script setup lang="ts">
import {ref,computed} from 'vue'
import {useI18n} from 'vue-i18n'
import type {UsageLog} from '@/types'
import {hitRate} from './metrics'
import RequestPanel from '../connect/RequestPanel.vue'
defineProps<{rows:UsageLog[];loading:boolean}>()
const {t,locale}=useI18n(),zh=computed(()=>locale.value==='zh'),panel=ref<InstanceType<typeof RequestPanel>>()
const ms=(n:number|null)=>n==null?'—':n+'ms'
</script>
<style scoped>
header,.summary,p{padding:14px 18px}header{display:flex;justify-content:space-between;gap:8px}h2{font-weight:650}a{color:var(--leyia-accent);font-size:14px}.summary,small,.labels,p{font-size:12px;color:var(--leyia-quiet)}.summary{padding-top:0}.line{display:grid;grid-template-columns:1.6fr 1.4fr .9fr 1fr;text-align:left;gap:10px;border-top:1px solid var(--leyia-rule);padding:14px 18px;width:100%;font-size:13px;align-items:center;overflow-wrap:anywhere}.line>*:last-child{text-align:right}.line:hover{background:var(--leyia-wash)}small{display:block;margin-top:4px}@media(max-width:640px){.line{grid-template-columns:1fr 1fr}.line>*:nth-child(2){text-align:right}.labels{display:none}.line span:nth-child(3):before{content:'Cache · '}}
</style>
