<template>
  <AppLayout>
    <template #actions>
      <div class="flex items-center justify-end gap-4 text-sm text-gray-600 dark:text-dark-300">
        <router-link v-if="monitorEnabled" to="/monitor">{{ t('nav.channelStatus') }} ↗</router-link>
        <button type="button" @click="loadChannels" :disabled="loading" class="btn btn-ghost" :aria-label="t('common.refresh')" :title="t('common.refresh')">
          <Icon name="refresh" size="md" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
    </template>
    <div class="space-y-4">
      <div v-if="platforms.length" class="catalog-toolbar">
        <nav class="vendor-filters" :aria-label="locale==='zh'?'平台':'Platform'">
          <button v-for="item in ['', ...platforms]" :key="item" type="button" :aria-pressed="platform===item" @click="platform=item">
            {{ item ? platformLabel(item) : locale==='zh'?'全部':'All' }}
          </button>
        </nav>
        <CatalogViewSwitch v-model="view" />
      </div>
      <p v-if="loading && !channels.length">{{t('common.loading')}}</p>
      <p v-else-if="!visible.length && !loading">{{t('availableChannels.empty')}}</p>
      <article v-for="(channel,i) in visible" :key="channel.name+i" class="channel-section">
        <h2 class="text-lg font-semibold tracking-tight">{{channel.name}}</h2><p v-if="channel.description" class="mb-4 text-sm text-gray-500 dark:text-dark-300">{{channel.description}}</p>
        <section v-for="section in channel.platforms" :key="section.platform" class="mt-2">
          <div class="flex flex-wrap items-center gap-3">
            <span v-for="g in section.groups" :key="g.id" class="badge badge-primary flex-wrap max-w-full !whitespace-normal break-all">{{g.name}} · {{g.is_exclusive?(locale==='zh'?'专属组':'Private'):(locale==='zh'?'公开组':'Public')}}
              <s v-if="userGroupRates[g.id]!=null && userGroupRates[g.id]!==g.rate_multiplier" class="mx-1 text-gray-500">×{{g.rate_multiplier}}</s>
              <template v-if="userGroupRates[g.id]!=null && userGroupRates[g.id]!==g.rate_multiplier"> → {{locale==='zh'?'专属倍率':'Personal rate'}} </template>
              ×{{userGroupRates[g.id]??g.rate_multiplier}}
              <span v-if="g.peak_rate_enabled"> · {{g.peak_start}}–{{g.peak_end}} ×{{g.peak_rate_multiplier}}</span>
            </span>
          </div>
          <p v-if="!section.supported_models.length" class="mt-4">{{t('availableChannels.noModels')}}</p>
          <div v-else class="mt-4" :class="view === 'cards' ? 'tile-grid' : 'model-list'">
            <template v-for="m in section.supported_models" :key="m.name">
              <ModelTile :view="view" channel-only v-if="section.groups.length" :offers="asOffers(section,m)" />
              <span v-else>{{m.name}}</span>
            </template>
          </div>
        </section>
      </article>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'

import Icon from '@/components/icons/Icon.vue'
import ModelTile from '@/components/modelPlaza/ModelTile.vue'
import CatalogViewSwitch from '@/components/modelPlaza/CatalogViewSwitch.vue'
import { useCatalogView } from '@/components/modelPlaza/catalogView'
import type {UserChannelPlatformSection,UserSupportedModel} from '@/api/channels'
import {platformLabel} from '@/utils/platformColors'
import {getModelPlaza,type PlazaOfficialPricing,type ModelPlazaGroup} from '@/api/modelPlaza'
function asOffers(section:UserChannelPlatformSection,m:UserSupportedModel){
  return section.groups.map(g=>({group:{...g,user_rate_multiplier:userGroupRates.value[g.id]} as ModelPlazaGroup,model:{...m,official_pricing:refs.value.get(JSON.stringify([m.platform||section.platform,m.name]))??null}}))
}
import userChannelsAPI, { type UserAvailableChannel } from '@/api/channels'
import userGroupsAPI from '@/api/groups'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'


const { t,locale } = useI18n()
const appStore = useAppStore()

const channels = ref<UserAvailableChannel[]>([])
const userGroupRates = ref<Record<number, number>>({})
const view = useCatalogView('channels')
const platform = ref('')
const platforms = computed(()=>[...new Set(channels.value.flatMap(c=>c.platforms.map(s=>s.platform)))].sort())
const visible = computed(()=>channels.value.map(c=>({...c, platforms:c.platforms.filter(s=>!platform.value||platform.value===s.platform)})).filter(c=>c.platforms.length))
const refs = ref(new Map<string, PlazaOfficialPricing|null>())
let generation = 0
async function loadReferences(id:number) {
  if(appStore.cachedPublicSettings?.model_plaza_enabled !== true)return
  try {
    const {groups} = await getModelPlaza()
    const index = new Map<string, PlazaOfficialPricing|null>()
    for(const g of groups) for(const m of g.models){
      if(!m.official_pricing || m.pricing?.billing_mode!=='token')continue
      const key = JSON.stringify([m.platform||g.platform,m.name])
      // Conflicting catalog entries cannot safely serve as a reference.
      if(index.has(key) && JSON.stringify(index.get(key))!==JSON.stringify(m.official_pricing))index.set(key,null)
      else index.set(key,m.official_pricing)
    }
    if(id===generation && appStore.cachedPublicSettings?.model_plaza_enabled)refs.value=index
  } catch {
    if (id === generation) refs.value.clear()
  }
}
const loading = ref(false)
const monitorEnabled = computed(() => appStore.cachedPublicSettings?.channel_monitor_enabled === true)

async function loadChannels() {
  loading.value = true
  if (!appStore.cachedPublicSettings?.model_plaza_enabled) refs.value.clear()
  const id = ++generation
  try {
    // 渠道列表和用户专属倍率并发拉取。专属倍率失败不阻塞渠道展示——
    // 失败时只是无法渲染专属倍率角标，降级为仅显示默认倍率。
    const [list, rates] = await Promise.all([
      userChannelsAPI.getAvailable(),
      userGroupsAPI.getUserGroupRates().catch((err: unknown) => {
        console.error('Failed to load user group rates:', err)
        return {} as Record<number, number>
      }),
    ])
    channels.value = list.map(c=>({...c,platforms:c.platforms.filter(s=>s.groups.length>0)}))
    if(!platforms.value.includes(platform.value))platform.value=''
    void loadReferences(id)
    userGroupRates.value = rates
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
  } finally {
    loading.value = false
  }
}

onMounted(loadChannels)
</script>
