<script setup lang="ts">
useSeoMeta({title:'Site analysis | GrowForecast',robots:'noindex,nofollow'})
const api=useApi(),{ft}=useFeaturesLocale(),{t}=useLocale()
const periodLabel=(label:string)=>label==='Now'?t('now'):label.replace(' weeks',` ${t('weeks')}`)
const combined=ref<any[]>([]),comparison=ref<any[]>([]),message=ref('')
const periods=computed(()=>combined.value.find(site=>site.rows?.length)?.rows?.[0]?.periods??[])
try{combined.value=await api.combinedSiteForecast()}catch(e){message.value=apiMessage(e)}
try{comparison.value=await api.siteComparison()}catch{}
</script>
<template><div class="app-page">
  <NuxtLink to="/app/sites" class="text-sm text-stone-500">← {{ft('sites')}}</NuxtLink>
  <p class="eyebrow mt-6">{{ft('multiSite')}}</p><h1 class="app-title mt-2">{{ft('siteAnalysisTitle')}}</h1>
  <p v-if="message" class="mt-5 rounded-lg bg-amber-50 p-4 text-sm text-amber-900 dark:bg-amber-950/30 dark:text-amber-200">{{message}}</p>
  <section class="mt-7"><h2 class="text-xl font-semibold">{{ft('combinedForecast')}}</h2><div class="app-panel mt-4 overflow-x-auto"><table class="data-table min-w-[58rem]"><thead><tr><th>{{ft('site')}}</th><th>{{ft('plant')}}</th><th v-for="period in periods" :key="period.date" class="text-right"><span class="block whitespace-nowrap">{{periodLabel(period.label)}}</span><span class="mt-1 block whitespace-nowrap text-[.65rem] font-normal normal-case tracking-normal text-stone-500">{{period.date}}</span></th></tr></thead><tbody><template v-for="site in combined" :key="site.site_id"><tr v-for="row in site.rows" :key="`${site.site_id}-${row.plant_id}`"><td class="whitespace-nowrap">{{site.site_name}}</td><td class="min-w-56 font-semibold">{{row.plant_name}}</td><td v-for="period in row.periods" :key="period.date" class="text-right font-semibold tabular-nums">{{period.quantity.toLocaleString()}}</td></tr></template></tbody></table></div></section>
  <section v-if="comparison.length" class="mt-8"><h2 class="text-xl font-semibold">{{ft('siteComparison')}}</h2><div class="mt-4 grid gap-4 lg:grid-cols-2"><article v-for="row in comparison" :key="row.site_id" class="app-panel p-5"><h3 class="font-semibold">{{row.site_name}}</h3><dl class="mt-4 grid grid-cols-2 gap-3 text-sm"><div><dt class="text-stone-500">{{ft('activeBatches')}}</dt><dd class="mt-1 text-xl font-semibold">{{row.active_batches}}</dd></div><div><dt class="text-stone-500">{{ft('spaceUsed')}}</dt><dd class="mt-1 text-xl font-semibold">{{row.space_used}}</dd></div><div><dt class="text-stone-500">{{ft('historicalYield')}}</dt><dd class="mt-1 font-semibold">{{(row.historical_yield*100).toFixed(1)}}%</dd></div><div><dt class="text-stone-500">{{ft('averageGrowTime')}}</dt><dd class="mt-1 font-semibold">{{Math.round(row.average_grow_days)}} {{ft('days')}}</dd></div></dl></article></div></section>
</div></template>
