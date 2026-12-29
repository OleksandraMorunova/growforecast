<script setup lang="ts">
const props = defineProps<{ error: { statusCode?: number; statusMessage?: string } }>()
const { t } = useLocale()
const is404 = computed(() => props.error?.statusCode === 404)
const goHome = () => clearError({ redirect: '/' })
const goApp = () => clearError({ redirect: '/app' })
useSeoMeta({ title: () => `${props.error?.statusCode || 500} | GrowForecast`, robots: 'noindex, nofollow' })
</script>

<template>
  <main class="error-page grid min-h-screen place-items-center overflow-hidden bg-[#141612] px-5 text-stone-100">
    <div class="relative z-10 max-w-xl text-center">
      <div class="error-orbit mx-auto grid size-40 place-items-center rounded-full border border-moss-300/20 bg-moss-300/[.04] sm:size-52"><span class="error-ring absolute size-64 rounded-full border border-moss-300/10"/><span class="error-dot error-dot-a"/><span class="error-dot error-dot-b"/>
        <svg viewBox="0 0 120 120" class="size-28 sm:size-36" aria-hidden="true"><path class="error-stem" d="M60 96C58 72 61 48 78 25M60 72c-13-3-22-11-27-23 14-1 25 5 30 16M68 52c10-2 18-8 23-18-12-2-21 2-27 11" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round"/><circle cx="60" cy="60" r="48" fill="none" stroke="currentColor" stroke-opacity=".12"/></svg>
      </div>
      <p class="mt-8 text-xs font-bold uppercase tracking-[.24em] text-moss-300">{{props.error?.statusCode || 500}}</p>
      <h1 class="mt-3 text-4xl font-semibold tracking-[-.045em] sm:text-6xl">{{is404 ? t('notFoundTitle') : t('errorTitle')}}</h1>
      <p class="mx-auto mt-5 max-w-md text-sm leading-7 text-stone-400 sm:text-base">{{is404 ? t('notFoundCopy') : t('errorCopy')}}</p>
      <div class="mt-8 flex flex-wrap justify-center gap-3"><button class="rounded-lg bg-moss-300 px-5 py-3 text-sm font-bold text-moss-950 transition hover:-translate-y-0.5 hover:bg-moss-200" @click="goApp">{{t('backToApp')}}</button><button class="rounded-lg border border-white/15 px-5 py-3 text-sm font-semibold transition hover:bg-white/5" @click="goHome">{{t('backHome')}}</button></div>
    </div>
    <span class="error-glow absolute size-[32rem] rounded-full bg-moss-500/10 blur-3xl"/>
  </main>
</template>

<style scoped>
.error-orbit{position:relative;animation:float 3.2s ease-in-out infinite}.error-stem{stroke-dasharray:220;animation:grow 1.35s cubic-bezier(.22,1,.36,1) both}.error-ring{animation:spin 9s linear infinite}.error-ring:after{content:"";position:absolute;left:50%;top:-.3rem;width:.6rem;height:.6rem;border-radius:999px;background:#a4b696;box-shadow:0 0 24px #a4b696}.error-dot{position:absolute;width:.45rem;height:.45rem;border-radius:999px;background:#7d966e;animation:drift 2.4s ease-in-out infinite}.error-dot-a{left:8%;top:25%}.error-dot-b{right:4%;bottom:20%;animation-delay:-1.2s}.error-glow{animation:pulse 2.8s ease-in-out infinite}@keyframes grow{from{stroke-dashoffset:220;opacity:0}to{stroke-dashoffset:0;opacity:1}}@keyframes float{50%{transform:translateY(-15px) rotate(3deg)}}@keyframes spin{to{transform:rotate(360deg)}}@keyframes drift{50%{transform:translateY(-18px) scale(1.7);opacity:.35}}@keyframes pulse{50%{opacity:.6;transform:scale(1.25)}}@media(prefers-reduced-motion:reduce){.error-orbit,.error-stem,.error-ring,.error-dot,.error-glow{animation:none}}
</style>
