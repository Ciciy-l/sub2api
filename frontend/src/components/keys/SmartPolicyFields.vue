<template>
  <div class="policy" data-testid="smart-fields">
    <section>
      <div class="line mb-2">
        <h4>{{ label('选哪些组', 'Choose groups') }}</h4>
        <span class="note" aria-live="polite">{{ label('已选', 'Selected') }} {{ policy.groups.length }} / 8</span>
      </div>
      <div class="groups">
        <div v-for="g in compatible" :key="g.id" class="candidate" :class="{selected: policy.groups.includes(g.id)}">
          <button type="button" class="pick" :aria-pressed="policy.groups.includes(g.id)" :data-group="g.id"
            :aria-disabled="locked(g.id)" :disabled="!policy.groups.includes(g.id) && policy.groups.length >= 8"
            @click="choose(g.id)">
            <Icon v-if="locked(g.id)" name="shield" size="sm" class="accent shrink-0" aria-hidden="true" />
            <span v-else class="mark"><Icon v-if="policy.groups.includes(g.id)" name="check" size="xs" :stroke-width="3" /></span>
            <span class="min-w-0 flex-1 truncate text-left" :title="g.name">{{ g.name }}</span>
            <span v-if="duplicateNames.has(g.name)" class="note">#{{ g.id }}</span>
            <span v-if="g.id===policy.primary" class="base">{{ label('基础组','Base') }}</span>
            <span v-if="ratesReady !== false" class="rate" :title="rates[g.id] != null ? label('专属倍率','Personal rate') : label('分组倍率','Group rate')">{{ rates[g.id] ?? g.rate_multiplier }}×</span>
            <span v-else class="note">—</span>
          </button>
          <button v-if="g.id!==policy.primary && policy.groups.includes(g.id)" type="button" class="set-base"
            :aria-label="label('设为基础组', 'Set base group') + ' ' + g.name" @click="makeBase(g.id, $event)">
            {{ label('设为基础组','Make base') }}
          </button>
        </div>
      </div>
      <p v-if="missing" role="alert" class="mt-2 text-amber-700 dark:text-amber-300">{{ label('有分组尚未加载或已不可用。原选择已保留，请刷新分组或明确移除后再保存。','Some groups are missing. Kept all selections. Reload groups or remove unavailable ones before saving.') }}</p>
      <p v-if="!compatible.length" class="note mt-2">{{ label('没有可用的兼容分组，请检查分组权限。','No compatible groups. Check group access.') }}</p>
      <p v-else class="note mt-2" role="status">
        {{ ratesReady === false ? label('专属倍率尚未确认。','Personal rates not yet verified.') : label('显示适用的基础倍率，费用还取决于模型、用量和高峰时段。','Rates include personal overrides. Cost depends on model, usage and peak hours.') }}
        <span v-if="creating">{{ label('首个选中组默认为基础组。','Your first pick becomes the base.') }}</span>
        <span v-if="policy.groups.length < 2" class="accent">{{ label('请至少选 2 组。','Choose at least two.') }}</span>
        <span v-else-if="policy.groups.length === 8">{{ label('已达上限。','Selection full.') }}</span>
      </p>
      <details class="note mt-1"><summary>{{ label('基础组和倍率','Base group and rates') }}</summary>
        <p>{{ label('只组合平台和计费类型相同的组。评分和估价都相同时，先考虑有效会话，再考虑基础组。关闭智能密钥后只使用基础组。','Use the same platform and billing type. On exact ties a valid session wins, then the base group. Regular mode uses only the base.') }}</p>
        <p v-for="g in peakGroups" :key="g.id">{{ g.name }} · {{ label('高峰','Peak') }} {{ formatPeakRateWindow(g, serverTimezoneLabel(utcOffset)) }}</p>
      </details>
    </section>
    <section>
      <h4 class="mb-2">{{ label('优先考虑什么', 'What matters most?') }}</h4>
      <SmartSegments :label="label('调度策略','Routing strategy')" :items="strategies.map(s => names[s])"
        :model-value="strategies.indexOf(policy.strategy)" @update:model-value="chooseStrategy(strategies[$event])" />
      <div v-if="policy.strategy === 'custom'" class="mt-3 grid grid-cols-3 gap-3">
        <label v-for="item in categories" :key="item" class="note">{{ names[item] }} %<input v-model.number="policy.weights[item]" type="number" min="0" max="100" class="input mt-1" /></label>
        <p class="col-span-3 text-xs" :class="weightOK ? 'note' : 'text-red-500'" role="status">{{ label('权重合计','Total weight') }} {{ weightSum }} / 100% · {{ label('三项需为整数，合计 100%。','Use integers adding up to 100%.') }}</p>
      </div>
      <p class="note mt-2" role="status">{{ summary }}</p>
      <button v-if="existing && (!policy.allow_higher && policy.strategy !== 'cost' || policy.allow_higher)" type="button" class="scope" data-testid="change-scope" @click="policy.allow_higher = !policy.allow_higher">
        {{ policy.allow_higher ? label('改为仅用最低估价组','Limit to the lowest estimate') : label('改为在所选组中比较，费用可能更高','Compare all selected groups. Cost may increase.') }}
      </button>
    </section>
    <div class="options">
      <section class="space-y-3">
        <div class="line">
          <div>
            <h4>{{ label('会话保持','Session affinity') }}</h4>
            <p class="note">{{ policy.sticky ? label('同一会话优先沿用上次的分组','Prefer the last group in this session') : label('每次请求都按策略重新选组','Rank groups for every request') }}</p>
          </div>
          <SmartSwitch v-model="policy.sticky" :label="label('会话保持','Session affinity')" />
        </div>
        <div v-if="policy.sticky" data-testid="sticky-duration">
          <SmartSegments
            :label="label('会话保持时长','Session duration')"
            :items="stickyMinuteOptions.map(m => m + label(' 分钟',' min'))"
            :model-value="stickyMinuteOptions.indexOf(policy.sticky_minutes ?? defaultStickyMinutes)"
            @update:model-value="policy.sticky_minutes = stickyMinuteOptions[$event]"
          />
          <p class="note mt-2">{{ label('需要客户端提供会话标识。每次请求成功后重新计时。','Requires a session identifier. Each successful request restarts the timer.') }}</p>
        </div>
      </section>
      <section class="space-y-3">
        <button type="button" class="line w-full text-left" :aria-expanded="advanced" @click="advanced = !advanced">
          <span><span class="block font-semibold">{{ label('倍率保护','Rate protection') }}</span>
            <span class="note">{{ policy.max_rate ? label('最高有效倍率 ','Max rate ') + policy.max_rate + '×' : label('未设置上限','No cap') }}</span></span>
          <Icon :name="advanced ? 'chevronUp' : 'chevronDown'" size="sm" />
        </button>
        <div v-if="advanced || !validRate" class="line cap">
          <div class="min-w-0">
            <h4>{{ label('最高有效倍率','Maximum effective rate') }}</h4>
            <details class="note"><summary>{{ label('0 为不限 · 估价说明','0 is unlimited · Pricing details') }}</summary>
              {{ label('按 1,000 输入和 500 输出 Token 估价，计入专属倍率和高峰倍率。倍率不能限制总金额。没有合适的分组时停止请求。','Based on 1,000 input and 500 output tokens, including personal and peak rates. This does not cap total cost. No eligible group stops the request.') }}
            </details>
            <p v-if="!validRate" class="text-xs text-red-500" role="alert">{{ label('请输入 0 到 100000 之间的倍率。','Enter a rate between 0 and 100000.') }}</p>
          </div>
          <label class="relative shrink-0"><span class="sr-only">{{ label('最高有效倍率','Maximum effective rate') }}</span>
            <input v-model.number="policy.max_rate" type="number" class="input w-28 pr-7" min="0" step="any" max="100000" :aria-invalid="!validRate" />
            <span class="note pointer-events-none absolute right-3 top-1/2 -translate-y-1/2">×</span>
          </label>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, nextTick } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/utils/peak-rate'
