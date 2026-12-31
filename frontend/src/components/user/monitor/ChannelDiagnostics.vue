<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import {
  getErrors,
  getModels,
  type MonitorCoverage,
  type MonitorFilter,
  type MonitorMatrixRow,
  type MonitorModelRow
} from '@/api/channelMonitorV2'
import {
  activeModels,
  channelFilter,
  errorBreakdown,
  sameWindow
} from '@/features/channel-monitor-v2/channelDetails'
import { display, fmt, measured } from '@/features/channel-monitor-v2/trafficMetrics'

const props = defineProps<{
  row: MonitorMatrixRow
  filter: MonitorFilter
  coverage: MonitorCoverage
  refreshing: boolean
}>()
const { t, te, locale } = useI18n()
const tr = (zh: string, en: string) => (locale.value === 'zh' ? zh : en)
function categoryName(value: string) {
  const key = ['channelMonitorV2', 'errorCategories', value].join('.')
  return te(key) ? t(key) : tr('其他', 'Other')
}
const models = ref<MonitorModelRow[]>([])
const errors = ref<ReturnType<typeof errorBreakdown>>([])
const failures = computed(() => props.row.metrics.error_requests)
const classified = computed(() => errors.value.reduce((n, e) => n + e.count, 0))
const modelRows = computed(() =>
  models.value.map((m) => ({
    name: m.model === '__other__' ? tr('其他模型', 'Other models') : m.model,
    model: m.model,
    value: measured(m.metrics, m.health, true)
  }))
)
const modelsOpen = ref(false),
  sampleOpen = ref('')
const retry = ref(0)
const modelsFailed = ref(false),
  errorsFailed = ref(false),
  pending = ref(false)
const root = ref<HTMLElement>()
const heldHeight = ref(0)
const scope = computed(() => channelFilter(props.row, props.filter))
const scopeKey = computed(() => JSON.stringify(scope.value))
const fields = ['n', 'lat', 'success', 'cache'] as const
const titles = computed(() => ({
  n: tr('请求数', 'Requests'),
  lat: tr('首字 P50', 'TTFT P50'),
  success: tr('成功率', 'Success'),
  cache: tr('平均缓存率', 'Avg. cache')
}))

