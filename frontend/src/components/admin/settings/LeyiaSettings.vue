<template>
  <section class="card p-5 sm:p-6" aria-labelledby="leyia-title">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 id="leyia-title" class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.leyia.title') }}</h2>
      <span v-if="saved" class="rounded-md bg-gray-100 px-2 py-1 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300">{{ t(saved.cleanup_only ? 'admin.settings.leyia.cleanup' : saved.revision ? 'admin.settings.leyia.savedSource' : 'admin.settings.leyia.defaults') }}</span>
    </div>
    <template v-if="draft && saved">
      <p v-if="saved.cleanup_only" class="mt-3 text-sm text-amber-600">{{ t('admin.settings.leyia.readonly') }}</p>
      <fieldset :disabled="busy || saved.cleanup_only" class="mt-3 min-w-0 divide-y divide-gray-100 dark:divide-dark-700">
        <label v-for="key in keys" :key="key" class="flex items-center justify-between gap-4 py-4">
          <span class="min-w-0">
            <span class="block text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.settings.leyia.' + key) }}</span>
            <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t(key === 'body' ? 'admin.settings.leyia.owner' : 'admin.settings.leyia.admin') }}</span>
          </span>
          <input v-model="draft[key]" :aria-label="t('admin.settings.leyia.' + key)" role="switch" type="checkbox" class="h-6 w-11 shrink-0 cursor-pointer appearance-none rounded-full bg-gray-300 p-0.5 transition-colors before:block before:h-5 before:w-5 before:rounded-full before:bg-white before:shadow-sm before:transition-transform checked:bg-primary-600 checked:before:translate-x-5 disabled:cursor-not-allowed disabled:opacity-60" />
        </label>
        <div class="py-4">
          <label class="flex flex-wrap items-center justify-between gap-3 text-sm font-medium text-gray-900 dark:text-white">
            {{ t('admin.settings.leyia.retention') }}
            <input v-model.number="draft.days" type="number" inputmode="numeric" min="1" max="3650" step="1" class="input w-28" />
          </label>
          <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.settings.leyia.warning') }}</p>
          <p v-if="!valid" role="alert" class="mt-2 text-sm text-red-600">{{ t('admin.settings.leyia.invalid') }}</p>
        </div>
      </fieldset>
    </template>
    <div class="mt-3 flex flex-wrap items-center gap-3">
      <p role="status" class="mr-auto text-sm" :class="error ? 'text-red-600' : 'text-gray-500 dark:text-gray-400'">{{ t('admin.settings.leyia.' + (error || (busy ? 'pending' : dirty ? 'unsaved' : status))) }}</p>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="load">{{ t('admin.settings.leyia.reload') }}</button>
      <button v-if="saved && !saved.cleanup_only" type="button" class="btn btn-primary" :disabled="busy || !dirty || !valid || !!error" @click="save">{{ t('admin.settings.leyia.save') }}</button>
    </div>
  </section>
  <OfficialStatusSettings />
  <SmartKeySettings v-if="saved && !saved.cleanup_only" />
</template>

<script setup lang="ts">
import OfficialStatusSettings from './OfficialStatusSettings.vue'
import SmartKeySettings from './SmartKeySettings.vue'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
const { t } = useI18n()
const keys = ['body', 'attempts', 'upstream'] as const
type Payload = Record<typeof keys[number], boolean> & { days: number; revision: number }
type Settings = Payload & { cleanup_only: boolean }
const path = '/admin/settings/leyia'
const saved = ref<Settings>()
const draft = ref<Payload>()
const busy = ref(false)
const status = ref('current')
const error = ref('')
const valid = computed(() => !!draft.value && Number.isInteger(draft.value.days) && draft.value.days >= 1 && draft.value.days <= 3650)
const dirty = computed(() => !!draft.value && !!saved.value && [...keys, 'days' as const].some(k => draft.value?.[k] !== saved.value?.[k]))
function apply(data: Settings) {
  const { body, attempts, upstream, days, revision } = data
  saved.value = data
  draft.value = { body, attempts, upstream, days, revision }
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
  if (busy.value || !valid.value || !dirty.value || saved.value?.cleanup_only) return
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
