<template>
  <BaseDialog :show="true" :title="label('智能密钥', 'Smart key') + ' · ' + apiKey.name" width="wide" @close="close">
    <div ref="panel" class="panel smart-panel" data-testid="smart-key-dialog" :aria-busy="busy">
      <div class="tabs-line flex items-center justify-between gap-2">
        <SmartSegments v-model="tab" :label="label('智能密钥','Smart key')" :items="[label('调度设置','Routing'), label('切换记录','Changes')]" class="min-w-0 w-52 max-w-full" />
        <button type="button" class="refresh" :disabled="busy || !!confirm" @click="refresh">
          <Icon name="refresh" size="sm" />{{ label('刷新','Refresh') }}
        </button>
      </div>
      <div class="smart-scroll space-y-4" :key="tab">
        <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
        <p v-if="!policy && busy" role="status" class="hint py-10 text-center">{{ label('正在读取策略…','Loading policy…') }}</p>
        <fieldset v-if="policy && tab===0" :disabled="busy || !!confirm || !!uncertain" class="min-w-0 space-y-4">
          <div class="flex items-center justify-between gap-3">
            <div>
              <h4 class="font-semibold">{{ label('启用智能密钥','Enable smart key') }}</h4>
              <p class="hint mt-1">{{ policy.enabled ? label('支持 HTTP 文本和流式对话。图片、语音和 WebSocket 请使用普通密钥。','For HTTP text chats and streams. Use a regular key for images, audio and WebSockets.') : label('普通密钥只使用已绑定的分组。','A regular key uses its assigned group only.') }}</p>
            </div>
            <SmartSwitch v-model="policy.enabled" :label="label('启用智能密钥','Enable smart key')" :disabled="(!available && !original) || !!inactiveBase" data-testid="smart-enable" />
          </div>
          <p v-if="inactiveBase && !original" class="warning">{{ label('绑定组已停用。请先编辑密钥分组，再开启智能密钥。','The assigned group is inactive. Change the group before enabling smart routing.') }}</p>
          <p v-else-if="!available && !inactiveBase" class="warning">{{ label('管理员已暂停智能密钥。关闭此开关并保存可恢复普通调用。','Smart keys are paused. Switch off and save to resume regular requests.') }}</p>
          <p v-if="needsReplacement && !available" class="warning" role="alert">{{ label('基础组已停用，智能密钥也已暂停。请联系管理员恢复可用分组或允许改绑。','The base is inactive and smart keys are paused. Contact an administrator to restore access.') }}</p>
          <div v-else-if="needsReplacement" class="warning" role="alert">
            {{ label('基础组已停用，不能直接恢复普通调用。请选择兼容的基础组，保存时将移除停用组并保留其余策略。','The base is inactive. Choose a compatible replacement before disabling. Saving removes the retired group and keeps the remaining settings.') }}
            <div class="flex flex-wrap gap-3">
              <button type="button" class="link min-h-9" v-for="g in replacements" :key="g.id" @click="replaceInactive(g.id)">{{ label('改绑到','Rebind to') }} {{ g.name }}<span v-if="ratesReady && (rates[g.id] ?? g.rate_multiplier) != null"> · {{ rates[g.id] ?? g.rate_multiplier }}×</span></button>
              <button v-if="!replacements.length" type="button" class="link" @click="emit('reloadGroups')">{{ label('刷新分组','Reload groups') }}</button>
            </div>
          </div>
          <div v-else-if="policy.enabled && moved" class="warning" role="alert">
            {{ base ? label('密钥已迁至其他组。原策略已暂停，不会自动改用普通计费。','The binding changed. This policy is paused.') : label('密钥已解绑。可以关闭策略后重新绑定，或选择可用基础组修复。','This key is unbound. Turn off routing to rebind, or select a base to repair.') }}
            <button v-if="base && groups.some(g=>g.id===base)" type="button" class="link" @click="adoptBase">{{ label('采用当前绑定组','Use current group') }} · {{ name(base) }}</button>
            <button v-else-if="!base && groups.some(g=>g.id===policy?.primary)" type="button" class="link" @click="repaired=true">{{ label('重新绑定原基础组','Rebind previous base') }} · {{ name(policy.primary) }}</button>
          </div>
          <p v-if="policy.enabled && !moved && policy.primary!==base" class="warning">{{ label('保存后将同时更新基础组和策略','Save to change both base and policy') }} · {{ name(base) }} → {{ name(policy.primary) }}</p>
          <template v-if="policy.enabled && !needsReplacement">
            <SmartPolicyFields v-model="policy" :groups="groups" :rates="rates" :missing="!!missing.length" :existing="original" :utc-offset="utcOffset" :rates-ready="ratesReady" />
            <div v-if="missing.length" class="flex flex-wrap gap-3">
              <button type="button" class="link" @click="emit('reloadGroups')">{{ label('刷新分组','Reload groups') }}</button>
              <button v-for="id in missing.filter(id=>id!==policy?.primary)" :key="id" type="button" class="link" @click="policy.groups=policy.groups.filter(g=>g!==id)">{{ label('移除','Remove') }} {{ name(id) }}</button>
            </div>
          </template>
          <p v-else-if="original && !inactiveBase" class="warning">{{ base ? label('保存后将清除当前策略，普通请求使用当前绑定组','Saving clears the policy and uses the bound group') + ' · ' + name(base) : label('保存后将清除当前策略。密钥尚未绑定分组，请在编辑页重新绑定。','Saving clears the policy. Assign a group before using this key.') }}</p>
          <div v-if="!policy.enabled && !original" class="bound-group">
            <div class="flex items-center justify-between gap-2">
              <span class="hint">{{ label('当前分组','Current group') }}</span>
              <button type="button" class="link min-h-9" @click="emit('editGroup')">{{ label('编辑密钥分组','Edit key group') }}</button>
            </div>
            <p class="break-all font-medium">{{ base ? name(base) : label('尚未绑定','Unassigned') }}</p>
          </div>
        </fieldset>
        <SmartActivity v-if="report && tab===1" :report="report" :groups="groups" />
      </div>
    </div>
    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-end gap-2">
        <template v-if="confirm">
          <span class="hint mr-auto" role="alert">{{ label('放弃未保存的修改？','Discard unsaved changes?') }}</span>
          <button ref="keepButton" type="button" class="btn btn-secondary" @click="keepEditing">{{ label('继续编辑','Keep editing') }}</button>
          <button type="button" class="btn btn-primary" @click="discard">{{ label('放弃修改','Discard') }}</button>
        </template>
        <template v-else>
          <span class="hint mr-auto" role="status">{{ busy ? label('处理中…','Working…') : dirty ? label('尚未保存','Unsaved') : message }}</span>
          <button ref="closeButton" type="button" class="btn btn-secondary" :disabled="busy" @click="close">{{ label('关闭','Close') }}</button>
          <button type="button" class="btn btn-primary" :disabled="tab!==0 || !valid || busy || conflict || !dirty" @click="sync('save')">{{ label('保存策略','Save routing') }}</button>
        </template>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import SmartActivity from './SmartActivity.vue'
