<template>
  <div v-if="!auth.isSimpleMode && user && user.balance != null && (user.balance<=0 || (user.balance_notify_threshold!=null && user.balance<=user.balance_notify_threshold))" class="flex flex-wrap justify-between gap-3 rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-100" role="status">
    <span>{{locale==='zh'?'余额提醒 · 可用':'Low balance · available'}} {{ '$'+user.balance.toFixed(2) }}</span><router-link v-if="isFeatureFlagEnabled(FeatureFlags.payment)" to="/purchase">{{ locale==='zh'?'前往充值':'Top up' }} →</router-link>
  </div>
</template>
<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAuthStore} from '@/stores/auth'
import {isFeatureFlagEnabled,FeatureFlags} from '@/utils/featureFlags'
const {locale}=useI18n(),auth=useAuthStore(),user=computed(()=>auth.user)
</script>
