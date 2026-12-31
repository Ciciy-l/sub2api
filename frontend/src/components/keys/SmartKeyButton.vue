<template>
  <button type="button" class="smart-key-button" :class="{ active }" :title="description" :aria-label="description" aria-haspopup="dialog">
    <Icon :name="active ? 'checkCircle' : 'sparkles'" size="sm" :stroke-width="1.8" aria-hidden="true" />
    {{ cn ? '智能密钥' : 'Smart key' }}
  </button>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
const props = defineProps<{ active: boolean }>()
const { locale } = useI18n()
const cn = computed(() => locale.value?.startsWith('zh'))
const description = computed(() => cn.value
  ? (props.active ? '智能密钥已开启，编辑策略' : '智能密钥未开启，查看设置')
  : (props.active ? 'Smart key on, edit policy' : 'Smart key off, view settings'))
</script>
<style scoped>
.smart-key-button { display: inline-flex; gap: 5px; align-items: center; justify-content: center; flex: none; border-radius: 8px; padding: 0 8px; min-height: 30px; white-space: nowrap; color: var(--leyia-quiet); font-size: 12px; font-weight: 500 }
.smart-key-button:hover, .active { color: var(--leyia-accent); background: var(--leyia-wash) }
.active:hover { box-shadow: inset 0 0 0 1px var(--leyia-accent) }
</style>
