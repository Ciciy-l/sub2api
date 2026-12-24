<template>
  <span aria-hidden="true" class="menu-svg" :class="{ 'menu-art': icon.art }" v-html="icon.html"></span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { renderMenuIcon } from '@/utils/menuIcon'

const props = defineProps<{ svg: string }>()
const icon = computed(() => renderMenuIcon(props.svg))
</script>

<style scoped>
.menu-svg :deep(svg) { display:block; width:100%; height:100% }
.menu-art :deep(svg) { filter:drop-shadow(0 0 0.8px rgb(15 23 42 / 65%)) }
.dark .menu-art :deep(svg) { filter:drop-shadow(0 0 0.8px rgb(255 255 255 / 75%)) }
</style>