import Icon from '@/components/icons/Icon.vue'
import { defaultStickyMinutes, stickyMinuteOptions, eligibleGroups, validWeights, toggleCandidate, type SmartPolicy, type Strategy } from '@/api/smartKeys'
import SmartSwitch from './SmartSwitch.vue'
import SmartSegments from './SmartSegments.vue'

const props = defineProps<{ groups: Group[]; rates: Record<number,number>; missing?: boolean; creating?: boolean; existing?: boolean; utcOffset?:string; ratesReady?:boolean }>()
const policy = defineModel<SmartPolicy>({required: true})
const advanced = ref(false)
const compatible = computed(() => props.creating && !policy.value.primary ? props.groups : eligibleGroups(props.groups,policy.value.primary))
const peakGroups = computed(() => compatible.value.filter(hasPeakRate))
const duplicateNames = computed(() => {
  const seen = new Set<string>()
  const duplicates = new Set<string>()
  for (const { name } of compatible.value) {
    if (seen.has(name)) duplicates.add(name)
    seen.add(name)
  }
  return duplicates
})
const locked = (id: number) => !props.creating && id === policy.value.primary
function makeBase(id: number, event: MouseEvent) {
  const row=(event.currentTarget as HTMLElement).closest('.candidate')
  policy.value={...policy.value, primary:id}
  // The initiating button disappears and the new base cannot be deselected.
  nextTick(() => row?.querySelector<HTMLElement>('.pick')?.focus({preventScroll:true}))
}
function choose(id: number) {
  if (!locked(id)) policy.value = toggleCandidate(policy.value, id, !!props.creating)
}
const weightOK = computed(() => validWeights(policy.value))
const weightSum = computed(() => categories.reduce((n,k) => n + Number(policy.value.weights[k]), 0))
const validRate = computed(() => Number.isFinite(policy.value.max_rate) && policy.value.max_rate >= 0 && policy.value.max_rate <= 100000)
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const names = computed(() => ({ cost: label('省钱','Price'), health: label('稳定','Health'), speed: label('速度','Speed'), balanced: label('均衡','Mix'), custom: label('自定义','Custom') }))
const strategies: Strategy[] = ['cost','health','speed','balanced','custom']
const categories = ['cost','health','speed'] as const
function chooseStrategy(next: Strategy) {
  if (policy.value.strategy === next) return
  // Existing limits survive every strategy change until explicitly released.
  policy.value = { ...policy.value, strategy:next, allow_higher:props.existing ? policy.value.allow_higher : next !== 'cost' }
}
const summary = computed(() => {
  const p = policy.value
  if (p.strategy === 'cost') return p.allow_higher
    ? label('优先用估价最低的组。已允许在发送前改用更贵的可用组。','Prefer the cheapest estimate. Higher-priced groups may be used before sending.')
    : label('只用估价最低的组。若都不可用，请求会停止。','Only use groups with the lowest estimate. Stop if none are available.')
  const preference = {
    health: label('优先选近期成功率高的组','prefer reliable groups'),
    speed: label('优先选响应和输出快的组','prefer faster replies'),
    balanced: label('兼顾费用、稳定和速度','balance price, reliability and speed'),
    custom: label('按自定义权重排序','rank by your weights')
  }[p.strategy]
  return p.allow_higher
    ? label('在所选组中' + preference + '，按实际使用组计费，可能高于最低价。','Across selected groups, ' + preference + '. Billed at the group used, possibly above the lowest price.')
    : label('保留原限制。只在估价并列最低的组中' + preference + '。','Existing limit kept. Only among groups tied for lowest price, ' + preference + '.')
})
</script>

