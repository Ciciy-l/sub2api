<template>
  <div class="space-y-5">
    <!-- 页头(独立形态下展示标题;后台形态 AppHeader 已有页面标题) -->
    <div v-if="!embedded">
      <h1 class="text-2xl font-bold tracking-tight text-gray-900 dark:text-white sm:text-3xl">{{ t('modelPlaza.title') }}</h1>
      <p class="mt-1.5 text-sm text-gray-500 dark:text-dark-400">{{ t('modelPlaza.description') }}</p>
    </div>

    <!-- 未登录提示 -->
    <p
      v-if="!isAuthenticated"
      class="flex items-center gap-1.5 text-xs text-gray-400 dark:text-dark-500"
    >
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>

    <!-- 加载/错误/空 -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <template v-else>
      <div class="catalog-controls">
        <input v-model="searchQuery" class="input" type="search" :placeholder="zh?'搜索模型名称':'Search models'" />
        <div v-segment class="type-switch">
          <button v-for="kind in kinds" :key="kind" :aria-pressed="type===kind" @click="type=kind">{{ kindLabels[kind] }}</button>
        </div>
        <select v-model="selectedGroupId" aria-label="Channel filter"><option value="all">{{ zh?'全部渠道':'All channels' }}</option><option v-for="g in groupOptions" :key="g.id" :value="g.id">{{ g.name }}</option></select>
        <select v-model="selectedRate" aria-label="Rate"><option value="all">{{ zh?'全部倍率':'All rates' }}</option><option v-for="r in rates" :key="r" :value="r">×{{ r }}</option></select>
      </div>
      <div class="catalog-toolbar">
        <nav class="vendor-filters catalog-vendors" :aria-label="zh ? '厂商' : 'Vendors'">
          <button v-for="brand in ['all', ...platforms]" :key="brand" :aria-pressed="selectedPlatform===brand" @click="selectedPlatform=brand">
            <PlatformIcon v-if="brand!=='all'" :platform="brand as GroupPlatform" size="xs" />{{ brand==='all' ? (zh?'全部':'All') : platformLabel(brand) }} <small>{{ counts[brand]||0 }}</small>
          </button>
        </nav>
        <CatalogViewSwitch v-model="view" />
      </div>
      <section v-for="section in sections" :key="section.brand" class="vendor-section">
        <h2><PlatformIcon :platform="section.brand as GroupPlatform" size="sm" />{{ platformLabel(section.brand) }} <small>{{ section.models.length }}</small></h2>
        <div :class="view === 'cards' ? 'tile-grid' : 'model-list'">
          <ModelTile :view="view" v-for="entry in section.models" :key="entry.key+':'+entry.offers.map(o=>o.group.id).join(',')" :offers="entry.offers" />
        </div>
      </section>
      <p v-if="!sections.length" class="card p-10 text-center">{{ t('modelPlaza.noSearchResult') }} <button class="btn btn-secondary" @click="reset">{{ t('common.reset') }}</button></p>
    </template>
    <footer v-if="descriptionHtml" class="plaza-description text-xs text-gray-500" v-html="descriptionHtml"></footer>
  </div>
</template>

<script setup lang="ts">
import { vSegment } from '@/components/common/segment'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import ModelTile from './ModelTile.vue'
import CatalogViewSwitch from './CatalogViewSwitch.vue'
import { useCatalogView } from './catalogView'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import type {GroupPlatform} from '@/types'
import {platformLabel} from '@/utils/platformColors'
import type {PlazaModel} from '@/api/modelPlaza'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>()

const { t, locale } = useI18n()
const zh=computed(()=>locale.value==='zh')
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)

const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
const view = useCatalogView('plaza')
const searchQuery = ref('')



const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

const platforms = computed(() =>
  [...new Set((props.response?.groups ?? []).flatMap(g => g.models.map(m=>m.platform||g.platform)).filter(Boolean))].sort()
)

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platform: g.platform,
    rate: effectiveRate(g)
  }))
)

/** 全量生效倍率;当前组合下不可用的项由 FilterBar 置灰而非隐藏。 */
const rates = computed(() =>
  [...new Set((props.response?.groups ?? []).map(effectiveRate))].sort((a, b) => a - b)
)

/** 数据刷新后选中的倍率可能不复存在,重置为全部。 */
watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})

const filteredGroups = computed(() => {
  let groups = props.response?.groups ?? []
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.filter((g) => effectiveRate(g) === selectedRate.value)
  }
  // 模型名搜索:分组内只留命中的模型,整组无命中则隐藏该分组。
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((m) => m.name.toLowerCase().includes(q)) }))
      .filter((g) => g.models.length > 0)
  }
  // 专属倍率会改变生效值,不能只依赖后端按默认倍率的排序。
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})
const type=ref('all')
const kindLabels=computed<Record<string,string>>(()=>zh.value?{all:'全部',token:'Token',image:'图片',video:'视频',per_request:'按次'}:{all:'All',token:'Token',image:'Image',video:'Video',per_request:'Request'})
const kinds=computed(()=>['all',...new Set((props.response?.groups??[]).flatMap(g=>g.models.map(m=>m.pricing?.billing_mode||'')).filter(Boolean))])
const entries=computed(()=>{
  const map=new Map<string,{key:string;brand:string;offers:{group:ModelPlazaGroup;model:PlazaModel}[]}>()
  for(const group of filteredGroups.value) for(const model of group.models){
    if(type.value!=='all' && model.pricing?.billing_mode!==type.value)continue
    const brand=model.platform||group.platform, key=brand+':'+model.name
    if(!map.has(key))map.set(key,{key,brand,offers:[]})
    map.get(key)!.offers.push({group,model})
  }
  return [...map.values()]
})
const counts=computed(()=>Object.fromEntries(['all',...platforms.value].map(b=>[b,entries.value.filter(e=>b==='all'||e.brand===b).length])))
const sections=computed(()=>platforms.value.filter(b=>counts.value[b]&&(selectedPlatform.value==='all'||selectedPlatform.value===b)).map(brand=>({brand,models:entries.value.filter(e=>e.brand===brand)})))
function reset(){type.value='all';selectedGroupId.value='all';selectedPlatform.value='all';selectedRate.value='all';searchQuery.value=''}
</script>

<style scoped>
.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