// The parent mounts just the currently expanded admin row. A reload cancels both
// detail requests, including when the filter changes before the matrix arrives.
watch(
  [scopeKey, () => props.row, () => props.refreshing, retry],
  async ([key, row, refreshing], old, onCleanup) => {
    const query = scope.value
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    const { signal } = controller
    if (key !== old?.[0]) {
      modelsOpen.value = false
      sampleOpen.value = ''
    }
    if (!pending.value) heldHeight.value = root.value?.offsetHeight ?? 0
    pending.value = true
    models.value = []
    errors.value = []
    modelsFailed.value = false
    errorsFailed.value = false
    if (!query || refreshing) return
    const coverage = props.coverage
    const [m, e] = await Promise.allSettled([
      getModels(query, true, signal),
      row.metrics.error_requests > 0 ? getErrors(query, true, signal) : Promise.resolve(null)
    ])
    if (signal.aborted) return
    if (m.status === 'fulfilled' && sameWindow(coverage, m.value.coverage))
      models.value = activeModels(m.value.items, query)
    else modelsFailed.value = true
    if (e.status === 'rejected' || (e.value && !sameWindow(coverage, e.value.coverage)))
      errorsFailed.value = true
    else if (e.value) {
      errors.value = errorBreakdown(e.value.items, query, failures.value)
      if (classified.value > failures.value) {
        errors.value = []
        errorsFailed.value = true
      }
    }
    if (!errors.value.some((e) => e.category === sampleOpen.value && e.samples.length)) sampleOpen.value = ''
    pending.value = false
  },
  { immediate: true }
)
</script>
<template>
  <section
    v-if="scope"
    ref="root"
    class="diagnostics"
    :aria-busy="pending"
    :style="{ minHeight: pending && heldHeight ? heldHeight + 'px' : undefined }"
  >
    <div v-if="pending" class="loading" role="status">
      {{ tr('正在获取渠道明细…', 'Loading channel details…') }}
    </div>
    <template v-else>
      <div v-if="errorsFailed || modelsFailed" class="missing" role="status">
        {{
          errorsFailed && modelsFailed
            ? tr('渠道明细暂不可用', 'Details unavailable')
            : errorsFailed
              ? tr('错误诊断暂不可用', 'Diagnostics unavailable')
              : tr('模型表现暂不可用', 'Model metrics unavailable')
        }}
        <button @click="retry++">{{ tr('重试', 'Retry') }}</button>
      </div>
      <section v-if="failures > 0 && !errorsFailed" class="diagnosis">
        <div class="section-head">
          <h3>{{ tr('错误诊断', 'Error diagnosis') }}</h3>
          <span>{{ fmt(failures) }} {{ tr('次失败', 'failed') }}</span>
          <span v-if="errors.length" class="primary"
            >{{ tr('主要原因', 'Top cause') }} · {{ categoryName(errors[0].category) }}</span
          >
        </div>
        <p v-if="!errors.length" class="missing">
          {{ tr('暂无可用的错误分类', 'No category data available') }}
        </p>
        <div v-for="e in errors" :key="e.category" class="failure" :class="{ ignored: e.ignored }">
          <div class="failure-line">
            <span class="cause"
              >{{ categoryName(e.category)
              }}<small v-if="e.ignored">{{ tr('已忽略', 'Ignored') }}</small></span
            >
            <span class="track" aria-hidden="true"><i :style="{ width: e.share + '%' }" /></span>
            <span class="count">{{ fmt(e.count) }} {{ tr('次', '') }}</span
            ><b :title="tr('占全部失败', 'Share of failures')">{{ fmt(e.share, 1) }}%</b>
            <button
              v-if="e.samples.length"
              class="disclosure"
              :aria-label="categoryName(e.category) + ' ' + tr('错误样本', 'Samples')"
              :aria-expanded="sampleOpen === e.category"
              @click="sampleOpen = sampleOpen === e.category ? '' : e.category"
            >
              {{ tr('错误样本', 'Samples') }}<Icon name="chevronDown" size="xs" />
            </button>
            <span v-else class="no-samples">{{ tr('暂无样本', 'No samples') }}</span>
          </div>
          <ul v-if="sampleOpen === e.category" class="samples">
            <li v-for="(sample, index) in e.samples" :key="index">
              <span class="source">{{ sample.platform }} · {{ sample.model }}</span>
              <span class="codes"
                >HTTP {{ sample.http || '—' }} · {{ tr('上游', 'Upstream') }}
                {{ sample.upstream || '—' }}</span
              >
              <span class="msg">{{
                sample.message || tr('无可展示的消息', 'No safe message available')
              }}</span>
              <span class="count">{{ fmt(sample.count) }} {{ tr('次', '') }}</span>
            </li>
          </ul>
        </div>
        <p v-if="classified && classified < failures" class="missing">
          {{ tr('尚未分类', 'Unclassified') }} · {{ fmt(failures - classified) }}
        </p>
      </section>
      <section v-if="modelRows.length > 1" class="models">
        <button class="disclosure model-toggle" :aria-expanded="modelsOpen" @click="modelsOpen = !modelsOpen">
          <span>{{ tr('模型表现', 'Model performance') }}</span
          ><span>{{ modelRows.length }} {{ tr('个模型', 'models') }}</span
          ><Icon name="chevronDown" size="sm" />
        </button>
        <div v-if="modelsOpen" class="model-grid">
          <div class="model-line labels">
            <span>{{ tr('模型', 'Model') }}</span
            ><span v-for="k in fields" :key="k">{{ titles[k] }}</span>
          </div>
          <div v-for="m in modelRows" :key="m.model" class="model-line">
            <span>{{ m.name }}</span
            ><span v-for="k in fields" :key="k"
              ><small>{{ titles[k] }}</small
              >{{ display(m.value, k) }}</span
            >
          </div>
        </div>
      </section>
      <p v-else-if="!modelsFailed" class="single">
        {{
          modelRows.length
            ? tr('模型', 'Model') + ' · ' + modelRows[0].name
            : tr('暂无模型样本', 'No model samples')
        }}
      </p>
    </template>
  </section>
