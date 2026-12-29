<script setup lang="ts">
const route = useRoute()
const { t } = useLocale()
const { ft } = useFeaturesLocale()
const auth = useAuth()
if (route.path.startsWith('/app')) await auth.load()
const signingOut = ref(false)
const signOut = async () => { signingOut.value = true; try { await auth.mutate('/api/auth/logout', 'POST'); auth.state.value = null; auth.loaded.value = true; await navigateTo('/') } finally { signingOut.value = false } }
const mobileOpen = ref(false)
const isApp = computed(() => route.path.startsWith('/app'))
const planLabel = computed(() => {
  const subscription = auth.state.value?.subscription
  if (!subscription) return ''
  const plan = subscription.plan.toUpperCase()
  return subscription.status === 'beta' ? `${plan} · BETA` : plan
})
const dashboardLink = computed(() => ({ to: '/app', label: t('dashboard'), icon: 'i-lucide-layout-dashboard' }))
const productionLinks = computed(() => [
  { to: '/app/plants', label: t('plants'), icon: 'i-lucide-sprout' },
  { to: '/app/batches', label: t('batches'), icon: 'i-lucide-layers-3' },
  { to: '/app/sites', label: t('sites'), icon: 'i-lucide-warehouse' },
  { to: '/app/commitments', label: ft('commitments'), icon: 'i-lucide-handshake' },
  { to: '/app/planner', label: t('planner'), icon: 'i-lucide-calendar-range' }
])
watch(() => route.path, () => { mobileOpen.value = false })
const active = (to: string) => to === '/app' ? route.path === to : route.path.startsWith(to)
</script>

