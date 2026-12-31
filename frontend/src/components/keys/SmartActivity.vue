<template>
  <div class="activity space-y-4">
    <div class="totals">
      <div><p>{{ label('近 24 小时调度记录','Recorded routes · 24 h') }}</p><strong>{{ total }}</strong></div>
      <div><p>{{ label('较基础组预估节省','Savings vs base') }}</p><strong>{{ percent(report.savings) }}</strong></div>
    </div>
    <div v-if="total" class="space-y-2">
      <div v-for="row in report.shares" :key="row.group" class="share">
        <span class="truncate" :title="groupName(row.group)">{{ groupName(row.group) }}</span>
        <span class="bar"><span :style="{ width: percent(row.count / total) }" /></span>
        <span class="text-right">{{ row.count }} · {{ percent(row.count / total) }}</span>
      </div>
      <p class="note">{{ label('节省率按可比较的成功请求估算，负值表示更贵。实际扣费见用量明细。','Savings are estimated for comparable successes. Negative means more expensive. See usage for actual charges.') }}</p>
    </div>
    <div class="border-t pt-4 dark:border-dark-600">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h4 class="font-semibold">{{ label('会话内切换','Session changes') }} · {{ changes.length }}</h4>
        <span class="note">{{ label('最近','Last') }} {{ report.recent.length }} {{ label('条记录','records') }}</span>
      </div>
      <p v-if="!changes.length" class="empty">{{ !report.recent.length ? label('暂无智能密钥请求。','No smart key requests yet.') : label('暂无可确认的会话内切换。','No group changes in this sample.') }}</p>
      <div v-for="(row,i) in changes" :key="i" class="change" data-testid="group-change">
        <div class="min-w-0">
          <div class="flex min-w-0 items-center gap-2 font-medium">
            <span class="truncate" :title="groupName(row.from)">{{ groupName(row.from) }}</span>
            <Icon name="arrowRight" size="sm" class="shrink-0" />
            <span class="truncate text-[var(--leyia-accent)]" :title="groupName(row.group)">{{ groupName(row.group) }}</span>
          </div>
          <p class="note break-all">{{ row.model }} · {{ row.rate }}× · {{ reason(row.reason) }}</p>
        </div>
        <div class="shrink-0 text-right"><p class="note">{{ formatTime(row.time) }}</p><span :class="ok(row.status) ? 'text-emerald-600 dark:text-emerald-400' : 'text-red-500'">HTTP {{ row.status }}</span></div>
      </div>
      <p v-if="report.recent.length" class="note mt-3">{{ label('近 24 小时最近 30 条，按写入顺序比较同一会话、同一模型的成功请求。失败、无明确会话标识和历史无标识记录不计。取消请求可能缺失。','Last 30 records in 24 h, in recorded order. Only successes for the same identified session and model count. Legacy and failed rows are excluded. Cancellations may be missing. See usage for billing.') }}</p>
      <details v-if="issues.length" class="mt-3 text-xs">
        <summary class="cursor-pointer text-amber-700 dark:text-amber-300">{{ label('异常请求','Failed requests') }} · {{ issues.length }}</summary>
        <p v-for="(row,i) in issues" :key="i" class="mt-2 break-all">{{ formatTime(row.time) }} · {{ groupName(row.group) }} · {{ row.model }} · HTTP {{ row.status }}</p>
      </details>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import { groupChanges, type SmartReport } from '@/api/smartKeys'
const props = defineProps<{ report: SmartReport; groups: Group[] }>()
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const changes = computed(() => groupChanges(props.report.recent))
const total = computed(() => props.report.shares.reduce((sum,row) => sum + row.count,0))
const ok = (status: number) => status >= 200 && status < 300
const issues = computed(() => props.report.recent.filter(row => !ok(row.status)))
const percent = (v: number|null) => v == null ? '—' : (100*v).toFixed(1) + '%'
function groupName(id: number) {
  const name = props.groups.find(g => g.id === id)?.name
  if (!name) return '#' + id
  return props.groups.some(g => g.name === name && g.id !== id) ? name + ' #' + id : name
}
const formatTime = (time: string) => new Date(time).toLocaleString(locale.value, {month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false})
const reasons = computed<Record<string,string>>(() => ({ cost: label('省钱优先','Lowest cost'), health: label('稳定优先','Reliability'), speed: label('速度优先','Speed'), balanced: label('均衡','Balanced'), custom: label('自定义','Custom'), cold: label('样本不足，按可用性选择','Limited data'), sticky: label('保持会话','Same session'), failover: label('发送前换组','Pre-send failover') }))
const reason = (name:string) => reasons.value[name] ?? name
</script>

<style scoped>
.activity { font-variant-numeric:tabular-nums }
.totals { display:grid; grid-template-columns:1fr 1fr; gap:12px; background:var(--leyia-wash); border-radius:12px; padding:14px 16px; font-size:12px; color:var(--leyia-quiet) }
.totals strong { font-size:24px; color:var(--leyia-ink) }
.share { display:grid; grid-template-columns: minmax(0, 30%) 1fr auto; gap:12px; align-items:center; font-size:13px }
.bar { background:var(--leyia-rule); height:6px; border-radius:4px }
.bar span { display:block; height:100%; background:var(--leyia-accent); border-radius:inherit }
.note, .empty { color:var(--leyia-quiet); font-size:12px; line-height:1.6 }
.empty { text-align:center; padding:28px 0 }
.change { display:flex; justify-content:space-between; align-items:center; gap:12px; padding:12px 0; border-bottom:1px solid var(--leyia-rule); font-size:13px }
</style>
