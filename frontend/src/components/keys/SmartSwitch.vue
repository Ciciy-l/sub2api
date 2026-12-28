<template>
  <button type="button" class="smart-switch" role="switch" :aria-checked="modelValue"
    :aria-label="label" :disabled="disabled" @click="emit('update:modelValue', !modelValue)">
    <span class="track" aria-hidden="true"><span class="knob" /></span>
  </button>
</template>

<script setup lang="ts">
defineProps<{ label: string; modelValue: boolean; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()
</script>

<style scoped>
.smart-switch { display: grid; flex: none; place-items: center; height: 40px; width: 44px; border-radius: 12px }
.track { display: flex; padding: 3px; width: 42px; height: 24px; border-radius: 20px; background: #939bb1 }
.knob { background: white; width: 18px; border-radius: 18px; box-shadow: 0 1px 3px #10162b30 }
[aria-checked=true] .track { background: #424be6 }
[aria-checked=true] .knob { transform: translateX(18px) }
.smart-switch:disabled { opacity: .48; cursor: not-allowed }
@media (prefers-reduced-motion: no-preference) {
  .track { transition: background-color .16s }
  .knob { transition: transform .18s cubic-bezier(.2,.8,.25,1.15), width .14s }
  .smart-switch:enabled:active .knob { width: 23px }
  [aria-checked=true]:enabled:active .knob { transform: translateX(13px) }
}
</style>
