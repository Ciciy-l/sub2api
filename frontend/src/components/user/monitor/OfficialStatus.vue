<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import Icon from '@/components/icons/Icon.vue'
import ProviderIcon from './ProviderIcon.vue'
const { locale } = useI18n()
const tr = (cn: string, en: string) => (locale.value === 'zh' ? cn : en)
const vendors = ['OpenAI', 'Claude', 'Google', 'DeepSeek', 'Grok']
const icons = ['openai', 'anthropic', 'gemini', 'deepseek', 'grok']
const urls = [
  'https://status.openai.com/',
  'https://status.claude.com/',
  'https://status.cloud.google.com/',
  'https://status.deepseek.com/',
  'https://status.x.ai/'
]
const scopes = [
  'Chat Completions · Responses · Images · Codex API · Embeddings',
  'Claude API',
  'Vertex Gemini API',
  'V4 Pro API · V4.1 Flash API',
  'Grok API · Chat · Imagine · Voice · Tools / Files / Batches'
]
type EventInfo = {
  title: string
  affected: string[]
  started?: string
  updated?: string
  stage?: string
  updates?: { stage?: string; at?: string; text?: string }[]
}
type Entry = {
  provider: string
  expires?: number
  state: string
  checked?: number
  updated?: string
  title?: string
  services?: { name: string; state: string }[]
  events?: EventInfo[]
}
const open = ref(false),
  picked = ref(''),
  shown = ref(''),
  data = ref<Entry[]>([]),
  failed = ref(false),
  now = ref(Date.now() / 1000)
const labels = computed<Record<string, string>>(() => ({
  failed: tr('获取失败', 'Fetch failed'),
  ok: tr('正常', 'Operational'),
  quiet: tr('暂无通报', 'No active notice'),
  unknown: tr('未知', 'Unknown'),
  stale: tr('更新延迟', 'Delayed'),
  issue: tr('异常', 'Incident'),
  loading: tr('更新中', 'Checking')
}))
function stage(s?: string) {
  return (
    (
      {
        investigating: tr('排查中', 'Investigating'),
        identified: tr('已定位', 'Identified'),
        monitoring: tr('恢复观察中', 'Monitoring'),
        SERVICE_DISRUPTION: tr('服务受影响', 'Disruption'),
        SERVICE_OUTAGE: tr('服务中断', 'Outage'),
        SERVICE_INFORMATION: tr('服务通报', 'Service notice')
      } as Record<string, string>
    )[s || ''] || ''
  )
}
function stamp(d?: number | string) {
  if (!d || !Number.isFinite(+new Date(d))) return ''
  return new Date(d).toLocaleString(locale.value, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false
  })
}
const rows = computed(() =>
  data.value
    .map((value) => {
      const i = vendors.findIndex((v) => v.toLowerCase() === value.provider)
      const state =
        failed.value ||
        (value.expires != null && (!Number.isFinite(value.expires) || now.value >= value.expires))
          ? 'stale'
          : value.state === 'quiet'
            ? 'ok'
            : Object.prototype.hasOwnProperty.call(labels.value, value.state)
              ? value.state
              : 'unknown'
      const events =
        state === 'issue' && Array.isArray(value.events)
          ? value.events.filter((e) => e?.title && Array.isArray(e.affected) && e.affected.length)
          : []
      const tone =
        state === 'issue'
          ? events.some((e) => e.stage === 'SERVICE_OUTAGE')
            ? 'of-down'
            : 'of-warn'
          : state === 'ok'
            ? 'of-ok'
            : 'of-stale'
      return { ...value, events, state, i, name: vendors[i], tone }
    })
    .filter((r) => r.i >= 0)
)
const delays = computed(() => rows.value.filter((r) => ['stale', 'failed'].includes(r.state)))
const alerts = computed(() =>
  rows.value.flatMap((r) => {
    if (!['stale', 'failed', 'issue'].includes(r.state) || (r.state !== 'issue' && delays.value.length > 1))
      return []
    const fallback: EventInfo = {
      title: r.state === 'issue' ? r.title || tr('API 服务受影响', 'API disruption') : labels.value[r.state],
      affected: [],
      updated: r.state === 'issue' ? r.updated : undefined
    }
    return (r.events.length ? r.events : [fallback]).map((e, i) => ({
      r,
      e,
      key: [r.provider, e.title, e.started, i].join('/'),
      steps: (Array.isArray(e.updates) ? e.updates : []).filter(
        (u) => u && stamp(u.at) && (stage(u.stage) || u.text)
      )
    }))
  })
)
const summary = computed(() => {
  const bad = rows.value.filter((r) => r.state === 'issue').length,
    ok = rows.value.filter((r) => r.state === 'ok').length,
    other = rows.value.length - ok - bad
  return [
    ok && ok + tr(' 家正常', ' operational'),
    bad && bad + tr(' 家受影响', ' affected'),
    other && other + tr(' 家待确认', ' unconfirmed')
  ]
    .filter(Boolean)
    .join(' · ')
})
function close() {
  open.value = false
  picked.value = ''
}
async function locate(provider: string) {
  open.value = true
  picked.value = provider
  await nextTick()
  const el = document.getElementById('vendor-' + provider)
  if (el) {
    el.focus({ preventScroll: true })
    el.scrollIntoView?.({ block: 'nearest' })
  }
}
let timer: number,
  clock: number,
  stopped = false,
  pending = false
