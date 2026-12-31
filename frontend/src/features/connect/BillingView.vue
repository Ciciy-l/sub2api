<template>
<AppLayout>
  <section class="space-y-5">
    <BalanceNote />
    <div class="overview-metrics">
      <article v-for="[label,value] in metrics" :key="label" class="card"><span>{{label}}</span><strong>{{value}}</strong></article>
    </div>
    <nav class="flex flex-wrap items-center gap-4 text-sm">
      <router-link v-if="payment" to="/purchase" class="btn btn-primary">{{ zh?'充值':'Top up' }} ↗</router-link>
      <router-link v-if="subscription" to="/subscriptions" class="text-primary-700 dark:text-primary-300">{{t('nav.mySubscriptions')}}</router-link>
      <router-link to="/redeem" class="text-primary-700 dark:text-primary-300">{{t('nav.redeem')}}</router-link>
      <router-link to="/usage" class="text-primary-700 dark:text-primary-300">{{t('nav.usage')}}</router-link>
      <button class="ml-auto text-sm" :disabled="loading" @click="load">{{t('common.refresh')}}</button>
    </nav>
    <article class="card p-5" v-if="payment">
      <header class="flex items-center justify-between gap-2"><h2 class="text-lg font-semibold">{{zh?'最近订单':'Recent orders'}}</h2><router-link class="text-primary-600 dark:text-primary-300" to="/orders">{{ t('nav.myOrders') }} →</router-link></header>
      <p v-if="!orders.length" class="py-8 text-center text-sm">{{loading?t('common.loading'):failed?(zh?'订单读取失败':'Orders unavailable'):(zh?'暂无订单':'No orders')}}</p>
      <router-link v-for="row in orders" :key="row.id" class="mt-3 flex flex-wrap justify-between gap-2 border-t pt-3 text-sm" to="/orders"><time>{{new Date(row.created_at).toLocaleDateString()}}</time><span>{{ row.payment_type }} · {{row.status}}</span><b>{{row.currency}} {{row.pay_amount}}</b></router-link>
    </article>
    <p class="text-sm text-gray-500 dark:text-dark-300">{{zh?'消费按用量记录统计。支付订单按原币种显示，订阅或赠送额度可能使余额变动与消费不同。':'Usage totals and balance changes can differ due to subscriptions or credits. Orders retain their original currency.'}}</p>
  </section>
</AppLayout>
</template>
<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {useI18n} from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import {useAuthStore} from '@/stores/auth'
import {usageAPI,type UserDashboardStats} from '@/api/usage'
import {paymentAPI} from '@/api/payment'
import type {PaymentOrder} from '@/types/payment'
import {isFeatureFlagEnabled,FeatureFlags} from '@/utils/featureFlags'
import BalanceNote from './BalanceNote.vue'
const {t,locale}=useI18n(),zh=computed(()=>locale.value==='zh'),auth=useAuthStore()
const payment=computed(()=>isFeatureFlagEnabled(FeatureFlags.payment)),subscription=computed(()=>isFeatureFlagEnabled(FeatureFlags.subscription))
const stats=ref<UserDashboardStats>(),orders=ref<PaymentOrder[]>([]),loading=ref(false),failed=ref(false)
const money=(n?:number)=>n==null?'—':'$'+n.toFixed(2)
const metrics=computed(()=>[[t('dashboard.balance'),money(auth.user?.balance)],[zh.value?'今日消费':'Today',money(stats.value?.today_actual_cost)],[t('usage.totalSpend'),money(stats.value?.total_actual_cost)],[t('dashboard.requests'),stats.value?.total_requests?.toLocaleString()??'—']])
async function load(){
  loading.value=true; failed.value=false;orders.value=[]
  await Promise.allSettled([auth.refreshUser(),usageAPI.getDashboardStats().then(v=>stats.value=v).catch(()=>stats.value=undefined),payment.value?paymentAPI.getMyOrders({page:1,page_size:5}).then(v=>orders.value=v.data.items??[]).catch(()=>failed.value=true):null]);loading.value=false
}
onMounted(load)
</script>
