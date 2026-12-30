<template>
  <AppLayout>
    <div class="monitor-workspace pb-12" data-monitor="v2">
      <div class="traffic-v2">
        <OfficialStatus ref="official">
          <span
            v-if="snapshot && !metricsUnavailable"
            id="stamp"
            class="meta"
            :title="snapshot.config.refresh_interval_seconds + 's'"
            >{{ t('channelMonitorV2.updatedTo', { time: formatTime(snapshot.coverage.data_through) }) }}</span
          >
          <div
            id="range"
            class="seg"
            role="group"
            :aria-label="t('channelMonitorV2.timeRange')"
            :style="{ '--n': ranges.length, '--i': ranges.findIndex((r) => r.value === filter.range) }"
          >
            <button
              v-for="o in ranges"
              :key="o.value"
              :aria-pressed="o.value === filter.range"
              @click="setRange(o.value)"
            >
              {{ o.label }}
            </button>
          </div>
          <button
            class="btn btn-secondary btn-icon"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            :disabled="refreshing || loading"
            @click="manualRefresh"
          >
            <Icon name="refresh" size="sm" :class="{ 'animate-spin': refreshing || loading }" />
          </button>
        </OfficialStatus>
        <span
          v-if="snapshot && !snapshot.coverage.coverage_complete && !bootstrapActive"
          class="badge badge-warning"
          >{{ t('channelMonitorV2.partialCoverage') }}</span
        >
        <!-- First-upgrade silent backfill: show until 30d product window is covered -->
        <div
          v-if="bootstrapActive"
          class="border-b border-blue-100 bg-blue-50/90 px-5 py-3 dark:border-blue-900/40 dark:bg-blue-950/40 sm:px-6"
          role="status"
          aria-live="polite"
        >
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
              <p class="text-sm font-semibold text-blue-900 dark:text-blue-100">
                {{ t('channelMonitorV2.bootstrap.title') }}
              </p>
              <p class="mt-0.5 text-xs text-blue-800/80 dark:text-blue-200/80">
                {{ t('channelMonitorV2.bootstrap.description') }}
              </p>
            </div>
            <span class="shrink-0 text-xs font-medium tabular-nums text-blue-700 dark:text-blue-300">
              {{ t('channelMonitorV2.bootstrap.progress', { percent: bootstrapPercent }) }}
            </span>
          </div>
          <div
            class="mt-2.5 h-1.5 overflow-hidden rounded-full bg-blue-200/80 dark:bg-blue-900/60"
            role="progressbar"
            :aria-valuenow="bootstrapPercent"
            aria-valuemin="0"
            aria-valuemax="100"
            :aria-label="t('channelMonitorV2.bootstrap.working')"
          >
            <div
              class="h-full rounded-full bg-blue-500 transition-[width] duration-500 ease-out dark:bg-blue-400"
              :style="{ width: `${bootstrapPercent}%` }"
            />
          </div>
        </div>

        <TrafficPanel
          v-if="snapshot && matrix && !metricsUnavailable"
          :snapshot="snapshot"
          :matrix="matrixRows"
          :coverage="matrix.coverage"
          :admin="isAdmin"
          :throughput="showThroughput"
          :filter="filter"
          :refreshing="refreshing"
        >
          <template #platform>
            <FilterMultiSelect
              v-model="filter.platforms"
              compact
              :label="t('channelMonitorV2.filters.platform')"
              :all-label="t('channelMonitorV2.filters.allPlatforms')"
              :options="platformOptions"
            />

            <button
              class="btn btn-ghost btn-sm refine"
              :aria-expanded="filtersOpen"
              @click="filtersOpen = !filtersOpen"
            >
              {{ t('channelMonitorV2.filterToggle') }}{{ filterCount ? ' · ' + filterCount : '' }}
              <Icon name="chevronDown" size="sm" :class="{ 'rotate-180': filtersOpen }" />
            </button>
            <button
              v-if="hasDimensionFilter"
              class="text-xs text-primary-600 dark:text-primary-300"
              @click="clearDimensions"
            >
              {{ t('channelMonitorV2.clearFilters') }}
            </button>
          </template>
          <div v-if="filtersOpen" class="monitor-toolbar flex flex-wrap items-center gap-2 px-4 pb-2">
            <FilterMultiSelect
              v-model="selectedGroupIds"
              compact
              :label="t('channelMonitorV2.filters.group')"
              :all-label="t('channelMonitorV2.filters.allGroups')"
              :options="groupOptions"
            />
            <FilterMultiSelect
              v-model="filter.models"
              compact
              :label="t('channelMonitorV2.filters.model')"
              :all-label="t('channelMonitorV2.filters.allModels')"
              :options="modelOptions"
            />
          </div>
        </TrafficPanel>
        <div v-else class="card py-10 text-center" role="status">
          {{ refreshing || loading ? t('channelMonitorV2.updating') : t('channelMonitorV2.loadFailed') }}
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import OfficialStatus from '@/components/user/monitor/OfficialStatus.vue'
import TrafficPanel from '@/components/user/monitor/TrafficPanel.vue'
import '@/features/channel-monitor-v2/traffic.css'
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { modelChoices, modelName } from '@/features/channel-monitor-v2/channelDetails'
import FilterMultiSelect from '@/features/channel-monitor-v2/FilterMultiSelect.vue'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { isChannelMonitorThroughputHidden } from '@/utils/featureFlags'
import * as api from '@/api/channelMonitorV2'
import type {
  MonitorDimensions,
  MonitorFilter,
  MonitorMatrixResponse,
  MonitorRange,
  MonitorSnapshot
} from '@/api/channelMonitorV2'
const official = ref<InstanceType<typeof OfficialStatus>>()
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const appStore = useAppStore()
const { t, locale } = useI18n()
const isAdmin = computed(() => authStore.isAdmin)
/** Admins always see RPM/TPM; users honor the hide-throughput system setting. */
const showThroughput = computed(() => isAdmin.value || !isChannelMonitorThroughputHidden())
const ranges = computed(() => [
  { value: '90m' as MonitorRange, label: t('channelMonitorV2.ranges.90m') },
  { value: '24h' as MonitorRange, label: t('channelMonitorV2.ranges.24h') },
  { value: '7d' as MonitorRange, label: t('channelMonitorV2.ranges.7d') },
  { value: '30d' as MonitorRange, label: t('channelMonitorV2.ranges.30d') }
])
const filtersOpen = ref(false)
const filter = ref<MonitorFilter>({
  range: parseRange(route.query.range),
  platforms: csv(route.query.platform),
  groupIds: csv(route.query.group).map(Number).filter(Boolean),
  models: [...new Set(csv(route.query.model).map(modelName).filter(Boolean))]
})
const dimensions = ref<MonitorDimensions>({ platforms: [], groups: [], models: [] })
const snapshot = ref<MonitorSnapshot | null>(null)
const matrix = ref<MonitorMatrixResponse | null>(null)
const metricsUnavailable = ref(false)
const loading = ref(false)
const refreshing = ref(false)
let controller: AbortController | null = null
let sequence = 0
let autoRefreshTimer: number | null = null

