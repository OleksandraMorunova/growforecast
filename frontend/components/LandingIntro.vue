<script setup lang="ts">
const visible = ref(false)
onMounted(() => {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches || sessionStorage.getItem('gf-intro-seen')) return
  visible.value = true
  sessionStorage.setItem('gf-intro-seen', '1')
  window.setTimeout(() => { visible.value = false }, 1350)
})
</script>

<template>
  <Transition name="intro">
    <div v-if="visible" class="fixed inset-0 z-[100] grid place-items-center bg-cream" aria-hidden="true">
      <div class="flex items-center gap-4">
        <svg class="h-16 w-8 text-moss-600" viewBox="0 0 32 64" fill="none"><path class="intro-line" d="M16 62C16 45 15 30 16 9M16 34C10 29 7 24 6 18M16 24C21 19 24 14 25 8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/><circle cx="16" cy="61" r="2" fill="currentColor"/></svg>
        <span class="intro-word text-2xl font-semibold">GrowForecast</span>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.intro-line { stroke-dasharray: 120; animation: intro-stem 1s cubic-bezier(.22,1,.36,1) both; }
.intro-word { animation: intro-word .65s .25s ease both; }
.intro-leave-active { transition: opacity .25s ease; }
.intro-leave-to { opacity: 0; }
</style>