import SmartSegments from './SmartSegments.vue'
import SmartSwitch from './SmartSwitch.vue'
import SmartPolicyFields from './SmartPolicyFields.vue'
import { defaultStickyMinutes, eligibleGroups, validPolicy, policyPayload, policyMatches, smartDetail, type SmartPolicy, type SmartReport, type SmartResult } from '@/api/smartKeys'
import type { ApiKey, Group } from '@/types'
const props = defineProps<{ apiKey: ApiKey; groups: Group[]; rates: Record<number,number>; initial: boolean; utcOffset?:string; ratesReady?:boolean }>()
const emit = defineEmits<{ close: []; saved: [enabled: boolean, strategy: SmartPolicy['strategy']]; editGroup: []; reloadGroups: []; synced: [enabled:boolean,strategy:SmartPolicy['strategy'],base:number] }>()
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const policy = ref<SmartPolicy>()
const report = ref<SmartReport>()
const available = ref(false)
const busy = ref(false)
const original = ref(false)
const panel = ref<HTMLElement>()
const closeButton = ref<HTMLButtonElement>()
let dialog: HTMLElement | null = null
function trapTab(event: KeyboardEvent) {
  if (event.key !== 'Tab' || !dialog || event.defaultPrevented) return
  const items = [...dialog.querySelectorAll<HTMLElement>('button:enabled,input:enabled,summary,select:enabled,a[href],[tabindex="0"]')]
    .filter(el => el.tabIndex >= 0 && el.getClientRects().length && !el.closest('[inert]'))
  if (!items.length) { event.preventDefault(); return }
  const first=items[0], last=items[items.length-1]
  if (!items.includes(document.activeElement as HTMLElement) || document.activeElement === (event.shiftKey ? first : last)) {
    event.preventDefault()
    ;(event.shiftKey ? last : first).focus()
  }
}
const inactiveBase = ref<SmartResult['inactive_base']>()
const needsReplacement = computed(() => original.value && !!inactiveBase.value && !repaired.value)
const replacements = computed(() => props.groups.filter(g=>g.status==='active' && g.id!==base.value &&
  g.platform===inactiveBase.value?.platform && g.subscription_type===inactiveBase.value?.subscription_type))
