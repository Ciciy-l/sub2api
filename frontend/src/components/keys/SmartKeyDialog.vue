<template>
  <BaseDialog :show="true" :title="label('智能密钥', 'Smart key') + ' · ' + apiKey.name" width="wide" @close="!busy && emit('close')">
    <div class="smart-panel space-y-4" data-testid="smart-key-dialog">
      <div class="flex items-center gap-1 border-b border-gray-200 pb-2 dark:border-gray-700">
        <button v-for="(name, i) in [label('调度设置','Routing'), label('选组记录','Activity')]" :key="name" class="tab" type="button" :aria-pressed="tab === i" @click="tab = i">{{ name }}</button>
        <button class="ml-auto text-xs text-primary-600" type="button" :disabled="busy || (dirty && !error)" @click="sync(false)">{{ label('刷新','Refresh') }}</button>
      </div>
      <p v-if="message" role="status" :class="error ? 'text-red-500' : 'text-emerald-600'">{{ message }}</p>
      <template v-if="policy && tab === 0">
        <label class="flex items-center justify-between gap-3 font-semibold">
          {{ label('为此密钥启用智能选组','Use smart routing for this key') }}
          <input v-model="policy.enabled" type="checkbox" :disabled="!available && !original" data-testid="smart-enable" />
        </label>
        <p v-if="!available" class="text-amber-600">{{ label('管理员已暂停智能选组，可关闭此密钥的智能模式恢复普通调用。','Routing paused by the administrator. Turn this key back to regular mode to resume.') }}</p>
        <p class="hint">{{ label('适用于 HTTP 文本对话，支持流式输出。图片、语音、WebSocket 等请使用普通密钥。','For HTTP text chats including streams. Use a regular key for images, audio and WebSockets.') }}</p>
        <template v-if="policy.enabled">
          <SmartPolicyFields v-model="policy" :groups="groups" :rates="rates" :missing="missing" />
        </template>
        <p v-else class="hint">{{ label('普通模式仅使用密钥原有的分组。','Regular mode uses the original group only.') }}</p>
      </template>
      <template v-else-if="report && tab === 1">
        <div class="grid grid-cols-2 gap-3">
          <div class="choice"><p class="hint">{{ label('近 24 小时选组','Routes · 24 h') }}</p><strong class="text-2xl tabular-nums">{{ total }}</strong></div>
          <div class="choice"><p class="hint">{{ label('对比主组平均预估节省','Mean estimated savings vs primary') }}</p><strong class="text-2xl tabular-nums">{{ percent(report.savings) }}</strong></div>
        </div>
        <p class="hint">{{ label('按成功请求的标准用量估算，负值表示更贵。实际扣费请看用量明细。','Standard workload, successful requests only. Negative means higher cost. See usage for actual charges.') }}</p>
        <div v-for="row in report.shares" :key="row.group" class="space-y-1">
          <div class="flex justify-between gap-2"><span class="truncate">{{ groupName(row.group) }}</span><span class="shrink-0 tabular-nums">{{ row.count }} · {{ percent(row.count / total) }}</span></div>
          <div class="h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-600"><div class="h-full rounded-full bg-primary-500" :style="{width: percent(row.count / total)}"></div></div>
        </div>
        <p v-if="!total" class="py-8 text-center hint">{{ label('还没有记录。使用智能密钥请求一次后刷新。','No activity yet. Refresh after using the key.') }}</p>
        <div v-else class="divide-y divide-gray-200 dark:divide-gray-700">
          <div v-for="(entry,i) in report.recent" :key="i" class="flex justify-between gap-2 py-3">
            <div class="min-w-0"><p class="break-all font-medium">{{ entry.model }}</p><div class="hint">{{ groupName(entry.group) }} · {{ entry.rate }}× · {{ names[entry.reason] ?? entry.reason }}</div></div>
            <div class="shrink-0 text-right"><span :class="entry.status < 300 ? 'text-emerald-600' : 'text-red-500'">HTTP {{ entry.status }}</span><div class="hint">{{ new Date(entry.time).toLocaleTimeString() }}</div></div>
          </div>
        </div>
      </template>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ label('关闭','Close') }}</button>
      <button v-if="tab === 0" type="button" class="btn btn-primary" :disabled="!valid || busy || error" @click="sync(true)">{{ label('保存策略','Save routing') }}</button>
    </template>
  </BaseDialog>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import SmartPolicyFields from './SmartPolicyFields.vue'
import { eligibleGroups, validPolicy, smartDetail, type SmartPolicy, type SmartReport } from '@/api/smartKeys'
import type { ApiKey, Group } from '@/types'
const props = defineProps<{apiKey: ApiKey; groups: Group[]; rates: Record<number,number>; initial: boolean}>()
const emit = defineEmits<{close: []; saved: []}>()
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const names = computed<Record<string,string>>(() => ({ cost: label('低价优先','Lowest cost'), health: label('稳定优先','Reliability'), speed: label('速度优先','Speed'), balanced: label('均衡','Balanced'), custom: label('自定义','Custom'), cold: label('样本不足，按可用性选组','Limited data'), sticky: label('保持会话','Same session'), failover: label('发送前换组','Pre-send failover') }))
const policy = ref<SmartPolicy>()
const report = ref<SmartReport>()
const available = ref(false)
const busy = ref(false)
const original = ref(false)
const missing = ref(false)
const message = ref('')
const baseline = ref('')
const dirty = computed(() => !!policy.value && JSON.stringify(policy.value) !== baseline.value)
const tab = ref(0)
const error = ref(false)
const total = computed(() => report.value?.shares.reduce((a,b) => a+b.count,0) ?? 0)
const percent = (v: number|null) => v == null ? '—' : (100*v).toFixed(1) + '%'
const groupName = (id: number) => props.groups.find(g => g.id === id)?.name ?? '#' + id
const compatible = computed(() => eligibleGroups(props.groups,props.apiKey.group_id))
const valid = computed(() => {
  const p = policy.value
  if (!p) return false
  return p.enabled ? available.value && validPolicy(p,props.groups) : original.value
})
async function sync(write: boolean) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  error.value = false
  try {
    const result = await smartDetail(props.apiKey.id, write ? policy.value : undefined)
    available.value = result.available
    report.value = result.report
    const p = result.policy
    original.value = p.enabled
    p.primary = props.apiKey.group_id ?? 0
    const ids = p.groups ?? []
    p.groups = ids.filter(id => compatible.value.some(g => g.id === id))
    missing.value = ids.length !== p.groups.length
    if (p.primary && compatible.value.some(g => g.id === p.primary) && !p.groups.includes(p.primary)) p.groups.unshift(p.primary)
    if (!write && props.initial && !original.value && available.value) p.enabled = true
    baseline.value = JSON.stringify(p)
    policy.value = p
    if (write) { message.value = label('策略已保存','Saved'); emit('saved') }
  } catch { error.value = true; message.value = label('无法读取或保存，配置可能已变更。请刷新后重试。','Could not load or save. Refresh before retrying.') }
  finally { busy.value = false }
}
onMounted(() => sync(false))
</script>
<style scoped>
.smart-panel { @apply text-sm text-gray-800 dark:text-gray-200; }
.hint { @apply text-xs leading-5 text-gray-500 dark:text-gray-400; }
.choice { @apply rounded-xl border border-gray-200 p-3 dark:border-gray-700; }
.tab { @apply rounded-lg px-3 py-2; }
.selected, .tab[aria-pressed=true] { @apply border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300; }
input[type=checkbox] { width: 1rem; height: 1rem; flex-shrink: 0; accent-color: var(--color-primary-600, #0284c7); }
</style>
