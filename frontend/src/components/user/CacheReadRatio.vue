<template>
  <span
    v-if="variant === 'badge' && ratio !== null && typeof row.cache_read_tokens === 'number' && row.cache_read_tokens > 0"
    class="inline-flex items-center whitespace-nowrap rounded bg-violet-100 px-1.5 py-0.5 text-xs font-medium leading-tight text-violet-700 dark:bg-violet-500/20 dark:text-violet-300"
    data-testid="cache-read-ratio-badge"
    :title="t('usage.cacheReadRatioHint')"
  >
    {{ t('usage.cacheRatioBadge') }} {{ ratio }}
  </span>
  <div
    v-else-if="variant === 'detail' && ratio !== null"
    class="flex items-center justify-between gap-4"
    data-testid="cache-read-ratio-detail"
    :title="t('usage.cacheReadRatioHint')"
  >
    <span class="text-gray-400">{{ t('usage.cacheReadRatio') }}</span>
    <span class="font-medium text-violet-300">{{ ratio }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = withDefaults(defineProps<{
  row: {
    input_tokens?: number | null
    cache_read_tokens?: number | null
    cache_creation_tokens?: number | null
    cache_creation_5m_tokens?: number | null
    cache_creation_1h_tokens?: number | null
    cache_creation_30m_tokens?: number | null
    cache_creation_12h_tokens?: number | null
  }
  variant?: 'badge' | 'detail'
}>(), { variant: 'badge' })

const { t } = useI18n()
const ratio = computed(() => {
  const input = props.row.input_tokens
  const read = props.row.cache_read_tokens
  const write = props.row.cache_creation_tokens
  if (
    typeof input !== 'number' || !Number.isSafeInteger(input) || input < 0 ||
    typeof read !== 'number' || !Number.isSafeInteger(read) || read < 0 ||
    typeof write !== 'number' || !Number.isSafeInteger(write) || write < 0
  ) {
    return null
  }
  // Some older/incomplete records may have TTL details but no aggregate.
  // Do not infer a total from potentially overlapping buckets.
  if (write === 0 && [
    props.row.cache_creation_5m_tokens,
    props.row.cache_creation_1h_tokens,
    props.row.cache_creation_30m_tokens,
    props.row.cache_creation_12h_tokens,
  ].some(value => typeof value === 'number' && value > 0)) return null
  // Usage-log input is the uncached portion. The cache buckets are separate;
  // the creation aggregate already includes its TTL buckets, so add it once.
  const total = input + read + write
  if (!Number.isSafeInteger(total) || total <= 0) return null
  return (read / total * 100).toFixed(2) + '%'
})
</script>