function replaceInactive(id:number) {
  const p=policy.value
  if(!p || !available.value || !replacements.value.some(g=>g.id===id)) return
  const groups=p.groups.filter(g=>g!==base.value)
  if (!groups.includes(id)) groups.unshift(id)
  policy.value={...p, enabled:true, primary:id, groups}
  repaired.value=true
  error.value=''
  nextTick(() => panel.value?.querySelector<HTMLElement>('[data-group="' + id + '"]')?.focus({preventScroll:true}))
}
const base = ref(0)
const modern = ref(false)
const priorBase = ref(0)
const repaired = ref(false)
const name = (id:number) => props.groups.find(g=>g.id===id)?.name ?? '#' + id
const moved = computed(() => original.value && priorBase.value !== base.value && !repaired.value)
const missing = computed(() => {
  const p = policy.value
  if (!p) return []
  const allowed = new Set(eligibleGroups(props.groups,p.primary).map(g=>g.id))
  return p.groups.filter(id=>!allowed.has(id))
})
function adoptBase() {
  const p=policy.value
  if (!p || !base.value) return
  if (!p.groups.includes(base.value) && p.groups.length>=8) {error.value=label('请先移除一个候选组，再采用当前绑定组。','Remove one candidate before adopting this group.');return}
  error.value=''
  p.primary=base.value
  if (!p.groups.includes(p.primary)) p.groups.unshift(p.primary)
  repaired.value=true
}
const opener = document.activeElement as HTMLElement | null
onUnmounted(() => {
  dialog?.removeEventListener('keydown',trapTab)
  const target = opener?.isConnected && opener !== document.body ? opener
    : document.querySelector<HTMLElement>('[data-smart-entry="' + props.apiKey.id + '"]')
  target?.focus({preventScroll:true})
})
const message = ref('')
const baseline = ref('')
const tab = ref(0)
const error = ref('')
const conflict = ref(false)
const uncertain = ref<SmartPolicy>()
const confirm = ref<'close'|'refresh'|null>(null)
const keepButton = ref<HTMLButtonElement>()
let returnFocus: HTMLElement | null = null
function askDiscard(action: 'close'|'refresh') {
  returnFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
  confirm.value = action
  nextTick(() => keepButton.value?.focus({ preventScroll: true }))
}
function keepEditing() {
  const previous = returnFocus
  returnFocus = null
  confirm.value = null
  nextTick(() => {
    if (previous?.isConnected && previous !== document.body) previous.focus({ preventScroll: true })
    if (document.activeElement === document.body) closeButton.value?.focus({ preventScroll: true })
  })
}
const dirty = computed(() => !!policy.value && (repaired.value || JSON.stringify(policy.value) !== baseline.value))
const valid = computed(() => {
  const p = policy.value
  if (!p || needsReplacement.value) return false
  return modern.value && (p.enabled ? available.value && !moved.value && validPolicy(p,props.groups) : original.value)
})
function close() {
  if (busy.value) return
  if (confirm.value) return keepEditing()
  if (dirty.value) askDiscard('close')
  else emit('close')
}
function refresh() {
  if (tab.value) return sync('report')
  if (dirty.value && !uncertain.value) askDiscard('refresh')
  else return sync('load')
}
function discard() {
  const choice = confirm.value
  returnFocus = null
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
    const sent = write && policy.value ? policyPayload(policy.value) : undefined
    const result = sent ? await smartDetail(props.apiKey.id, sent, base.value) : await smartDetail(props.apiKey.id, undefined)
    report.value = result.report
    modern.value = result.contract === 2 && Number.isSafeInteger(result.base_group_id)
    const actualBase=result.base_group_id ?? props.apiKey.group_id ?? 0
    const p = { ...result.policy, sticky_minutes: result.policy.sticky_minutes ?? defaultStickyMinutes, groups:[...(result.policy.groups ?? [])], weights:{...result.policy.weights} }
    if (!modern.value) error.value=label('请先升级服务端再保存，当前修改不会提交。','Upgrade the server to save these changes.')
    if (mode === 'report' && policy.value) {
      if(!modern.value) return
      if (p.revision !== policy.value.revision || base.value!==actualBase) {
        conflict.value = true
        error.value = label('策略已在其他地方修改，请在调度设置中刷新。','Policy changed elsewhere. Refresh the routing settings.')
      } else if (modern.value && !conflict.value) error.value = ''
      return
    }
    const check = sent ?? uncertain.value
    if (modern.value) emit('synced',p.enabled,p.strategy,actualBase)
    if (check && (!modern.value || result.policy.revision !== check.revision+1 || !policyMatches(check,result.policy) || (check.enabled && actualBase!==check.primary))) {
      uncertain.value=undefined
      conflict.value=true
      error.value=label('服务端结果与草稿不一致。修改已保留，请核对服务端版本并刷新。','Server result differs from the draft. Check the server version and refresh.')
      return
    }
    available.value = result.available
    inactiveBase.value=result.inactive_base
    base.value=actualBase
    priorBase.value=p.primary
    repaired.value=false
    original.value = p.enabled
    if (!p.enabled) {p.primary=actualBase;p.groups=actualBase?[actualBase]:[]}
    conflict.value = false
    baseline.value = JSON.stringify(p)
    if (mode==='open' && props.initial && !original.value && available.value && !inactiveBase.value) p.enabled = true
    policy.value = p
    uncertain.value=undefined
    if (check) {
      message.value = label('策略已保存','Saved')
      emit('saved',p.enabled,p.strategy)
    }
  } catch (e) {
    const status = (e as {status?:number})?.status
    if (write && (status===400 || status===403 || status===422)) {
      error.value = !policy.value?.enabled
        ? label('无法停用。请先核对基础组状态与权限，改绑到可用组后再试。','Cannot disable. Check access and rebind to an active group first.')
        : label('策略未保存，请检查组权限、订阅和设置。','Not saved. Check group access, subscription and settings.')
      return
    }
    if (write) {
      conflict.value = true
      if (status !== 409 && policy.value) uncertain.value = policyPayload(policy.value)
    }
    error.value = status === 409 ? label('策略已在其他地方修改。请刷新后重新编辑。','Policy changed elsewhere. Refresh before editing.')
      : write ? label('无法确认保存结果。修改已保留，请刷新核对。','Could not confirm the save. Your draft is intact. Refresh to verify.')
      : label('读取失败，请重试。','Could not load. Retry.')
  } finally {
    busy.value = false
    // Saving disables the focused button. Chromium then puts focus on body.
    await nextTick()
    if (mode !== 'open' && document.activeElement === document.body) closeButton.value?.focus({preventScroll:true})
  }
}
onMounted(() => {
  dialog=panel.value?.closest<HTMLElement>('[role="dialog"]') ?? null
  dialog?.addEventListener('keydown',trapTab)
  void sync('open')
})
</script>

