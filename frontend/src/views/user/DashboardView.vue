<template>
  <AppLayout>
    <div class="account-overview space-y-5">
      <div v-if="loading" class="flex items-center justify-center py-12"><LoadingSpinner /></div>
      <template v-else-if="stats">
        <BalanceNote />
        <FirstSteps v-if="stats.total_requests === 0" />
        <section class="overview-metrics" @pointermove="lightBalance">
          <article v-for="item in metrics" :key="item.label" class="card">
            <div>{{ item.label }}</div><strong>{{ item.value }}</strong><small>{{ item.hint }}</small>
          </article>
        </section>
        <UserDashboardStats :stats="stats" :is-simple="authStore.isSimpleMode" :platform-quotas="platformQuotas" />
        <Recent v-if="stats.total_requests>0" :rows="recentUsage" :loading="loadingUsage" />

        <UserDashboardCharts v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity" :loading="loadingCharts" :trend="trendData" :models="modelStats" @dateRangeChange="loadCharts(); loadRecent()" @granularityChange="loadCharts" @refresh="refreshAll" />
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
// A subtle pointer highlight confined to the balance tile.
function lightBalance(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const tile = (event.currentTarget as HTMLElement).firstElementChild as HTMLElement | null
  if (!tile?.contains(event.target as Node)) return
  const rect = tile.getBoundingClientRect()
  tile.style.setProperty('--light-x', (event.clientX - rect.left) + 'px')
  tile.style.setProperty('--light-y', (event.clientY - rect.top) + 'px')
}
import BalanceNote from '@/features/connect/BalanceNote.vue'
import FirstSteps from '@/features/connect/FirstSteps.vue'
import { useI18n } from 'vue-i18n'
import { ref, computed, onMounted } from 'vue'; import { useAuthStore } from '@/stores/auth'; import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'; import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'; import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import Recent from '@/features/insights/Recent.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const authStore = useAuthStore(); const user = computed(() => authStore.user)
const stats = ref<UserStatsType | null>(null); const loading = ref(false); const loadingUsage = ref(false); const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([]); const modelStats = ref<ModelStat[]>([]); const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)

const { t } = useI18n()
const metrics = computed(() => {
  const s = stats.value
  if (!s) return []
  const read = s.total_cache_read_tokens || 0
  const total = read + (s.total_cache_creation_tokens || 0) + (s.total_input_tokens || 0)
  const dollars = (value: number) => '$' + Number(value || 0).toFixed(2)
  return [
    authStore.isSimpleMode
      ? { label: t('nav.apiKeys'), value: s.total_api_keys, hint: t('common.active') + ' ' + s.active_api_keys }
      : { label: t('dashboard.balance'), value: dollars(user.value?.balance || 0), hint: t('dashboard.apiKeys') + ' ' + s.active_api_keys + ' / ' + s.total_api_keys },
    { label: t('usage.totalSpend'), value: dollars(s.total_actual_cost), hint: t('usage.todayLabel') + ' ' + dollars(s.today_actual_cost) },
    { label: t('dashboard.requests'), value: s.total_requests?.toLocaleString(), hint: t('usage.todayLabel') + ' ' + (s.today_requests || 0) },
    { label: t('usage.cacheReadRatio'), value: total ? (read * 100 / total).toFixed(1) + '%' : '—', hint: t('usage.byInput') }
  ]
})
const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000))); const endDate = ref(formatDateLocalInput(new Date())); const granularity = ref('day')

const loadStats = async () => { loading.value = true; try { await authStore.refreshUser(); stats.value = await usageAPI.getDashboardStats() } catch (error) { console.error('Failed to load dashboard stats:', error) } finally { loading.value = false } }
const loadCharts = async () => { loadingCharts.value = true; try { const res = await Promise.all([usageAPI.getDashboardTrend({ start_date: startDate.value, end_date: endDate.value, granularity: granularity.value as any }), usageAPI.getDashboardModels({ start_date: startDate.value, end_date: endDate.value })]); trendData.value = res[0].trend || []; modelStats.value = res[1].models || [] } catch (error) { console.error('Failed to load charts:', error) } finally { loadingCharts.value = false } }
const loadRecent = async () => { loadingUsage.value = true; try { const res = await usageAPI.getByDateRange(startDate.value, endDate.value); recentUsage.value = res.items.slice(0, 5) } catch (error) { console.error('Failed to load recent usage:', error) } finally { loadingUsage.value = false } }
const loadPlatformQuotas = async () => { try { const data = await getMyPlatformQuotas(); platformQuotas.value = data.platform_quotas ?? [] } catch (error) { console.warn('Failed to load platform quotas:', error); platformQuotas.value = [] } }
const refreshAll = () => { loadStats(); loadCharts(); loadRecent(); loadPlatformQuotas() }

onMounted(() => { refreshAll() })
</script>
