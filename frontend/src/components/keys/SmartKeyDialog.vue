<template>
  <BaseDialog :show="true" :title="label('智能密钥', 'Smart key') + ' · ' + apiKey.name" width="wide" @close="close">
    <div class="panel space-y-4" data-testid="smart-key-dialog" :aria-busy="busy">
      <div class="flex items-center justify-between gap-2">
        <SmartSegments v-model="tab" :label="label('智能密钥','Smart key')" :items="[label('调度设置','Routing'), label('切换记录','Changes')]" class="w-52 max-w-full" />
        <button type="button" class="refresh" :disabled="busy || !!confirm" @click="refresh">
          <Icon name="refresh" size="sm" />{{ label('刷新','Refresh') }}
        </button>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
      <p v-if="!policy && busy" role="status" class="hint py-10 text-center">{{ label('正在读取策略…','Loading policy…') }}</p>
      <fieldset v-if="policy && tab===0" :disabled="busy || !!confirm" class="min-w-0 space-y-4">
        <div class="flex items-center justify-between gap-3">
          <div>
            <h4 class="font-semibold">{{ label('启用智能密钥','Enable smart key') }}</h4>
            <p class="hint mt-1">{{ policy.enabled ? label('支持 HTTP 文本和流式对话。图片、语音和 WebSocket 请使用普通密钥。','For HTTP text chats and streams. Use a regular key for images, audio and WebSockets.') : label('普通密钥只使用已绑定的分组。','A regular key uses its assigned group only.') }}</p>
          </div>
          <SmartSwitch v-model="policy.enabled" :label="label('启用智能密钥','Enable smart key')" :disabled="!available && !original" data-testid="smart-enable" />
        </div>
        <p v-if="!available" class="warning">{{ label('管理员已暂停智能密钥。关闭此开关并保存可恢复普通调用。','Smart keys are paused. Switch off and save to resume regular requests.') }}</p>
        <SmartPolicyFields v-if="policy.enabled" v-model="policy" :groups="groups" :rates="rates" :missing="missing" />
        <p v-else-if="original" class="warning">{{ label('保存后将清除当前策略，后续请求只使用基础组。','Saving clears this policy. Future calls will use the base group only.') }}</p>
        <button v-if="!policy.enabled && !original" type="button" class="link" @click="emit('editGroup')">{{ label('编辑密钥分组','Edit key group') }}</button>
      </fieldset>
      <SmartActivity v-if="report && tab===1" :report="report" :groups="groups" />
    </div>
    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-end gap-2">
        <template v-if="confirm">
          <span class="hint mr-auto" role="alert">{{ label('放弃未保存的修改？','Discard unsaved changes?') }}</span>
          <button type="button" class="btn btn-secondary" @click="confirm = null">{{ label('继续编辑','Keep editing') }}</button>
          <button type="button" class="btn btn-primary" @click="discard">{{ label('放弃修改','Discard') }}</button>
        </template>
        <template v-else>
          <span class="hint mr-auto" role="status">{{ busy ? label('处理中…','Working…') : dirty ? label('尚未保存','Unsaved') : message }}</span>
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="close">{{ label('关闭','Close') }}</button>
          <button v-if="tab===0" type="button" class="btn btn-primary" :disabled="!valid || busy || conflict || !dirty" @click="sync('save')">{{ label('保存策略','Save routing') }}</button>
        </template>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import SmartActivity from './SmartActivity.vue'
