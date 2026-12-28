<template>
  <section class="card mt-5 space-y-3 p-5" data-testid="smart-key-admin">
    <h3 class="font-semibold">{{ cn ? '智能密钥' : 'Smart keys' }}</h3>
    <p class="text-sm text-gray-500 dark:text-gray-400">{{ cn ? '允许用户在同平台、同计费类型分组之间自动选组。关闭后已启用的智能密钥暂停推理，用户可自行改回普通密钥。请求记录保留 30 天。' : 'Allow routing across compatible groups. Pausing stops smart inference until users switch back to regular keys. Decisions are kept for 30 days.' }}</p>
    <div class="flex flex-wrap items-center gap-3">
      <div v-if="saved" class="mr-auto flex items-center gap-3 text-sm">
        <SmartSwitch v-model="enabled" :disabled="busy" :label="cn ? '启用智能密钥' : 'Enable smart keys'" />
        {{ cn ? '启用智能密钥' : 'Enable smart keys' }}
      </div>
      <span role="status" class="text-sm" :class="error ? 'text-red-500' : 'text-gray-500'">{{ !error && saved && saved.enabled !== enabled ? (cn ? '尚未保存' : 'Unsaved') : message }}</span>
      <button type="button" class="btn btn-secondary" :disabled="busy || (!error && !!saved && saved.enabled !== enabled)" @click="sync(false)">{{ cn ? '重新加载' : 'Reload' }}</button>
      <button type="button" class="btn btn-primary" :disabled="busy || error || !saved || enabled === saved.enabled" @click="sync(true)">{{ cn ? '保存' : 'Save' }}</button>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import SmartSwitch from '@/components/keys/SmartSwitch.vue'
import { apiClient } from '@/api/client'
const { locale } = useI18n()
const cn = computed(() => locale?.value?.startsWith('zh'))
const saved = ref<{enabled: boolean; revision: number}>()
const enabled = ref(false)
const busy = ref(false)
const error = ref(false)
const message = ref('')
async function sync(write: boolean) {
  if (busy.value || (write && (!saved.value || saved.value.enabled === enabled.value || error.value))) return
  busy.value = true
  error.value = false
  message.value = ''
  try {
    const path = '/admin/settings/leyia/smart-keys'
    const { data } = write ? await apiClient.put(path, { enabled: enabled.value, revision: saved.value?.revision }) : await apiClient.get(path)
    saved.value = data
    enabled.value = data.enabled
    if (write) message.value = cn.value ? '已保存' : 'Saved'
  } catch {
    error.value = true
    message.value = cn.value ? '配置不可用或已变更，请重新加载' : 'Unavailable or changed. Reload to check.'
  } finally { busy.value = false }
}
onMounted(() => sync(false))
</script>
