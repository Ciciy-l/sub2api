<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorFilter, MonitorMatrixRow, MonitorSnapshot } from '@/api/channelMonitorV2'
import {
  display,
  fmt,
  limits,
  measured,
  samples,
  seconds,
  stateLabel,
  tones,
  type Field,
  type Signal
} from '@/features/channel-monitor-v2/trafficMetrics'
import TrafficChart from './TrafficChart.vue'
import ChannelDiagnostics from './ChannelDiagnostics.vue'
import ProviderIcon from './ProviderIcon.vue'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{
  filter: MonitorFilter
  refreshing: boolean
  snapshot: MonitorSnapshot
  matrix: MonitorMatrixRow[]
  coverage: MonitorCoverage
  admin: boolean
  throughput: boolean
}>()
const { locale } = useI18n(),
  zh = computed(() => locale.value === 'zh'),
  tr = (cn: string, en: string) => (zh.value ? cn : en)
const labels = computed(() => ({
  n: tr('请求数', 'Requests'),
  lat: tr('首字 P50', 'TTFT P50'),
  success: tr('成功率', 'Success'),
  cache: tr('平均缓存率', 'Avg. cache')
}))
const columns: Field[] = ['n', 'lat', 'success', 'cache'],
  trends: Field[] = ['lat', 'success', 'cache']
const palette = { n: 'var(--line)', success: 'var(--green)', cache: 'var(--violet)', lat: '#398acc' }
const field = ref<Field>('lat'),
  attention = ref(false),
  sort = ref<Field>(props.admin ? 'n' : 'lat'),
  direction = ref(-1),
  expanded = ref(''),
  help = ref<HTMLDialogElement>()
const rows = computed(() =>
  props.matrix.map((m) => ({
    id: m.platform + '/' + m.group_id,
    name: m.group_name || m.platform,
    m,
    value: measured(m.metrics, m.health, props.admin, props.coverage),
    points: samples(props.coverage, m.buckets, props.admin)
  }))
)
const warnings = computed(() => rows.value.filter((r) => ['critical', 'warning'].includes(r.value.state)))
const scale = computed(() =>
  limits(
    rows.value.flatMap((r) => r.points),
    field.value
  )
)
const visible = computed(() =>
  [...(attention.value ? warnings.value : rows.value)].sort((a, b) => {
    const x = a.value[sort.value],
      y = b.value[sort.value]
    return x == null ? (y == null ? 0 : 1) : y == null ? -1 : (x - y) * direction.value
  })
)
function order(k: Field) {
  direction.value = sort.value === k ? -direction.value : -1
  sort.value = k
}
const interval = computed(() => {
  const s = props.coverage.bucket_seconds
  return s % 86400 === 0
    ? s / 86400 + tr(' 天', 'd')
    : s % 3600 === 0
      ? s / 3600 + tr(' 小时', 'h')
      : s / 60 + tr(' 分钟', 'm')
})
const stamp = (s?: string) =>
  s && Number.isFinite(Date.parse(s))
    ? new Date(s).toLocaleString(locale.value, {
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        hour12: false
      })
    : '—'