const filterCount = computed(
  () => filter.value.platforms.length + filter.value.groupIds.length + filter.value.models.length
)
const hasDimensionFilter = computed(
  () => filter.value.platforms.length + filter.value.groupIds.length + filter.value.models.length > 0
)
// Full platform catalog (never pruned). Groups/models cascade by selected platforms
// so choosing a platform narrows the other pickers without collapsing platforms.
const platformOptions = computed(() =>
  (dimensions.value.platforms || []).map((item) => ({
    value: item.value,
    label: item.label
  }))
)
const selectedPlatforms = computed(() => new Set(filter.value.platforms))
const groupOptions = computed(() =>
  (dimensions.value.groups || [])
    .filter(
      (item) =>
        selectedPlatforms.value.size === 0 || !item.platform || selectedPlatforms.value.has(item.platform)
    )
    .map((item) => ({
      value: String(item.id),
      label: item.platform ? `${item.platform} / ${item.name || `#${item.id}`}` : item.name || `#${item.id}`
    }))
)
const modelOptions = computed(() =>
  modelChoices(dimensions.value.models || [], selectedPlatforms.value, t('channelMonitorV2.otherModels'))
)
const selectedGroupIds = computed({
  get: () => filter.value.groupIds.map(String),
  set: (value: string[]) => {
    filter.value.groupIds = value.map(Number).filter((id) => Number.isInteger(id) && id > 0)
  }
})
// Soft-prune group/model selections that fall outside the platform cascade.
// Do NOT wipe when options are temporarily empty (loading); only drop invalid ids.
watch(
  [groupOptions, modelOptions],
  () => {
    if (groupOptions.value.length > 0) {
      const allowed = new Set(groupOptions.value.map((item) => item.value))
      const next = filter.value.groupIds.filter((id) => allowed.has(String(id)))
      if (next.length !== filter.value.groupIds.length) {
        filter.value.groupIds = next
      }
    }
    if (modelOptions.value.length > 0) {
      const allowed = new Set(modelOptions.value.map((item) => item.value))
      const next = filter.value.models.filter((model) => allowed.has(model))
      if (next.length !== filter.value.models.length) {
        filter.value.models = next
      }
    }
  },
  { flush: 'post' }
)
const bootstrapActive = computed(() => Boolean(snapshot.value?.coverage?.bootstrap?.active))
const bootstrapPercent = computed(() => {
  const raw = snapshot.value?.coverage?.bootstrap?.progress_percent
  if (typeof raw !== 'number' || Number.isNaN(raw)) return 0
  return Math.min(100, Math.max(0, Math.round(raw)))
})
const matrixRows = computed(() => {
  const items = matrix.value?.items || []
  // platform_group views should only show real groups, never bare platform placeholders.
  return items.filter((row) => row.group_id != null && Number.isSafeInteger(row.group_id) && row.group_id > 0)
})

