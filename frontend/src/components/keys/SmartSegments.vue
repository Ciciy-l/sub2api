<template>
  <div class="segments" role="group" :aria-label="label" :style="{ '--count': items.length, '--index': modelValue }">
    <button v-for="(item, index) in items" :key="index" type="button" :aria-pressed="modelValue === index"
      @click="emit('update:modelValue', index)">{{ item }}</button>
  </div>
</template>

<script setup lang="ts">
defineProps<{ label: string; items: string[]; modelValue: number }>()
const emit = defineEmits<{ 'update:modelValue': [index: number] }>()
</script>

<style scoped>
.segments { position: relative; display: grid; grid-template-columns: repeat(var(--count), minmax(0, 1fr)); padding: 4px; background: color-mix(in srgb, var(--leyia-rule) 48%, var(--leyia-surface)); border-radius: 12px; color: var(--leyia-quiet) }
.segments::before { content: ''; position: absolute; inset: 4px auto 4px 4px; width: calc((100% - 8px) / var(--count)); transform: translateX(calc(100% * var(--index))); border-radius: 8px; background: var(--leyia-surface); box-shadow: 0 1px 4px #17204720, 0 0 0 1px #17204708 }
button { position: relative; font-size: 13px; font-weight: 500; min-height: 34px; line-height: 1.3; border-radius: 8px; padding: 4px; overflow-wrap: anywhere }
button[aria-pressed=true] { color: var(--leyia-accent); font-weight: 600 }
button:enabled:hover { color: var(--leyia-accent) }
@media (prefers-reduced-motion: no-preference) { .segments::before { transition: transform .2s cubic-bezier(.25,.8,.2,1.06) } }
</style>