import SmartSegments from './SmartSegments.vue'
import SmartSwitch from './SmartSwitch.vue'
import SmartPolicyFields from './SmartPolicyFields.vue'
import { defaultStickyMinutes, eligibleGroups, validPolicy, policyPayload, smartDetail, type SmartPolicy, type SmartReport } from '@/api/smartKeys'
import type { ApiKey, Group } from '@/types'
const props = defineProps<{ apiKey: ApiKey; groups: Group[]; rates: Record<number,number>; initial: boolean }>()
const emit = defineEmits<{ close: []; saved: [enabled: boolean, strategy: SmartPolicy['strategy']]; editGroup: [] }>()
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const policy = ref<SmartPolicy>()
const report = ref<SmartReport>()
const available = ref(false)
const busy = ref(false)
const original = ref(false)
const missing = ref(false)
const message = ref('')
const baseline = ref('')
const tab = ref(0)
const error = ref('')
const conflict = ref(false)
const confirm = ref<'close'|'refresh'|null>(null)
const dirty = computed(() => !!policy.value && JSON.stringify(policy.value) !== baseline.value)
const valid = computed(() => {
  const p = policy.value
  if (!p) return false
  return p.enabled ? available.value && p.primary === props.apiKey.group_id && validPolicy(p,props.groups) : original.value
})
function close() {
  if (busy.value) return
  if (confirm.value) { confirm.value = null; return }
  if (dirty.value) confirm.value = 'close'
  else emit('close')
}
function refresh() {
  if (tab.value) return sync('report')
  if (dirty.value) confirm.value = 'refresh'
  else return sync('load')
}
function discard() {
  const choice = confirm.value
  confirm.value = null
  if (choice === 'close') emit('close')
  else if (choice === 'refresh') void sync('load')
}
async function sync(mode: 'load'|'save'|'report'|'open') {
  const write = mode === 'save'
  if (busy.value || (write && (!valid.value || !dirty.value || conflict.value))) return
  busy.value = true
  message.value = ''
  if (mode !== 'report') error.value = ''
  try {
    const result = await smartDetail(props.apiKey.id, write && policy.value ? policyPayload(policy.value) : undefined)
    report.value = result.report
    if (mode === 'report' && policy.value) {
      if (result.policy.revision !== policy.value.revision) {
        conflict.value = true
        error.value = label('策略已在其他地方修改，请在调度设置中刷新。','Policy changed elsewhere. Refresh the routing settings.')
      } else if (!conflict.value) error.value = ''
      return
    }
    available.value = result.available
    const p = { ...result.policy, sticky_minutes: result.policy.sticky_minutes ?? defaultStickyMinutes }
    original.value = p.enabled
    const primary = props.apiKey.group_id ?? 0
    const ids = p.groups ?? []
    const compatible = new Set(eligibleGroups(props.groups,primary).map(g => g.id))
    p.groups = ids.filter(id => compatible.has(id))
    missing.value = ids.length !== p.groups.length
    conflict.value = p.enabled && p.primary !== primary
    if (conflict.value) error.value = label('基础组已变更，请关闭弹框并刷新密钥列表。','Base group changed. Close and reload the key list.')
    p.primary = primary
    if (compatible.has(primary) && !p.groups.includes(primary)) p.groups.unshift(primary)
    baseline.value = JSON.stringify(p)
    if (mode==='open' && props.initial && !original.value && available.value) p.enabled = true
    policy.value = p
    if (write) {
      message.value = label('策略已保存','Saved')
      emit('saved',p.enabled,p.strategy)
    }
  } catch (e) {
    const status = (e as {status?:number})?.status
    if (write) conflict.value = true
    error.value = status === 409 ? label('策略已在其他地方修改。请刷新后重新编辑。','Policy changed elsewhere. Refresh before editing.')
      : write ? label('无法确认保存结果。修改已保留，请刷新核对。','Could not confirm the save. Your draft is intact. Refresh to verify.')
      : label('读取失败，请重试。','Could not load. Retry.')
  } finally { busy.value = false }
}
onMounted(() => sync('open'))
</script>

<style scoped>
.panel { color:var(--leyia-ink); font-size:14px }
.hint, .link { font-size:12px; line-height:1.6; color:var(--leyia-quiet) }
.link, .refresh { color:var(--leyia-accent); font-weight:500 }
.refresh { display:inline-flex; align-items:center; gap:6px; min-height:36px; font-size:13px; padding:0 6px; border-radius:8px }
.refresh:disabled { opacity:.5; cursor:not-allowed }
.warning { font-size:13px; padding:10px 12px; border-radius:10px; @apply bg-amber-50 text-amber-800 dark:bg-amber-950 dark:text-amber-200 }
</style>
