<script setup lang="ts">
import { computed, ref, onBeforeUnmount, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  display,
  fmt,
  plot,
  stateLabel,
  tones,
  type Field,
  type Measurement
} from '@/features/channel-monitor-v2/trafficMetrics'
const props = defineProps<{
  name: string
  points: (Measurement & { at: number })[]
  field: Field
  scale: number[]
  step: number
  mini?: boolean
  noTraffic?: boolean
  admin: boolean
}>()
const { locale } = useI18n(),
  zh = computed(() => locale.value === 'zh')
const shape = computed(() => plot(props.points, props.field, props.scale))
const chart = ref<HTMLElement>(),
  index = ref(-1)
const point = computed(() => props.points[index.value])
const left = computed(() => (100 * (index.value + 0.5)) / props.points.length + '%')
const align = ref('50%'),
  below = ref(false)
const idle = computed(() => props.points.length && props.points.every((p) => p.state === 'idle'))
const blank = computed(() => {
  if (props.noTraffic || idle.value) return zh.value ? '暂无请求' : 'No requests'
  if (!props.points.some((p) => p.state !== 'unknown' && p.state !== 'idle'))
    return zh.value ? '数据不可用' : 'Unavailable'
  if (props.field === 'lat') return zh.value ? '无首字计时' : 'No timing'
  return zh.value ? '无有效样本' : 'No sample'
})
const label = computed(() => {
  const p = point.value
  if (!p) return ''
  const f = new Intl.DateTimeFormat(locale.value, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  })
  return f.format(p.at) + ' – ' + f.format(p.at + props.step * 1000)
})
function hide() {
  index.value = -1
}
function choose(i: number) {
  const box = chart.value?.getBoundingClientRect(),
    n = props.points.length
  if (!box || !n) return
  index.value = Math.max(0, Math.min(n - 1, i))
  below.value = box.top < 200
  const x = box.left + ((index.value + 0.5) * box.width) / n
  align.value = Math.max(141, Math.min(innerWidth - 141, x)) - box.left + 'px'
}
function hover(e: PointerEvent | MouseEvent) {
  const rect = chart.value?.getBoundingClientRect()
  if (rect && rect.width) choose(Math.floor(((e.clientX - rect.left) / rect.width) * props.points.length))
}
function outside(e: Event) {
  if (!chart.value?.contains(e.target as Node)) hide()
}
onMounted(() => {
  if (!props.mini) document.addEventListener('pointerdown', outside)
})
onBeforeUnmount(() => document.removeEventListener('pointerdown', outside))
watch(() => [props.field, props.points], hide)
</script>
<template>
  <div
    ref="chart"
    :style="{ '--bins': points.length }"
    :class="mini ? 'minichart' : 'chart'"
    :role="mini ? undefined : 'slider'"
    :tabindex="mini ? undefined : 0"
    :aria-hidden="mini"
    :aria-label="name"
    :aria-valuemin="mini ? undefined : 1"
    :aria-valuemax="mini ? undefined : points.length"
    :aria-valuenow="mini ? undefined : index < 0 ? points.length : index + 1"
    :aria-valuetext="
      point ? label + ' ' + stateLabel(point.state, zh) + ' ' + display(point, field) : undefined
    "
    @pointermove="!mini && $event.pointerType === 'mouse' && hover($event)"
    @pointerleave="$event.pointerType === 'mouse' && hide()"
    @click="!mini && hover($event)"
    @focus="choose(points.length - 1)"
    @blur="hide"
    @keydown.left.prevent="choose(index - 1)"
    @keydown.right.prevent="choose(index + 1)"
    @keydown.home.prevent="choose(0)"
    @keydown.end.prevent="choose(points.length - 1)"
    @keydown.esc="hide"
  >
    <svg v-if="shape.dots.length" preserveAspectRatio="none" viewBox="0 0 100 100" aria-hidden="true">
      <template v-if="mini && field === 'n'">
        <rect
          v-for="dot in shape.dots"
          :key="dot.i"
          :x="dot.x - 24 / points.length"
          :y="dot.y"
          :width="48 / points.length"
          :height="95 - dot.y"
          fill="currentColor"
        />
      </template>
      <g v-else fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round">
        <path :d="shape.solid" vector-effect="non-scaling-stroke" />
        <path :d="shape.bridge" stroke-dasharray="3 4" opacity=".48" vector-effect="non-scaling-stroke" />
        <path
          v-for="dot in shape.dots"
          :key="dot.i"
          :d="'M' + dot.x + ' ' + dot.y + 'h.001'"
          :stroke-width="mini ? 2 : dot.i === shape.dots[shape.dots.length - 1]?.i ? 5 : 3"
          vector-effect="non-scaling-stroke"
        />
      </g>
    </svg>
    <div v-else-if="!mini" class="note">{{ blank }}</div>
    <template v-if="!mini"
      ><div class="strip">
        <span v-for="p in points" :key="p.at" :data-state="p.state" :style="{ background: tones[p.state] }" />
      </div>
      <template v-if="point"
        ><div class="pointer" :style="{ left, display: 'block' }" />
        <div class="bucket-tip" :class="{ below }" :style="{ left: align }" role="tooltip">
          <b>{{ name }} · {{ stateLabel(point.state, zh) }}</b>
          <p>{{ label }}</p>
          <template v-if="point.state !== 'idle'">
            <div v-if="admin">
              {{ zh ? '请求数' : 'Requests' }} <b>{{ fmt(point.n) }}</b>
            </div>
            <div>
              {{ zh ? '成功率' : 'Success' }} <b>{{ display(point, 'success') }}</b>
            </div>
            <div>
              {{ zh ? '首字 P50' : 'TTFT P50' }} <b>{{ display(point, 'lat') }}</b>
            </div>
            <div>
              {{ zh ? '缓存率' : 'Cache' }} <b>{{ display(point, 'cache') }}</b>
            </div>
            <small v-if="point[field] == null">{{
              zh ? '该时段没有此指标的有效样本' : 'No measurement in this interval'
            }}</small>
          </template>
        </div></template
      ></template
    >
  </div>
</template>