function csv(value: unknown) {
  return typeof value === 'string' ? value.split(',').filter(Boolean) : []
}
function parseRange(value: unknown): MonitorRange {
  return ['90m', '24h', '7d', '30d'].includes(String(value)) ? (value as MonitorRange) : '24h'
}
function syncQuery() {
  void router.replace({
    hash: route.hash,
    query: {
      range: filter.value.range,
      platform: filter.value.platforms.join(',') || undefined,
      group: filter.value.groupIds.join(',') || undefined,
      model: filter.value.models.join(',') || undefined
    }
  })
}
/** Dimensions catalog: range only — never re-filtered by platform/group/model selection. */
async function loadDimensions(signal?: AbortSignal, id = sequence) {
  const rangeOnly: MonitorFilter = {
    range: filter.value.range,
    platforms: [],
    groupIds: [],
    models: []
  }
  const next = await api.getDimensions(rangeOnly, isAdmin.value, signal)
  if (id !== sequence) return
  dimensions.value = next
}

async function loadMetrics(signal?: AbortSignal, id = sequence) {
  const [nextSnapshot, nextMatrix] = await Promise.all([
    api.getSnapshot(filter.value, isAdmin.value, signal),
    api.getMatrix(filter.value, 'platform_group', isAdmin.value, signal)
  ]).catch((error) => {
    if (id === sequence && !signal?.aborted) metricsUnavailable.value = true
    throw error
  })
  if (id !== sequence) return
  metricsUnavailable.value = false
  snapshot.value = nextSnapshot
  matrix.value = nextMatrix
  scheduleAutoRefresh()
}

async function reload(silent = true) {
  controller?.abort()
  const request = new AbortController()
  controller = request
  const id = ++sequence
  refreshing.value = true
  if (!silent) loading.value = true
  try {
    // Catalog + metrics in parallel; catalog ignores dimension filters so options never shrink.
    await Promise.all([loadDimensions(request.signal, id), loadMetrics(request.signal, id)])
  } catch (error) {
    if ((error as { name?: string }).name !== 'CanceledError') {
      appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.loadFailed')))
    }
  } finally {
    if (id === sequence) {
      loading.value = false
      refreshing.value = false
    }
  }
}

/** When only range changes, still refresh dimensions; dimension filters only re-load metrics. */
async function reloadMetricsOnly(silent = true) {
  controller?.abort()
  const request = new AbortController()
  controller = request
  const id = ++sequence
  refreshing.value = true
  if (!silent) loading.value = true
  try {
    await loadMetrics(request.signal, id)
  } catch (error) {
    if ((error as { name?: string }).name !== 'CanceledError') {
      appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.loadFailed')))
    }
  } finally {
    if (id === sequence) {
      loading.value = false
      refreshing.value = false
    }
  }
}
function setRange(value: MonitorRange) {
  filter.value.range = value
}
function clearDimensions() {
  // Replace arrays so deep watch always fires and metrics reload full window.
  filter.value = {
    ...filter.value,
    platforms: [],
    groupIds: [],
    models: []
  }
}
function manualRefresh() {
  void reload(false)
  void official.value?.refresh()
}

function scheduleAutoRefresh() {
  if (autoRefreshTimer) {
    window.clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
  // Poll faster while first-upgrade bootstrap is filling 90m→30d so the progress bar moves.
  const seconds = bootstrapActive.value ? 10 : snapshot.value?.config?.refresh_interval_seconds || 300
  autoRefreshTimer = window.setInterval(
    () => {
      if (!loading.value && !refreshing.value) {
        void reload(true)
      }
    },
    Math.max(bootstrapActive.value ? 10 : 60, seconds) * 1000
  )
}
function formatTime(value: string) {
  return new Intl.DateTimeFormat(locale.value || undefined, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  }).format(new Date(value))
}
let lastRange: MonitorRange = filter.value.range
watch(
  filter,
  () => {
    syncQuery()
    const rangeChanged = filter.value.range !== lastRange
    lastRange = filter.value.range
    if (rangeChanged) void reload(true)
    else void reloadMetricsOnly(true)
  },
  { deep: true }
)
onMounted(() => {
  // Old bookmarks may still include the retired panel. Preserve their actual filters.
  if ('tab' in route.query || String(route.query.model).includes('\u0000')) syncQuery()
  void reload(false)
})
onBeforeUnmount(() => {
  controller?.abort()
  if (autoRefreshTimer) window.clearInterval(autoRefreshTimer)
})
</script>

<style scoped>
@media (max-width: 639px) {
  .monitor-toolbar {
    padding: 8px;
    gap: 4px;
  }
  .monitor-toolbar .btn {
    padding-inline: 5px;
  }
}
</style>
