<template>
  <section class="card p-5 sm:p-6" aria-labelledby="official-title">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 id="official-title" class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.leyia.officialTitle') }}</h2>
    </div>
    <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">{{t('admin.settings.leyia.officialHint')}}</p>
    <template v-if="draft && saved">
      <fieldset :disabled="busy" class="mt-3 min-w-0 divide-y divide-gray-100 dark:divide-dark-700">
        <label v-for="key in keys" :key="key" class="flex items-center justify-between gap-4 py-3 text-sm">
          {{ t('admin.settings.leyia.' + key) }}
          <input v-model="draft[key]" :aria-label="t('admin.settings.leyia.' + key)" role="switch" type="checkbox" class="h-6 w-11 shrink-0 cursor-pointer appearance-none rounded-full bg-gray-300 p-0.5 transition-colors before:block before:h-5 before:w-5 before:rounded-full before:bg-white before:shadow-sm before:transition-transform checked:bg-primary-600 checked:before:translate-x-5 disabled:cursor-not-allowed disabled:opacity-60" />
        </label>
        <label class="flex items-center justify-between py-3 text-sm">
          {{ t('admin.settings.leyia.interval') }}
          <select v-model.number="draft.interval" class="input w-28">
            <option v-for="n in [60,120,300]" :key="n" :value="n">{{n}} s</option>
          </select>
        </label>
      </fieldset>
    </template>
    <div class="mt-3 flex flex-wrap items-center gap-3">
      <p role="status" class="mr-auto text-sm" :class="error ? 'text-red-600' : 'text-gray-500 dark:text-gray-400'">{{ t('admin.settings.leyia.' + (error || (busy ? 'pending' : dirty ? 'unsaved' : status))) }}</p>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="load">{{ t('admin.settings.leyia.reload') }}</button>
      <button v-if="saved" type="button" class="btn btn-primary" :disabled="busy || !dirty || !!error" @click="save">{{ t('admin.settings.leyia.save') }}</button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
const { t } = useI18n()
const keys = ['enabled','openai','claude','google','deepseek','grok'] as const
type Payload = Record<typeof keys[number], boolean> & { interval: number; revision: number }
type Settings = Payload
const path = '/admin/settings/leyia/official-status'
const saved = ref<Settings>()
const draft = ref<Payload>()
const busy = ref(false)
const status = ref('current')
const error = ref('')
const dirty = computed(() => !!draft.value && !!saved.value && [...keys, 'interval' as const].some(k => draft.value?.[k] !== saved.value?.[k]))
function apply(data: Settings) {
  saved.value = data
  draft.value = {...data}
}
async function load() {
  busy.value = true
  error.value = ''
  try {
    apply((await apiClient.get<Settings>(path)).data)
    status.value = 'current'
  } catch { error.value = 'failed' }
  finally { busy.value = false }
}
async function save() {
  if (busy.value || !dirty.value || error.value) return
  busy.value = true
  try {
    apply((await apiClient.put<Settings>(path, { ...draft.value })).data)
    status.value = 'success'
  } catch (e) {
    error.value = (e as {status?: number})?.status === 409 ? 'conflict' : 'failed'
  } finally { busy.value = false }
}
onMounted(load)
</script>
