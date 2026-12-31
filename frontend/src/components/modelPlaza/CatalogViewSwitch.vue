<template>
  <div class="catalog-switch" role="group" :aria-label="zh ? '显示方式' : 'View'"
    :class="{ 'show-list': modelValue === 'list' }" @keydown="onKey">
    <button v-for="mode in modes" :key="mode" type="button" :aria-pressed="mode === modelValue"
      :aria-label="mode === 'cards' ? (zh ? '卡片' : 'Cards') : (zh ? '列表' : 'List')" :data-view="mode" @click="emit('update:modelValue', mode)">
      <Icon v-if="mode === 'cards'" name="grid" size="sm" aria-hidden="true" />
      <svg v-else width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.5" aria-hidden="true">
        <path d="M2 3h1m3 0h8M2 8h1m3 0h8M2 13h1m3 0h8" />
      </svg>
      <span>{{ mode === 'cards' ? (zh ? '卡片' : 'Cards') : (zh ? '列表' : 'List') }}</span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { CatalogView } from './catalogView'

const props = defineProps<{ modelValue: CatalogView }>()
const emit = defineEmits<{ 'update:modelValue': [value: CatalogView] }>()
const { locale } = useI18n()
const zh = computed(() => locale.value === 'zh')
const modes = ['cards', 'list'] as const
function onKey(e: KeyboardEvent) {
  if (e.altKey || e.ctrlKey || e.metaKey || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) return
  e.preventDefault()
  const next = e.key === 'Home' ? 'cards' : e.key === 'End' ? 'list' : props.modelValue === 'cards' ? 'list' : 'cards'
  emit('update:modelValue', next)
  const root = e.currentTarget as HTMLElement
  root.querySelector<HTMLButtonElement>('[data-view="' + next + '"]')?.focus({ preventScroll: true })
}
</script>

<style scoped>
.catalog-switch {
  position: relative; display: inline-grid; grid-template-columns: repeat(2, 1fr);
  padding: 3px; border-radius: 12px; background: color-mix(in srgb, var(--leyia-rule) 55%, var(--leyia-surface));
  color: var(--leyia-quiet); margin-inline-start: auto; flex: none;
}
.catalog-switch::before {
  content: ''; position: absolute; inset: 3px auto 3px 3px; width: calc(50% - 3px);
  border-radius: 9px; background: var(--leyia-surface); pointer-events: none;
  box-shadow: 0 1px 3px #16204d1c, 0 0 0 1px #16204d09;
}
.show-list::before { transform: translateX(100%) }
button { display: flex; position: relative; align-items: center; justify-content: center; gap: 6px; min-height: 34px; padding: 0 12px; border-radius: 9px; font-size: 13px; font-weight: 500 }
button:is(:hover, [aria-pressed=true]) { color: var(--leyia-accent) }
button:focus-visible { outline-offset: -2px }
@media (prefers-reduced-motion: no-preference) {
  .catalog-switch::before { transition: transform 190ms cubic-bezier(.22,.95,.32,1.08), scale 120ms ease }
  .catalog-switch:active::before { scale: 1.06 .95 }
}
@media (max-width: 520px) {
  button { min-width: 40px; min-height: 38px }
  button span { display: none }
}
@media (pointer: coarse) { button { min-height: 40px } }
</style>
