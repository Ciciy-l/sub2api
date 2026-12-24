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
      <p v-if="loading">{{t('common.loading')}}</p>
      <p v-else-if="!channels.length">{{t('availableChannels.empty')}}</p>
      <article v-for="(channel,i) in channels" :key="channel.name+i" class="channel-section">
        <h2 class="text-lg font-semibold tracking-tight">{{channel.name}}</h2><p v-if="channel.description" class="mb-4 text-sm text-gray-500 dark:text-dark-300">{{channel.description}}</p>
        <section v-for="section in channel.platforms" :key="section.platform" class="mt-2">
          <div class="flex flex-wrap items-center gap-3">
            <span v-for="g in section.groups" :key="g.id" class="badge badge-primary">{{g.name}} · {{g.is_exclusive?(locale==='zh'?'专属组':'Private'):(locale==='zh'?'公开组':'Public')}} · {{g.subscription_type}}
              <s v-if="userGroupRates[g.id]!=null && userGroupRates[g.id]!==g.rate_multiplier" class="mx-1 text-gray-500">×{{g.rate_multiplier}}</s> ×{{userGroupRates[g.id]??g.rate_multiplier}}
              <span v-if="g.peak_rate_enabled"> · {{g.peak_start}}–{{g.peak_end}} ×{{g.peak_rate_multiplier}}</span>
            </span>
          </div>
          <p v-if="!section.supported_models.length" class="mt-4">{{t('availableChannels.noModels')}}</p>
          <div class="tile-grid mt-4" v-else>
            <template v-for="m in section.supported_models" :key="m.name">
              <ModelTile channel-only v-if="section.groups.length" :offers="asOffers(section,m)" />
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
import type {UserChannelPlatformSection,UserSupportedModel} from '@/api/channels'
import type {ModelPlazaGroup} from '@/api/modelPlaza'
function asOffers(section:UserChannelPlatformSection,m:UserSupportedModel){
  return section.groups.map(g=>({group:{...g,user_rate_multiplier:userGroupRates.value[g.id]} as ModelPlazaGroup,model:{...m,official_pricing:null}}))
}
import userChannelsAPI, { type UserAvailableChannel } from '@/api/channels'
import userGroupsAPI from '@/api/groups'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'


const { t,locale } = useI18n()
const appStore = useAppStore()

const channels = ref<UserAvailableChannel[]>([])
const userGroupRates = ref<Record<number, number>>({})
const loading = ref(false)
const monitorEnabled = computed(() => appStore.cachedPublicSettings?.channel_monitor_enabled === true)

async function loadChannels() {
  loading.value = true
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
    channels.value = list
    userGroupRates.value = rates
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
  } finally {
    loading.value = false
  }
}

onMounted(loadChannels)
</script>