async function refresh() {
  if (pending || stopped) return
  clearTimeout(timer)
  pending = true
  try {
    const res = await apiClient.get<Entry[]>('/channel-monitor-v2/official-status', { timeout: 4000 })
    if (!Array.isArray(res.data)) throw Error()
    data.value = res.data.filter((v) => v && typeof v.provider === 'string')
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    pending = false
    if (!stopped)
      timer = window.setTimeout(
        refresh,
        rows.value.some((v) => v.state === 'loading' || v.state === 'stale') ? 3000 : 15000
      )
  }
}
defineExpose({ refresh })
onMounted(() => {
  void refresh()
  clock = window.setInterval(() => {
    now.value = Date.now() / 1000
  }, 1000)
})
onUnmounted(() => {
  stopped = true
  clearTimeout(timer)
  clearInterval(clock)
})
</script>
<template>
  <div class="official" @keydown.esc="close">
    <div class="between heading status-head page-header">
      <div class="title-group">
        <h1 class="page-title">{{ tr('渠道状态', 'Channel status') }}</h1>
        <div v-if="rows.length" class="of-summary">
          <span class="of-caption">{{ tr('官方状态', 'Providers') }}</span>
          <div id="ofVendors" class="vendors">
            <button
              v-for="r in rows"
              :key="r.provider"
              class="of-vendor"
              :class="[r.tone, { problem: r.state !== 'ok' }]"
              :aria-pressed="picked === r.provider"
              :aria-label="r.name + ' · ' + labels[r.state]"
              :title="r.name + ' · ' + labels[r.state]"
              @click="locate(r.provider)"
            >
              <i :data-state="r.state" /><span
                :title="labels[r.state]"
                :aria-label="r.name + ' ' + labels[r.state]"
                >{{ r.name }}</span
              >
            </button>
          </div>
          <button id="ofShort" :aria-expanded="open" @click="open ? close() : (open = true)">
            {{ summary }}
          </button>
          <button
            id="ofAll"
            :aria-expanded="open"
            aria-controls="ofPanel"
            @click="open ? close() : (open = true)"
          >
            {{ open ? tr('收起全部', 'Collapse') : tr('展开全部', 'Expand')
            }}<Icon name="chevronDown" size="sm" />
          </button>
        </div>
        <small v-else-if="failed">{{ tr('官方状态获取失败', 'Status unavailable') }}</small>
      </div>
      <div class="controls"><slot /></div>
    </div>
    <section v-if="rows.length" id="liveState" :aria-label="tr('官方服务状态', 'Provider status')">
      <div id="ofAlerts" aria-live="polite">
        <div v-if="delays.length > 1" class="incident of-stale">
          <div class="inc-trigger">
            <span class="inc-title"
              ><b>{{ tr('官方状态暂未同步', 'Provider status unavailable') }}</b></span
            ><span class="inc-description">{{
              delays.map((r) => r.name + ' · ' + labels[r.state]).join(' / ')
            }}</span>
          </div>
        </div>
        <div
          v-for="a in alerts"
          :key="a.key"
          class="incident"
          :class="[a.r.tone, { alertline: a.r.state === 'issue' }]"
        >
          <component
            :is="a.steps.length ? 'button' : 'div'"
            class="inc-trigger"
            :aria-expanded="a.steps.length ? shown === a.key : undefined"
            @click="a.steps.length && (shown = shown === a.key ? '' : a.key)"
          >
            <span class="logo" :data-vendor="icons[a.r.i]"><ProviderIcon :provider="icons[a.r.i]" /></span>
            <span class="inc-copy"
              ><span class="inc-title"
                ><b>{{ a.r.name }} · {{ a.e.title }}</b
                ><span v-if="stage(a.e.stage)" class="of-chip">{{ stage(a.e.stage) }}</span></span
              >
              <span v-if="a.e.affected.length" class="inc-description">{{ a.e.affected.join(' · ') }}</span>
              <span v-else-if="a.r.state === 'stale' && a.r.checked" class="inc-description"
                >{{ tr('最近成功同步', 'Last successful sync') }} {{ stamp(a.r.checked * 1000) }}</span
              ></span
            >
            <span class="inc-right"
              ><small v-if="stamp(a.e.started)">{{ stamp(a.e.started) }} {{ tr('起', 'start') }}</small
              ><small v-if="stamp(a.e.updated)">{{ stamp(a.e.updated) }} {{ tr('更新', 'updated') }}</small>
              <span v-if="a.steps.length" class="inc-side"
                >{{ shown === a.key ? tr('收起详情', 'Collapse') : tr('事件进展', 'Updates')
                }}<Icon name="chevronDown" size="sm" /></span></span
          ></component>
          <div
            v-if="a.steps.length"
            class="of-fold"
            :class="{ reveal: shown === a.key }"
            :inert="shown !== a.key"
          >
            <div>
              <ol class="inc-list">
                <li v-for="(u, i) in a.steps" :key="i">
                  <time>{{ stamp(u.at) }}</time
                  ><strong>{{ stage(u.stage) }}</strong>
                  <p v-if="u.text">{{ u.text }}</p>
                </li>
              </ol>
            </div>
          </div>
        </div>
      </div>
      <div id="ofPanel" class="of-fold" :class="{ reveal: open }" :inert="!open">
        <div>
          <section class="of-body panel">
            <div class="of-grid">
              <article
                v-for="r in rows"
                :id="'vendor-' + r.provider"
                :key="r.provider"
                class="of-item"
                :class="{ picked: picked === r.provider }"
                tabindex="-1"
              >
                <div class="of-heading">
                  <span class="logo" :data-vendor="icons[r.i]"
                    ><ProviderIcon :provider="icons[r.i]" :size="16" /></span
                  ><a :href="urls[r.i]" target="_blank" rel="noopener noreferrer">{{ r.name }} ↗</a
                  ><strong :class="r.tone"><i :data-state="r.state" />{{ labels[r.state] }}</strong>
                </div>
                <template v-if="r.services?.length && ['issue', 'ok'].includes(r.state)"
                  ><div v-for="s in r.services" :key="s.name" class="svc-line">
                    <span>{{ s.name }}</span
                    ><span
                      class="of-issue"
                      :class="
                        s.state === 'issue'
                          ? 'of-warn'
                          : s.state === 'ok' || s.state === 'quiet'
                            ? 'of-ok'
                            : 'of-stale'
                      "
                      >{{ labels[s.state] || labels.unknown }}</span
                    >
                  </div></template
                >
                <p v-else>{{ scopes[r.i] }}</p>
                <a
                  v-if="r.i === 2"
                  href="https://aistudio.google.com/status"
                  target="_blank"
                  rel="noopener noreferrer"
                  >{{ tr('开发者版 Gemini API 状态页', 'Gemini Developer API status page') }} ↗</a
                >
                <small v-if="r.checked">{{ tr('获取', 'Checked') }} {{ stamp(r.checked * 1000) }}</small
                ><small v-if="stamp(r.updated) && r.state !== 'stale'"
                  >{{ tr('官方更新', 'Published') }} {{ stamp(r.updated) }}</small
                >
              </article>
            </div>
            <div class="of-note">
              <span>{{ summary }}</span
              ><span>{{
                tr('官方通报与渠道统计独立显示', 'Provider status and local traffic are independent')
              }}</span>
            </div>
          </section>
        </div>
      </div>
    </section>
  </div>
</template>
