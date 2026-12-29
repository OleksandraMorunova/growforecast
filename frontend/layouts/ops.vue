<script setup lang="ts">
const { ot, dateTime: opsDateTime, date: opsDate } = useOpsLocale()
const ops=useOps(),route=useRoute(),mobileOpen=ref(false)
const groups=[
  {label:'Workspace',links:[['/ops','Overview','i-lucide-layout-dashboard']]},
  {label:'Customers',links:[['/ops/nurseries','Nurseries','i-lucide-warehouse'],['/ops/users','Users','i-lucide-users']]},
  {label:'Customer care',links:[['/ops/support','Support inbox','i-lucide-messages-square']]},
  {label:'System',links:[['/ops/jobs','Jobs','i-lucide-list-checks'],['/ops/errors','Errors','i-lucide-triangle-alert'],['/ops/health','Health','i-lucide-heart-pulse']]},
  {label:'Monitoring',links:[['/ops/security','Security','i-lucide-shield-alert'],['/ops/audit','Audit log','i-lucide-scroll-text']]},
  {label:'Access',links:[['/ops/admins','Administrators','i-lucide-user-cog']]}
] as {label:string;links:[string,string,string][]}[]
const allLinks=groups.flatMap(g=>g.links),active=(to:string)=>to==='/ops'?route.path==='/ops':route.path.startsWith(to)
const logout=async()=>{await ops.request('/auth/logout',{method:'POST'});ops.admin.value=null;ops.loaded.value=true;await navigateTo('/ops/login')}
watch(()=>route.path,()=>mobileOpen.value=false)
</script>
<template><div class="ops-shell min-h-screen bg-[#f3f2ed] text-stone-950 transition-colors dark:bg-[#0f110e] dark:text-stone-100">
  <aside class="fixed inset-y-0 left-0 z-40 hidden w-64 border-r border-white/5 bg-[#191c18] px-4 py-5 text-white md:flex md:flex-col">
    <NuxtLink to="/ops" class="flex items-center gap-2 px-2 font-semibold tracking-[-.02em]"><BrandMark/>GrowForecast <span class="rounded-full border border-amber-300/20 bg-amber-300/10 px-2 py-0.5 text-[10px] font-black tracking-wider text-amber-200">OPS</span></NuxtLink>
    <nav class="mt-7 space-y-5"><section v-for="group in groups" :key="group.label"><p class="mb-1.5 px-3 text-[.6rem] font-bold uppercase tracking-[.18em] text-stone-600">{{ot(group.label)}}</p><div class="space-y-1"><NuxtLink v-for="l in group.links" :key="l[0]" :to="l[0]" class="group relative flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition" :class="active(l[0])?'bg-white/10 text-white':'text-stone-400 hover:bg-white/5 hover:text-white'"><span v-if="active(l[0])" class="absolute -left-1 h-5 w-0.5 rounded-full bg-moss-300"/><UIcon :name="l[2]" class="size-4"/>{{ot(l[1])}}</NuxtLink></div></section></nav>
    <div class="mt-auto border-t border-white/10 pt-4"><p class="px-3 text-[.65rem] font-bold uppercase tracking-[.14em] text-stone-500">{{ot('signedInAs')}}</p><p class="mt-2 truncate px-3 text-xs font-medium text-stone-200">{{ops.admin.value?.email}}</p><button class="mt-3 flex w-full items-center gap-2 rounded-lg px-3 py-2 text-sm text-stone-400 hover:bg-white/5 hover:text-white" @click="logout"><UIcon name="i-lucide-log-out" class="size-4"/>{{ot('signOut')}}</button></div>
  </aside>
    <div class="md:pl-64"><header class="sticky top-0 z-30 flex h-16 items-center justify-between border-b border-stone-200 bg-[#f3f2ed]/95 px-4 backdrop-blur dark:border-white/10 dark:bg-[#0f110e]/95 md:px-7"><button class="rounded-lg p-2 md:hidden" @click="mobileOpen=!mobileOpen"><UIcon name="i-lucide-menu" class="size-5"/></button><div><p class="text-[.65rem] font-bold uppercase tracking-[.18em] text-stone-500 dark:text-stone-400">{{ot('internalOperations')}}</p><p class="mt-0.5 text-xs text-stone-400 dark:text-stone-500">{{ot('restrictedAccess')}}</p></div><div class="flex items-center gap-2"><LanguageSelect/><ThemeToggle/><div class="grid size-8 place-items-center rounded-full border border-stone-300 bg-white text-xs font-bold uppercase dark:border-white/10 dark:bg-[#191c18]">{{ops.admin.value?.email?.slice(0,1)}}</div></div></header>
    <div v-if="mobileOpen" class="border-b border-stone-200 bg-white p-3 dark:border-white/10 dark:bg-[#191c18] md:hidden"><nav class="flex gap-2 overflow-x-auto"><NuxtLink v-for="l in allLinks" :key="l[0]" :to="l[0]" class="whitespace-nowrap rounded-lg px-3 py-2 text-sm" :class="active(l[0])?'bg-stone-900 text-white dark:bg-white dark:text-stone-950':'text-stone-500 dark:text-stone-300'">{{ot(l[1])}}</NuxtLink></nav></div>
    <main class="mx-auto w-full max-w-[100rem] p-4 sm:p-6 lg:p-8"><slot/></main>
  </div>
</div></template>
