<template>
  <div class="smart-panel space-y-3" data-testid="smart-fields">
          <div class="flex justify-between font-medium"><span>{{ label('候选分组','Eligible groups') }}</span><span class="hint">{{ policy.groups.length }} / 8</span></div>
          <div class="grid gap-2 sm:grid-cols-2">
            <label v-for="g in compatible" :key="g.id" class="choice flex items-center gap-2" :class="{selected: policy.groups.includes(g.id)}">
              <input v-model="policy.groups" :value="g.id" type="checkbox" :disabled="g.id === policy.primary || (policy.groups.length >= 8 && !policy.groups.includes(g.id))" />
              <span class="min-w-0 flex-1 truncate" :title="g.name">{{ g.name }}</span>
              <span v-if="g.id === policy.primary" class="hint">{{ label('主组','Primary') }}</span>
              <span class="tabular-nums">{{ rates[g.id] ?? g.rate_multiplier }}×</span>
            </label>
          </div>
          <p v-if="policy.groups.length < 2 || !compatible.length" class="text-amber-600">{{ label('至少选择两个同平台、同计费类型的分组，其中包含主组。','Select the primary and at least one group with the same platform and billing type.') }}</p>
          <p v-if="missing" class="text-amber-600">{{ label('部分原分组已不可用，保存后会移除。','Unavailable groups will be removed on save.') }}</p>
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-5">
            <button v-for="s in strategies" :key="s" :aria-pressed="policy.strategy === s" type="button" class="choice font-medium last:col-span-2 sm:last:col-span-1" :class="{selected: policy.strategy === s}" @click="policy.strategy = s">{{ names[s] }}</button>
          </div>
          <div v-if="policy.strategy === 'custom'" class="grid grid-cols-3 gap-3">
            <label v-for="item in categories" :key="item">{{ names[item] }} %<input v-model.number="policy.weights[item]" type="number" min="0" max="100" class="input mt-1" /></label>
            <p class="col-span-3 text-xs" :class="weightOK ? 'hint' : 'text-red-500'">{{ label('三项权重合计必须等于 100%。','Weights must add up to 100%.') }}</p>
          </div>
          <div class="grid items-center gap-3 sm:grid-cols-2">
            <label class="flex items-center gap-2"><input v-model="policy.sticky" type="checkbox" />{{ label('会话保持 · 15 分钟','Session affinity · 15 min') }}</label>
            <label class="flex items-center gap-2"><input v-model="policy.allow_higher" type="checkbox" />{{ label('允许使用比最低预估价更贵的组','Allow higher estimated prices') }}</label>
          </div>
          <label class="flex items-center justify-between gap-3">{{ label('最高有效倍率（0 为不限）','Maximum multiplier (0 for no limit)') }}<input v-model.number="policy.max_rate" type="number" class="input max-w-32" min="0" step="any" max="100000" /></label>
          <p class="hint">{{ label('按 1,000 输入和 500 输出 Token 估价，计入专属倍率与当前高峰倍率。倍率限制不等于金额上限。未允许更高价时，仅在最低预估价组中排序。无可用分组将停止请求。','Estimates use 1,000 input and 500 output tokens with personal and peak rates. Multiplier caps do not cap total cost. Without higher prices, only the lowest estimates compete. No route means no request.') }}</p>
    <p v-if="!policy.allow_higher && policy.strategy !== 'cost'" class="rounded-lg bg-amber-50 p-2 text-xs text-amber-800 dark:bg-amber-950 dark:text-amber-200" role="status">{{ label('已开启最低价保护。当前策略仅在最低价相同的分组间生效。','Lowest-price protection is on. The strategy only breaks ties between the cheapest groups.') }}</p>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Group } from '@/types'
import { eligibleGroups, validWeights, type SmartPolicy, type Strategy } from '@/api/smartKeys'
const props = defineProps<{groups: Group[]; rates: Record<number,number>; missing?: boolean}>()
const policy = defineModel<SmartPolicy>({required: true})
const compatible = computed(() => eligibleGroups(props.groups,policy.value.primary))
const weightOK = computed(() => validWeights(policy.value))
const { locale } = useI18n()
const label = (zh: string, en: string) => locale.value?.startsWith('zh') ? zh : en
const names = computed<Record<string,string>>(() => ({ cost: label('低价优先','Lowest cost'), health: label('稳定优先','Reliability'), speed: label('速度优先','Speed'), balanced: label('均衡','Balanced'), custom: label('自定义','Custom'), cold: label('样本不足，按可用性选组','Limited data'), sticky: label('保持会话','Same session'), failover: label('发送前换组','Pre-send failover') }))
const strategies: Strategy[] = ['cost','health','speed','balanced','custom']
const categories = ['cost','health','speed'] as const
</script>
<style scoped>
.smart-panel { @apply text-sm text-gray-800 dark:text-gray-200; }
.hint { @apply text-xs leading-5 text-gray-500 dark:text-gray-400; }
.choice { @apply rounded-xl border border-gray-200 p-3 dark:border-gray-700; }
.tab { @apply rounded-lg px-3 py-2; }
.selected, .tab[aria-pressed=true] { @apply border-primary-500 bg-primary-50 text-primary-700 dark:bg-primary-900/30 dark:text-primary-300; }
input[type=checkbox] { width: 1rem; height: 1rem; flex-shrink: 0; accent-color: var(--color-primary-600, #0284c7); }
</style>