<template>
  <div v-if="isApp" class="min-h-screen bg-[#f6f4ee] text-stone-900 transition-colors dark:bg-[#121411] dark:text-stone-100 md:grid md:grid-cols-[22rem_1fr]">
    <aside class="hidden border-r border-white/10 bg-[#20231f] px-4 py-5 text-stone-100 md:fixed md:inset-y-0 md:flex md:w-[22rem] md:flex-col">
      <NuxtLink to="/" class="focus-ring flex items-center gap-2 rounded-md px-2 py-2 text-lg font-semibold tracking-[-.03em]"><BrandMark />GrowForecast</NuxtLink>
      <div class="mt-7 grid grid-cols-2 gap-2 px-1"><NuxtLink to="/app/plants/new" class="focus-ring inline-flex min-w-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg border border-white/10 px-2 py-2.5 text-xs font-semibold text-stone-200 transition hover:bg-white/5"><UIcon name="i-lucide-sprout" class="size-4 shrink-0 text-moss-300"/><span>{{t('addPlant')}}</span></NuxtLink><NuxtLink to="/app/batches/new" class="focus-ring inline-flex min-w-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg bg-moss-400 px-2 py-2.5 text-xs font-bold text-moss-950 transition hover:bg-moss-300"><UIcon name="i-lucide-plus" class="size-4 shrink-0"/><span>{{t('addBatch')}}</span></NuxtLink></div>
      <p class="mt-8 px-3 text-[.65rem] font-bold uppercase tracking-[.18em] text-stone-500">{{t('workspace')}}</p>
      <nav aria-label="Application" class="mt-3">
        <NuxtLink :to="dashboardLink.to" class="focus-ring group relative flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition" :class="active(dashboardLink.to) ? 'bg-white/10 text-white' : 'text-stone-400 hover:bg-white/5 hover:text-white'"><span v-if="active(dashboardLink.to)" class="absolute -left-1 h-5 w-0.5 rounded-full bg-moss-300"/><span class="grid size-7 place-items-center rounded-md border" :class="active(dashboardLink.to) ? 'border-white/10 bg-white/5 text-moss-300' : 'border-transparent'"><UIcon :name="dashboardLink.icon" class="size-4" /></span>{{dashboardLink.label}}</NuxtLink>
        <p class="mb-3 mt-7 border-t border-white/10 px-3 pt-6 text-[.65rem] font-bold uppercase tracking-[.15em] text-stone-500">{{t('plants')}} · {{t('batches')}}</p>
        <div class="space-y-1.5"><NuxtLink v-for="link in productionLinks" :key="link.to" :to="link.to" class="focus-ring group relative flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition" :class="active(link.to) ? 'bg-white/10 text-white' : 'text-stone-400 hover:bg-white/5 hover:text-white'"><span v-if="active(link.to)" class="absolute -left-1 h-5 w-0.5 rounded-full bg-moss-300"/><span class="grid size-7 place-items-center rounded-md border transition" :class="active(link.to) ? 'border-white/10 bg-white/5 text-moss-300' : 'border-transparent group-hover:border-white/10'"><UIcon :name="link.icon" class="size-4" /></span>{{ link.label }}</NuxtLink></div>
      </nav>
      <div class="mt-auto border-t border-white/10 pt-4"><div class="px-3"><p class="truncate text-sm font-semibold text-white">{{auth.state.value?.nursery?.name}}</p><p class="mt-1 truncate text-xs text-stone-400">{{auth.state.value?.user.name}} · <span class="font-bold text-moss-300">{{planLabel}}</span></p></div><div class="mt-3 grid gap-1"><NuxtLink to="/app/settings/profile" class="rounded-md px-3 py-2 text-xs text-stone-400 hover:bg-white/5 hover:text-white">{{ft('profile')}}</NuxtLink><NuxtLink to="/app/settings/nursery" class="rounded-md px-3 py-2 text-xs text-stone-400 hover:bg-white/5 hover:text-white">{{ft('nurserySettings')}}</NuxtLink><NuxtLink to="/app/settings/team" class="rounded-md px-3 py-2 text-xs text-stone-400 hover:bg-white/5 hover:text-white">{{ft('team')}}</NuxtLink><NuxtLink to="/app/settings/data" class="rounded-md px-3 py-2 text-xs text-stone-400 hover:bg-white/5 hover:text-white">{{ft('dataSharing')}}</NuxtLink><NuxtLink to="/app/settings/billing" class="rounded-md px-3 py-2 text-xs text-stone-400 hover:bg-white/5 hover:text-white">{{ft('planBilling')}}</NuxtLink><NuxtLink to="/app/support" class="flex items-center gap-2 rounded-md px-3 py-2 text-xs text-stone-400 hover:bg-white/5 hover:text-white"><UIcon name="i-lucide-life-buoy" class="size-3.5" />{{ft('support')}}</NuxtLink></div></div>
    </aside>
    <div class="min-w-0 overflow-x-hidden md:col-start-2">
      <header class="sticky top-0 z-30 flex h-16 items-center justify-between border-b border-stone-200 bg-[#f6f4ee]/95 px-4 backdrop-blur dark:border-stone-800 dark:bg-[#121411]/95 md:px-7">
        <button class="focus-ring rounded-md p-2 text-stone-700 md:hidden" aria-label="Open navigation" :aria-expanded="mobileOpen" @click="mobileOpen = !mobileOpen"><UIcon name="i-lucide-menu" class="size-5" /></button>
        <p class="hidden text-xs font-semibold uppercase tracking-[.14em] text-stone-500 md:block">{{t('appTagline')}}</p>
        <div class="flex shrink-0 items-center gap-2 sm:gap-3"><LanguageSelect /><ThemeToggle /><button class="focus-ring inline-flex items-center gap-1.5 whitespace-nowrap rounded-md px-2 py-1.5 text-sm font-semibold text-stone-600 transition hover:bg-stone-100 hover:text-stone-950 dark:text-stone-300 dark:hover:bg-white/5 dark:hover:text-white" :disabled="signingOut" @click="signOut"><UIcon name="i-lucide-log-out" class="size-4"/><span class="hidden sm:inline">Sign out</span></button></div>
      </header>
      <div v-if="mobileOpen" class="fixed inset-0 z-40 bg-black/30 md:hidden" @click="mobileOpen=false"><aside class="flex h-full w-[17rem] flex-col bg-[#20231f] p-5 text-white" @click.stop><div class="flex items-center justify-between"><span class="font-semibold">GrowForecast</span><button class="p-2" aria-label="Close navigation" @click="mobileOpen=false"><UIcon name="i-lucide-x" class="size-5" /></button></div><nav class="mt-8"><p class="mb-2 px-3 text-[.65rem] font-bold uppercase tracking-[.16em] text-stone-500">{{t('workspace')}}</p><NuxtLink :to="dashboardLink.to" class="flex items-center gap-3 rounded-lg px-3 py-3 text-sm" :class="active(dashboardLink.to) ? 'bg-white/10' : 'text-stone-400'"><UIcon :name="dashboardLink.icon" class="size-4" />{{dashboardLink.label}}</NuxtLink><p class="mb-2 mt-6 border-t border-white/10 px-3 pt-6 text-[.65rem] font-bold uppercase tracking-[.13em] text-stone-500">{{t('plants')}} · {{t('batches')}}</p><div class="space-y-1"><NuxtLink v-for="link in productionLinks" :key="link.to" :to="link.to" class="flex items-center gap-3 rounded-lg px-3 py-3 text-sm" :class="active(link.to) ? 'bg-white/10' : 'text-stone-400'"><UIcon :name="link.icon" class="size-4" />{{link.label}}</NuxtLink></div></nav><NuxtLink to="/app/support" class="mt-auto flex items-center gap-3 border-t border-white/10 px-3 pt-5 text-sm text-stone-300"><UIcon name="i-lucide-life-buoy" class="size-4" />{{ft('support')}}</NuxtLink></aside></div>
      <main><slot /></main>
    </div>
  </div>
  <div v-else class="min-h-screen bg-cream text-stone-900 transition-colors dark:bg-[#141612] dark:text-stone-100">
    <header class="absolute inset-x-0 top-0 z-30"><div class="shell flex h-20 items-center justify-between gap-2"><NuxtLink to="/" class="focus-ring flex min-w-0 items-center gap-2 text-sm font-bold tracking-[-.035em] sm:text-base"><BrandMark /><span class="truncate">GrowForecast</span></NuxtLink><nav aria-label="Public" class="flex shrink-0 items-center gap-2 sm:gap-5"><NuxtLink to="/pricing" class="hidden text-sm font-medium text-stone-600 hover:text-stone-950 dark:text-stone-300 dark:hover:text-white sm:block">Pricing</NuxtLink><NuxtLink to="/login" class="hidden text-sm font-medium text-stone-600 hover:text-stone-950 dark:text-stone-300 dark:hover:text-white sm:block">Sign in</NuxtLink><UButton to="/register" size="sm" class="landing-primary hidden sm:inline-flex">{{t('try')}} <svg viewBox="0 0 20 20" fill="none" class="size-3.5" aria-hidden="true"><path d="M6 14 14 6m-6 0h6v6" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg></UButton></nav></div></header>
    <main><slot /></main>
  </div>
</template>
