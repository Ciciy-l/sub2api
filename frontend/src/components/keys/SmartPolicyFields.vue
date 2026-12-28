<template>
  <div class="policy" data-testid="smart-fields">
    <section>
      <div class="line mb-2">
        <h4>{{ label('候选分组', 'Candidate groups') }}</h4>
        <span class="note" aria-live="polite">{{ label('已选', 'Selected') }} {{ policy.groups.length }} / 8</span>
      </div>
      <div class="groups">
        <div v-for="g in compatible" :key="g.id" class="candidate" :class="{selected: policy.groups.includes(g.id)}">
          <button type="button" class="pick" :aria-pressed="policy.groups.includes(g.id)" :data-group="g.id"
            :disabled="locked(g.id) || (!policy.groups.includes(g.id) && policy.groups.length >= 8)"
            @click="choose(g.id)">
            <Icon v-if="locked(g.id)" name="shield" size="sm" class="accent shrink-0" aria-hidden="true" />
            <span v-else class="mark"><Icon v-if="policy.groups.includes(g.id)" name="check" size="xs" :stroke-width="3" /></span>
            <span class="min-w-0 flex-1 truncate text-left" :title="g.name">{{ g.name }}</span>
            <span v-if="duplicateNames.has(g.name)" class="note">#{{ g.id }}</span>
            <span v-if="g.id===policy.primary" class="base">{{ label('基础组','Base') }}</span>
            <span class="rate">{{ rates[g.id] ?? g.rate_multiplier }}×</span>
          </button>
          <button v-if="locked(g.id)" type="button" class="set-base" :aria-expanded="guide" @click="guide = !guide">{{ label('如何更换','How to change') }}</button>
          <button v-if="creating && g.id!==policy.primary && policy.groups.includes(g.id)" type="button" class="set-base"
            :aria-label="label('设为基础组', 'Set base group') + ' ' + g.name" @click="policy = {...policy, primary:g.id}">
            {{ label('设为基础组','Make base') }}
          </button>
        </div>
      </div>
      <p v-if="missing" class="mt-2 text-amber-700 dark:text-amber-300">{{ label('部分原分组已不可用，保存后会移除。','Unavailable groups will be removed on save.') }}</p>
      <p v-if="!compatible.length" class="note mt-2">{{ label('没有可用的兼容分组，请检查分组权限。','No compatible groups. Check group access.') }}</p>
      <p v-else class="note mt-2" role="status">
        <template v-if="creating">{{ label('第一个选中的分组默认为基础组，创建前可更换。评分和估价都相同时，基础组排在前面。','The first pick becomes the base. It breaks ties in score and price.') }}</template>
        <template v-else>{{ label('评分和估价都相同时，基础组排在前面。关闭智能密钥后仅使用基础组。','The base breaks ties in score and price. Turning off smart routing uses only the base.') }}</template>
        <span v-if="guide && !creating" class="block">{{ label('先关闭智能密钥并保存，再编辑密钥的分组。重新开启时需重新配置策略。','Switch off and save, edit the key group, then set up a new policy.') }}</span>
        <span v-if="policy.groups.length < 2" class="accent">{{ label('请至少选 2 组。','Choose at least two.') }}</span>
        <span v-else-if="policy.groups.length === 8">{{ label('已达上限。','Selection full.') }}</span>
      </p>
    </section>
    <section>
      <h4 class="mb-2">{{ label('调度策略', 'Routing strategy') }}</h4>
      <SmartSegments :label="label('调度策略','Routing strategy')" :items="strategies.map(s => names[s])"
        :model-value="strategies.indexOf(policy.strategy)" @update:model-value="policy.strategy = strategies[$event]" />
      <div v-if="policy.strategy === 'custom'" class="mt-3 grid grid-cols-3 gap-3">
        <label v-for="item in categories" :key="item" class="note">{{ names[item] }} %<input v-model.number="policy.weights[item]" type="number" min="0" max="100" class="input mt-1" /></label>
        <p class="col-span-3 text-xs" :class="weightOK ? 'note' : 'text-red-500'" role="status">{{ label('权重合计','Total weight') }} {{ weightSum }} / 100% · {{ label('三项需为整数，合计 100%。','Use integers adding up to 100%.') }}</p>
      </div>
      <p class="note mt-2" role="status">{{ summary }}</p>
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
        <div class="line">
          <div><h4>{{ label('允许更高估价','Allow higher estimates') }}</h4><p class="note">{{ policy.allow_higher ? label('可能使用更贵的分组','May select more expensive groups') : label('仅从最低估价的组中选择','Choose only the lowest estimates') }}</p></div>
          <SmartSwitch v-model="policy.allow_higher" :label="label('允许更高估价','Allow higher estimates')" />
        </div>
        <div class="line cap">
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
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import { defaultStickyMinutes, stickyMinuteOptions, eligibleGroups, validWeights, toggleCandidate, type SmartPolicy, type Strategy } from '@/api/smartKeys'
import SmartSwitch from './SmartSwitch.vue'
import SmartSegments from './SmartSegments.vue'

