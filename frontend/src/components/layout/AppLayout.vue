<template>
  <div class="minimal-shell min-h-screen" :class="{ 'nav-pinned': nav.pinned }">
    <AppSidebar />
    <AppHeader>
      <template #actions><slot name="actions" /></template>
    </AppHeader>
    <main class="workspace" :class="{ 'workspace-admin': $route.path.startsWith('/admin/') }"><slot /></main>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { createNavigation, navigationKey } from './navigation'
import { computed, onMounted, provide } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const nav = createNavigation()
provide(navigationKey, nav)
const authStore = useAuthStore()
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
