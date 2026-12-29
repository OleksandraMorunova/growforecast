<script setup lang="ts">
const colorMode = useColorMode()
const { ot } = useOpsLocale()
const dark = computed(() => colorMode.value === 'dark')
let transitionTimer: ReturnType<typeof setTimeout> | undefined
function toggle() {
  const root = document.documentElement
  root.classList.add('theme-transition')
  colorMode.preference = dark.value ? 'light' : 'dark'
  clearTimeout(transitionTimer)
  transitionTimer = setTimeout(() => root.classList.remove('theme-transition'), 500)
}
onBeforeUnmount(() => clearTimeout(transitionTimer))
</script>
<template>
  <button class="focus-ring grid size-9 place-items-center rounded-full border border-current/20 transition hover:bg-current/5" type="button" :aria-label="dark ? ot('themeLight') : ot('themeDark')" :title="dark ? ot('themeLight') : ot('themeDark')" @click="toggle">
    <Transition name="theme-icon" mode="out-in"><svg v-if="dark" key="sun" viewBox="0 0 24 24" fill="none" class="size-[18px]" aria-hidden="true"><circle cx="12" cy="12" r="3.5" stroke="currentColor" stroke-width="1.7"/><path d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>
    <svg v-else key="moon" viewBox="0 0 24 24" fill="none" class="size-[18px]" aria-hidden="true"><path d="M20 15.6A8 8 0 0 1 8.4 4 8.2 8.2 0 1 0 20 15.6Z" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/></svg></Transition>
  </button>
</template>

<style scoped>
.theme-icon-enter-active,.theme-icon-leave-active{transition:opacity .16s ease,transform .16s ease}.theme-icon-enter-from{opacity:0;transform:rotate(-25deg) scale(.7)}.theme-icon-leave-to{opacity:0;transform:rotate(25deg) scale(.7)}
</style>