const props = defineProps<{ groups: Group[]; rates: Record<number,number>; missing?: boolean; creating?: boolean }>()
const guide = ref(false)
const policy = defineModel<SmartPolicy>({required: true})
const compatible = computed(() => props.creating && !policy.value.primary ? props.groups : eligibleGroups(props.groups,policy.value.primary))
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
function choose(id: number) {
  if (!locked(id)) policy.value = toggleCandidate(policy.value, id, !!props.creating)
}
const weightOK = computed(() => validWeights(policy.value))
const weightSum = computed(() => categories.reduce((n,k) => n + Number(policy.value.weights[k]), 0))
const validRate = computed(() => Number.isFinite(policy.value.max_rate) && policy.value.max_rate >= 0 && policy.value.max_rate <= 100000)
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const names = computed(() => ({ cost: label('低价','Price'), health: label('稳定','Health'), speed: label('速度','Speed'), balanced: label('均衡','Mix'), custom: label('自定义','Custom') }))
const strategies: Strategy[] = ['cost','health','speed','balanced','custom']
const categories = ['cost','health','speed'] as const
const summary = computed(() => {
  if (!policy.value.allow_higher && policy.value.strategy !== 'cost') return label('最低价保护已开启，只有估价并列最低时才按当前策略排序。','With price protection, the strategy ranks groups tied for the lowest estimate.')
  return {
    cost: label('优先选择预估费用最低的分组。','Prefer the lowest estimated cost.'),
    health: label('优先选择近期成功率高的分组。','Prefer groups with higher recent success rates.'),
    speed: label('优先选择首字响应快、输出速度高的分组。','Prefer faster first tokens and higher throughput.'),
    balanced: label('综合考虑费用、成功率和响应速度。','Balance price, reliability and speed.'),
    custom: label('根据你设置的三项权重对分组排序。','Rank groups by your weights.')
  }[policy.value.strategy]
})
</script>

<style scoped>
.policy { container-type: inline-size; display: grid; gap: 18px; color: var(--leyia-ink); font-size: 14px }
.line { display:flex; align-items:center; justify-content:space-between; gap:12px }
h4 { font-weight: 600; line-height: 22px }
.note { color:var(--leyia-quiet); font-size: 12px; line-height: 1.6 }
.accent { color:var(--leyia-accent) }
.groups { display:grid; grid-template-columns: minmax(0,1fr); gap:8px; max-height: 224px; overflow:auto }
.candidate { display:flex; align-items:center; min-width:0; border-radius:11px; border:1px solid var(--leyia-rule) }
.candidate.selected { border-color: color-mix(in srgb,var(--leyia-accent) 60%,transparent); background:var(--leyia-wash) }
.candidate:focus-within { outline:2px solid var(--leyia-accent); outline-offset:-2px }
.pick { display:flex; align-items:center; gap:8px; flex:1; min-width:0; min-height:46px; padding: 8px 12px; font-size:13px; font-weight:500; border-radius:10px }
.pick:disabled { cursor:default }
.pick:disabled[aria-pressed=false] { opacity:.5; cursor:not-allowed }
.mark { flex:none; width:17px; height:17px; border:1px solid var(--leyia-quiet); border-radius:50%; display:grid; place-items:center }
.selected .mark { color:white; background:#424be6; border-color:#424be6 }
.rate { font-size:13px; font-variant-numeric:tabular-nums }
.base, .set-base { flex:none; font-size:12px; color:var(--leyia-accent) }
.set-base { padding:0 10px 0 0; min-height:44px; font-weight:500 }
.set-base:hover { text-decoration:underline }
.options { display:grid; gap:12px; padding-top:14px; border-top:1px solid var(--leyia-rule) }
@container (min-width: 570px) { .groups { grid-template-columns: repeat(2, minmax(0, 1fr)) } .options { grid-template-columns:1fr 1fr; gap:36px } }
summary { cursor:pointer; width:fit-content }
summary:hover { color:var(--leyia-accent) }
.cap { align-items:flex-start }
@media (hover:hover) { .candidate:has(.pick:enabled:hover) { border-color:var(--leyia-accent) } }
@media (prefers-reduced-motion:no-preference) { .candidate { transition:background .16s, border-color .16s } }
</style>
