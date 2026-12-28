<template>
  <aside v-if="!hidden" class="card flex flex-wrap items-center justify-between gap-3 p-4 text-sm">
    <b>{{ zh?'首次调用':'First request' }}</b>
    <router-link to="/keys">01&#x3000;{{ t('nav.apiKeys') }}</router-link>
    <router-link to="/connect">02&#x3000;{{ t('nav.connect') }}</router-link>
    <router-link v-if="!auth.isSimpleMode" to="/usage">03&#x3000;{{t('nav.usage')}}</router-link>
    <button class="btn btn-ghost" @click="skip">{{zh?'跳过':'Skip'}} ×</button>
  </aside>
</template>
<script setup lang="ts">
import {ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAuthStore} from '@/stores/auth'
const {t,locale}=useI18n(),zh=locale.value==='zh',auth=useAuthStore(),hidden=ref(false)
const key='leyia.intro.'+auth.user?.id
try{hidden.value=localStorage.getItem(key)==='1'}catch{ /* private browsing */ }
function skip(){hidden.value=true;try{localStorage.setItem(key,'1')}catch{ /* session only */ }}
</script>