<style scoped>
/* Chromium 133 can collapse an inline-size container inside a fieldset
   when a focused base-group action disappears. Use intrinsic grid sizing. */
.policy { display: grid; grid-template-columns: minmax(0,1fr); gap: 18px; color: var(--leyia-ink); font-size: 14px }
.line { display:flex; align-items:center; justify-content:space-between; gap:12px }
h4 { font-weight: 600; line-height: 22px }
.note { color:var(--leyia-quiet); font-size: 12px; line-height: 1.6 }
.accent { color:var(--leyia-accent) }
.groups { display:grid; grid-template-columns:repeat(auto-fill, minmax(min(100%, 282px), 1fr)); gap:8px; max-height: 224px; overflow:auto }
.candidate { display:flex; align-items:center; min-width:0; border-radius:11px; border:1px solid var(--leyia-rule) }
.candidate.selected { border-color: color-mix(in srgb,var(--leyia-accent) 60%,transparent); background:var(--leyia-wash) }
.candidate:focus-within { outline:2px solid var(--leyia-accent); outline-offset:-2px }
.pick { display:flex; align-items:center; gap:8px; flex:1; min-width:0; min-height:46px; padding: 8px 12px; font-size:13px; font-weight:500; border-radius:10px }
.pick:disabled, .pick[aria-disabled=true] { cursor:default }
.pick:disabled[aria-pressed=false] { opacity:.5; cursor:not-allowed }
.mark { flex:none; width:17px; height:17px; border:1px solid var(--leyia-quiet); border-radius:50%; display:grid; place-items:center }
.selected .mark { color:white; background:#424be6; border-color:#424be6 }
.rate { font-size:13px; font-variant-numeric:tabular-nums }
.base, .set-base { flex:none; font-size:12px; color:var(--leyia-accent) }
.set-base { padding:0 10px 0 0; min-height:44px; font-weight:500 }
.set-base:hover { text-decoration:underline }
.scope { display:block; font-size:12px; min-height:32px; color:var(--leyia-accent); text-align:left }
.options { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%, 267px),1fr)); align-items:start; gap:12px 36px; padding-top:14px; border-top:1px solid var(--leyia-rule) }

summary { cursor:pointer; width:fit-content }
summary:hover { color:var(--leyia-accent) }
.cap { align-items:flex-start }
@media (hover:hover) { .candidate:has(.pick:enabled:hover) { border-color:var(--leyia-accent) } }
@media (prefers-reduced-motion:no-preference) { .candidate { transition:background .16s, border-color .16s } }
</style>