<style>
/* Only this dialog holds its frame while replacing asynchronous tab content. */
.modal-content:has(.smart-panel) {
  height: min(31rem, max(27rem, 56dvh), calc(100dvh - 2rem));
}
.modal-content:has(.smart-panel) > .modal-body {
  display: flex;
  min-height: 0;
  padding: 0;
  overflow: hidden;
}
.modal-content:has(.smart-panel) .modal-title {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
@media (max-width: 639px) {
  .modal-content:has(.smart-panel) { height: min(32rem, 80dvh); }
}
@media (max-height: 520px) {
  .modal-content:has(.smart-panel) { height: calc(100dvh - 1rem); max-height: 96dvh; }
  .modal-content:has(.smart-panel) > :is(.modal-header,.modal-footer) { padding-block: 5px; }
}
</style>

<style scoped>
.panel { color:var(--leyia-ink); font-size:14px; display:flex; flex-direction:column; width:100%; min-width:0; --inset:24px }
.tabs-line { flex:none; padding: 14px var(--inset) 0 }
.smart-scroll { flex:1; min-height:0; overflow:auto; overscroll-behavior:contain; padding:16px var(--inset); scrollbar-gutter:stable }
@media (max-width:639px) { .panel { --inset:16px } }
@media (max-height:520px) { .tabs-line { padding-top:5px } .smart-scroll { padding-block:10px } }
.bound-group { background:var(--leyia-paper); padding:8px 14px 14px; border-radius:10px; border:1px solid var(--leyia-rule) }
.hint, .link { font-size:12px; line-height:1.6; color:var(--leyia-quiet) }
.link, .refresh { color:var(--leyia-accent); font-weight:500 }
.refresh { flex:none; white-space:nowrap; display:inline-flex; align-items:center; gap:6px; min-height:36px; font-size:13px; padding:0 6px; border-radius:8px }
.refresh:disabled { opacity:.5; cursor:not-allowed }
.warning { font-size:13px; padding:10px 12px; border-radius:10px; @apply bg-amber-50 text-amber-800 dark:bg-amber-950 dark:text-amber-200 }
</style>