const trend = computed(() => samples(props.snapshot.coverage, props.snapshot.trend || [], props.admin))
const cards = computed(() => {
  const m = props.snapshot.metrics,
    a = measured(m, props.snapshot.health, props.admin, props.snapshot.coverage)
  const valid = a.state !== 'unknown' || a.lat != null || a.success != null
  const detail = {
    n: props.throughput && valid ? fmt(m.rpm, 2) + ' RPM' : '',
    success: props.admin && valid ? fmt(m.error_requests) + tr(' 次失败', ' failed') : '',
    cache:
      props.admin && a.cache != null
        ? tr('读取 ', 'Read ') +
          Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 2 }).format(
            m.cache_rate_numerator
          ) +
          ' Token'
        : '',
    lat: 'P90 ' + seconds(m.ttft.p90_ms)
  }
  return (['n', 'success', 'cache', 'lat'] as const).map((k) => ({
    k,
    title:
      k === 'n'
        ? tr('总请求数', 'Total requests')
        : k === 'lat'
          ? tr('首字延迟 P50', 'TTFT P50')
          : labels.value[k],
    text: display(a, k),
    detail: detail[k],
    scale: limits(trend.value, k, true)
  }))
})
const legend: Signal[] = ['healthy', 'warning', 'critical', 'low', 'idle', 'unknown']
const toggle = (id: string) => {
  expanded.value = expanded.value === id ? '' : id
}
</script>
<template>
  <section id="kpis" class="panel" :aria-label="tr('周期概览', 'Summary')">
    <div v-for="c in cards" :key="c.k" class="metric" :style="{ '--c': palette[c.k] }">
      <div class="statlabel">
        <Icon
          :name="
            c.k === 'lat'
              ? 'bolt'
              : c.k === 'cache'
                ? 'database'
                : c.k === 'success'
                  ? 'checkCircle'
                  : 'chartBar'
          "
          size="sm"
        />{{ c.title }}
      </div>
      <div class="big">
        {{ c.text.replace(/[s%]$/, '') }}<em>{{ c.text.match(/[s%]$/)?.[0] }}</em>
      </div>
      <small>{{
        c.k === 'n' && !admin
          ? throughput
            ? fmt(snapshot.metrics.rpm, 2) + ' RPM'
            : tr('已隐藏', 'Hidden')
          : c.detail
      }}</small>
      <TrafficChart
        v-if="c.k !== 'n' || admin"
        mini
        :name="c.title"
        :admin="admin"
        :points="trend"
        :field="c.k"
        :scale="c.scale"
        :step="snapshot.coverage.bucket_seconds"
      />
    </div>
  </section>
  <section class="panel" id="list" :style="{ '--curve': field === 'lat' ? 'var(--line)' : palette[field] }">
    <div class="between bar">
      <div class="flex">
        <h2>
          {{ tr('请求健康度', 'Traffic health')
          }}<span class="counter">{{ rows.length }}{{ tr(' 个渠道', ' channels') }}</span>
        </h2>
        <button class="alert" :aria-pressed="attention" @click="attention = !attention">
          <i />{{ tr('需关注', 'Attention') }} {{ warnings.length }}{{ attention ? ' ×' : '' }}
        </button>
      </div>
      <div class="flex">
        <span class="mut">{{ tr('趋势', 'Trend') }}</span>
        <div
          id="metric"
          class="seg"
          role="group"
          :aria-label="tr('趋势指标', 'Metric')"
          :style="{ '--n': trends.length, '--i': trends.indexOf(field) }"
        >
          <button v-for="f in trends" :key="f" :aria-pressed="field === f" @click="field = f">
            {{ f === 'cache' ? tr('缓存率', 'Cache') : labels[f] }}
          </button>
        </div>
        <slot name="platform" />
      </div>
    </div>
    <slot />
    <div class="compact-order">
      <label
        >{{ tr('排序', 'Sort') }}
        <select v-model="sort">
          <option v-for="k in columns.filter((f) => f !== 'n' || admin)" :key="k" :value="k">
            {{ labels[k] }}
          </option>
        </select></label
      ><button :aria-label="tr('切换排序方向', 'Reverse order')" @click="direction = -direction">
        {{ direction > 0 ? tr('升序 ↑', 'Asc ↑') : tr('降序 ↓', 'Desc ↓') }}
      </button>
    </div>
    <div class="explain">
      <span><b class="rule" />{{ tr('实测', 'Measured') }}</span
      ><span><b class="rule dash" />{{ tr('跨无流量时段', 'Across idle time') }}</span
      ><span
        >{{ tr('每格 ', 'Bucket ') }}{{ interval }} · {{ scale.join('–')
        }}{{ field === 'lat' ? 's' : '%' }}</span
      ><b class="sep" /><span v-for="s in legend" :key="s"
        ><i :data-state="s" :style="{ color: tones[s] }" />{{ stateLabel(s, zh) }}</span
      >
    </div>
    <div class="col th">
      <span>{{ tr('渠道', 'Channel') }}</span
      ><span>{{ tr('周期状态', 'Health') }}</span>
      <div class="axis">
        <span>{{ stamp(coverage.requested_start) }}</span
        ><span>{{ labels[field] }}{{ tr('趋势', ' trend') }}</span
        ><span>{{ stamp(coverage.requested_end || coverage.data_through) }}</span>
      </div>
      <button
        v-for="k in columns"
        :key="k"
        class="sort"
        :class="{ on: k === sort }"
        :disabled="k === 'n' && !admin"
        @click="order(k)"
      >
        {{ labels[k] }} {{ k === 'n' && !admin ? '' : k === sort ? (direction > 0 ? '↑' : '↓') : '↕' }}
      </button>
    </div>
    <div id="rows">
      <template v-for="r in visible" :key="r.id">
        <div class="col row" :class="{ open: expanded === r.id }">
          <button class="chan" :title="r.name" :aria-expanded="expanded === r.id" @click="toggle(r.id)">
            <span class="logo" :data-vendor="r.m.platform"><ProviderIcon :provider="r.m.platform" /></span
            ><span
              ><strong>{{ r.name }}</strong
              ><small>{{ r.m.platform }}</small></span
            >
          </button>
          <span
            class="state"
            :style="{ '--t': r.value.state === 'idle' ? 'var(--mut)' : tones[r.value.state] }"
            ><i />{{ stateLabel(r.value.state, zh) }}</span
          >
          <TrafficChart
            :name="r.name"
            :points="r.points"
            :no-traffic="r.value.state === 'idle'"
            :field="field"
            :scale="scale"
            :step="coverage.bucket_seconds"
            :admin="admin"
          />
          <div
            v-for="k in columns"
            :key="k"
            class="cell"
            :class="k === 'n' ? 'q' : k"
            :data-signal="k === 'lat' ? r.m.health.ttft : k === 'success' ? r.m.health.error_rate : ''"
          >
            <label>{{ labels[k] }}</label
            ><u v-if="k === 'cache' && r.value.cache != null"><i :style="{ width: r.value.cache + '%' }" /></u
            >{{ display(r.value, k) }}
          </div>
          <button
            class="icon more"
            :aria-label="r.name + ' ' + tr('指标明细', 'Details')"
            :aria-expanded="expanded === r.id"
            @click="toggle(r.id)"
          >
            <Icon name="chevronDown" size="sm" />
          </button>
        </div>
        <div v-if="expanded === r.id" class="expanded">
          <div v-if="admin">
            <small>{{ tr('成功 / 总请求', 'Succeeded / total') }}</small
            ><b>{{ fmt(r.m.metrics.success_requests) }} / {{ fmt(r.value.n) }}</b>
          </div>
          <div>
            <small>{{ tr('首字 P90', 'TTFT P90') }}</small
            ><b>{{ seconds(r.m.metrics.ttft.p90_ms) }}</b>
          </div>
          <template v-if="admin"
            ><div>
              <small>{{ tr('缓存读取 Token', 'Cache read tokens') }}</small
              ><b>{{ fmt(r.m.metrics.cache_rate_numerator) }}</b>
            </div>
            <div>
              <small>{{ tr('缓存统计 Token', 'Eligible tokens') }}</small
              ><b>{{ fmt(r.m.metrics.cache_rate_denominator) }}</b>
            </div></template
          >
          <template v-else
            ><div>
              <small>{{ labels.success }}</small
              ><b>{{ display(r.value, 'success') }}</b>
            </div>
            <div>
              <small>{{ labels.cache }}</small
              ><b>{{ display(r.value, 'cache') }}</b>
            </div></template
          >
          <p>
            {{ r.points.filter((p) => !['idle', 'unknown'].includes(p.state)).length }} /
            {{ r.points.length }} {{ tr('个时段有流量', 'active intervals')
            }}<template v-if="admin">
              · {{ tr('首字计时样本', 'TTFT samples') }} {{ fmt(r.m.metrics.ttft.sample_count) }}</template
            >
            <template v-if="admin || ['idle','low'].includes(r.value.state) || r.value.lat == null || r.value.cache == null"> · </template>
            {{
              r.value.state === 'idle'
                ? tr('无请求，不能据此判断故障。', 'No requests, health unknown.')
                : r.value.state === 'low'
                  ? tr('样本不足，成功率仅供参考。', 'Limited samples.')
                  : ''
            }}
            <template v-if="r.value.lat == null && r.value.state !== 'idle'">{{
              tr('无首字计时。', 'No TTFT recorded.')
            }}</template>
            <template v-if="r.value.cache == null">{{
              tr('无有效缓存样本。', 'No eligible cache samples.')
            }}</template
            ><template v-else-if="admin"
              >{{ labels.cache }} {{ fmt(r.m.metrics.cache_rate_numerator) }} ÷
              {{ fmt(r.m.metrics.cache_rate_denominator) }} = {{ display(r.value, 'cache') }}</template
            >
          </p>
        </div>
        <ChannelDiagnostics
          v-if="admin && expanded === r.id && r.m.metrics.request_count > 0"
          :row="r.m"
          :filter="filter"
          :coverage="coverage"
          :refreshing="refreshing"
        />
      </template>
      <div v-if="!visible.length" class="empty">
        {{
          attention
            ? tr('当前筛选下没有需关注的渠道', 'No channels need attention')
            : tr('当前筛选下暂无渠道', 'No channels')
        }}
        <button v-if="attention" @click="attention = false">{{ tr('查看全部', 'Show all') }}</button>
      </div>
    </div>
    <div class="between foot">
      <span>{{ stamp(coverage.requested_start) }} – {{ stamp(coverage.data_through) }}</span
      ><span class="mut">{{
        tr('悬停或轻点趋势图，查看该时段的请求与缓存', 'Hover or tap for interval details')
      }}</span
      ><button @click="help?.showModal()">{{ tr('指标说明', 'Metrics') }} ⓘ</button>
    </div>
  </section>
  <dialog ref="help">
    <div class="between">
      <h2>{{ tr('如何读这张表', 'Reading the table') }}</h2>
      <button class="icon" :aria-label="tr('关闭', 'Close')" @click="help?.close()">✕</button>
    </div>
    <p>
      {{
        tr(
          '数字覆盖整个周期，需关注只筛选列表。成功率按成功请求数除以总请求数，缓存率按缓存读取 Token 除以输入、写入缓存与读取缓存 Token 的总和计算。首字延迟按有计时的样本计算。',
          'Values cover the whole period. Success is successful requests divided by all requests. Cache rate is cache reads divided by input, cache creation and cache reads. TTFT uses timed samples only.'
        )
      }}
    </p>
    <p>
      {{
        tr(
          '细条表示每格请求健康度。虚线只跨越已确认无请求的时段，不代表中间有实测值。样本不足、无流量或数据缺失均不等于失败。',
          'The strip shows interval health. Dashes span verified idle intervals only. Missing data and insufficient samples are not failures.'
        )
      }}
    </p>
  </dialog>
</template>