</template>
<style scoped>
.diagnostics {
  padding: 0 22px;
  border-bottom: 1px solid var(--edge);
  color: var(--ink);
  background: var(--wash);
  font-size: 13px;
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
.diagnostics h3,
.diagnostics p,
.diagnostics ul {
  margin: 0;
}
.diagnostics h3,
.diagnostics b,
.model-toggle span:first-child {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink);
}
.diagnostics .disclosure,
.diagnostics .missing button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 38px;
  color: var(--mid);
  font-size: 12px;
}
.diagnostics .disclosure:hover,
.diagnostics .missing button:hover {
  color: var(--blue);
}
.diagnostics .disclosure[aria-expanded='true'] svg {
  transform: rotate(180deg);
}
.section-head,
.cause,
.missing {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
}
.section-head {
  padding: 14px 0 6px;
  color: var(--mut);
  font-size: 12px;
}
.primary {
  color: var(--warn);
  margin-left: auto;
  font-weight: 500;
}
.loading,
.single,
.missing {
  color: var(--mut);
  font-size: 12px;
  padding: 12px 0;
}
.diagnosis {
  padding-bottom: 8px;
}
.diagnosis + .models,
.diagnosis + .single {
  border-top: 1px solid var(--edge);
}
.failure-line {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(138px, 1fr) minmax(60px, 2fr) 84px 68px 94px;
  gap: 14px;
  text-align: right;
  min-height: 38px;
}
.cause {
  color: var(--ink);
  font-weight: 500;
  text-align: left;
}
.diagnostics .cause small {
  font-size: 11px;
  background: var(--hint);
  color: var(--mid);
  border-radius: 5px;
  padding: 2px 6px;
}
.failure-line .track {
  display: block;
  height: 5px;
  background: var(--hint);
  border-radius: 3px;
  overflow: hidden;
}
.failure-line .track i {
  display: block;
  height: 100%;
  background: var(--warn);
  border-radius: inherit;
  opacity: 0.8;
}
.ignored .track i {
  background: var(--flat);
}
.ignored .cause,
.no-samples {
  color: var(--mut);
}
.no-samples {
  font-size: 12px;
}
.failure-line .disclosure {
  justify-self: end;
}
.diagnostics .samples {
  padding: 0 14px;
  margin: 0 0 6px;
  background: var(--card);
  border: 1px solid var(--edge);
  border-radius: 9px;
  list-style: none;
}
.samples li {
  display: grid;
  grid-template-columns: minmax(144px, 1.25fr) minmax(155px, 1fr) minmax(130px, 2fr) minmax(60px, auto);
  align-items: center;
  gap: 12px;
  padding: 11px 0;
  font-size: 12px;
  color: var(--mid);
}
.samples li + li,
.model-line + .model-line {
  border-top: 1px solid var(--hint);
}
.samples .count {
  text-align: right;
}
.codes {
  font-size: 11.5px;
}
.msg {
  color: var(--ink);
}
.diagnostics .model-toggle {
  display: flex;
  width: 100%;
  min-height: 44px;
  color: var(--mut);
  gap: 10px;
}
.model-toggle svg {
  margin-left: auto;
}
.model-grid {
  padding: 0 0 12px;
}
.model-line {
  display: grid;
  grid-template-columns: minmax(140px, 2fr) repeat(4, minmax(88px, 1fr));
  gap: 12px;
  text-align: right;
  padding: 9px 0;
}
.model-line span:first-child {
  text-align: left;
  font-weight: 500;
}
.diagnostics .labels,
.model-line small {
  font-size: 12px;
  color: var(--mut);
}
.model-line small {
  display: none;
}
@media (prefers-reduced-motion: no-preference) {
  .disclosure svg {
    transition: transform 0.15s ease;
  }
}
@container monitor (max-width:740px) {
  .diagnostics {
    padding: 0 13px;
  }
  .section-head {
    gap: 6px;
  }
  .primary {
    margin-left: 0;
  }
  .diagnostics .disclosure {
    min-height: 42px;
  }
  .failure-line {
    grid-template-columns: minmax(0, 1fr) auto auto auto;
    gap: 4px 10px;
    font-size: 12px;
    min-height: 45px;
  }
  .failure-line .track,
  .diagnostics .labels {
    display: none;
  }
  .failure-line .cause {
    gap: 3px;
  }
  .failure-line b,
  .model-line {
    font-size: 12px;
  }
  .samples li {
    grid-template-columns: 1fr auto;
    gap: 4px;
  }
  .samples .count {
    grid-column: 2;
    grid-row: 1;
  }
  .samples .codes,
  .samples .msg {
    grid-column: 1/-1;
  }
  .model-line {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 6px;
    text-align: left;
  }
  .model-line span:first-child {
    grid-column: 1/-1;
    font-weight: 600;
  }
  .model-line small {
    display: block;
    font-size: 11px;
  }
}
</style>
