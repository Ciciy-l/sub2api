<template>
  <button type="button" class="shortcut-star" :data-shortcut="item.path" :title="label"
    :aria-label="label" :aria-pressed="selected" @click.stop="nav.toggleShortcut(item.path)">
    <svg viewBox="0 0 24 24" width="16" height="16" :fill="selected ? 'currentColor' : 'none'" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round" aria-hidden="true">
      <path d="m12 2 3 6.4 7 1-5 5 1.2 7-6.2-3.3-6.2 3.3 1.2-7-5-5 7-1Z"/>
    </svg>
  </button>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useNavigation, type Shortcut } from './navigation'
const props = defineProps<{ item: Shortcut }>()
const nav = useNavigation()
const { t } = useI18n()
const selected = computed(() => nav.shortcuts.some(link => link.path === props.item.path))
const label = computed(() => t(selected.value ? 'nav.removeShortcut' : 'nav.addShortcut') + ' · ' + props.item.label)
</script>
