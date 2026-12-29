<script setup lang="ts">
import type { PlanResult, Plant } from '~/types/api'
useSeoMeta({ title: 'Production Planner | GrowForecast', robots: 'noindex, nofollow' })
const api = useApi()
const { t, locale } = useLocale()
const { data: plants, pending, error: plantError } = await useAsyncData<Plant[]>('planner-plants', () => api.plants())
const form = reactive({ plant_id: 0, target_quantity: 500, required_at: '', yield_estimate: 85 })
const result = ref<PlanResult>(); const error = ref(''); const calculating = ref(false)
const selected = computed(() => plants.value?.find(p => p.id === form.plant_id))
const plantItems = computed(() => (plants.value || []).map(p => ({ label: `${p.name} ${p.variety} / ${p.container_size}`, value: p.id })))
watch(plants, v => { const first = v?.at(0); if(first && !form.plant_id) form.plant_id=first.id }, { immediate:true })
async function calculate() { calculating.value=true; error.value=''; result.value=undefined; const body:{plant_id:number;target_quantity:number;required_at:string;yield_estimate?:number}={plant_id:form.plant_id,target_quantity:form.target_quantity,required_at:form.required_at}; if(selected.value?.historical_yield==null) body.yield_estimate=form.yield_estimate/100; try { result.value=await api.plan(body) } catch(e) { error.value=apiMessage(e) } finally { calculating.value=false } }
const source=(v:string)=>v==='historical'?t('sourceHistorical'):v==='plant_default'?t('sourceDefault'):t('sourceEstimate')
const date=(v:string)=>new Intl.DateTimeFormat(locale.value,{month:'long',day:'numeric',year:'numeric',timeZone:'UTC'}).format(new Date(v+'T00:00:00Z'))
</script>
<template>
  <div class="app-page max-w-6xl">
    <p class="eyebrow">{{t('plannerEyebrow')}}</p>
    <h1 class="app-title mt-2">{{t('planner')}}</h1>
    <p class="mt-2 text-sm text-stone-500 dark:text-stone-300">{{t('plannerAppCopy')}}</p>

    <div v-if="plantError" class="app-panel mt-7 border-red-200 p-6 text-sm text-red-700">Plants could not be loaded. The planner is unavailable.</div>
    <div v-else-if="pending" class="app-panel mt-7 p-6"><USkeleton class="h-80 w-full" /></div>
    <EmptyState v-else-if="!plants?.length" class="mt-7" title="Add a plant before planning production." description="The planner needs a plant and its grow-time data before it can calculate a recommendation." action="Add first plant" to="/app/plants/new"/>

    <div v-else class="mt-7 grid items-start gap-5 lg:grid-cols-[minmax(22rem,.9fr)_minmax(0,1.1fr)]">
      <form class="app-panel p-5 sm:p-7" @submit.prevent="calculate">
        <div class="flex items-center gap-3"><span class="grid size-9 place-items-center rounded-lg bg-moss-50 text-moss-700 dark:bg-moss-900 dark:text-moss-200"><UIcon name="i-lucide-list-checks" class="size-4"/></span><div><h2 class="text-sm font-semibold">{{t('productionTarget')}}</h2><p class="mt-0.5 text-xs text-stone-500 dark:text-stone-400">{{t('productionTargetCopy')}}</p></div></div>
        <div class="mt-6 space-y-5">
          <UFormField :label="t('plant')" required><USelect v-model="form.plant_id" :items="plantItems" value-key="value" size="xl" class="w-full" /></UFormField>
          <UFormField :label="t('desiredQuantity')" required><UInput v-model.number="form.target_quantity" min="1" required type="number" size="xl" class="w-full" /></UFormField>
          <UFormField :label="t('requiredDate')" required><UInput v-model="form.required_at" required type="date" size="xl" class="w-full" /></UFormField>
          <UFormField v-if="selected&&selected.historical_yield==null" :label="t('expectedYield')" :description="t('noHistoryEstimate')" required><UInput v-model.number="form.yield_estimate" min="1" max="100" required type="number" size="xl" class="w-full" :ui="{ trailing: 'pointer-events-none pe-3' }"><template #trailing><span class="input-unit text-sm text-stone-400">%</span></template></UInput></UFormField>
        </div>
        <p v-if="error" class="mt-5 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700">{{error}}</p>
        <UButton type="submit" size="lg" block class="mt-7" :loading="calculating" trailing-icon="i-lucide-arrow-right">{{t('calculatePlan')}}</UButton>
      </form>

      <section class="self-start overflow-hidden rounded-xl border border-white/10 bg-[#20231f] text-white">
        <template v-if="result">
          <header class="flex items-center justify-between border-b border-white/10 px-6 py-5 sm:px-8"><div><p class="eyebrow !text-moss-300">Recommended start</p><p class="mt-1 text-xs text-stone-400">Calculated by the GrowForecast API</p></div><span class="grid size-9 place-items-center rounded-full bg-moss-400/15 text-moss-300"><UIcon name="i-lucide-calendar-check-2" class="size-4"/></span></header>
          <div class="p-6 sm:p-8">
            <div class="rounded-xl border border-moss-400/25 bg-moss-400/[.07] p-5 sm:p-6">
              <p class="text-xs font-bold uppercase tracking-[.14em] text-moss-300">Start production</p>
              <div class="mt-4 grid gap-5 sm:grid-cols-[1fr_auto_1fr] sm:items-center">
                <div><p class="tabular text-5xl font-semibold tracking-[-.05em] sm:text-6xl">{{result.required_start_quantity.toLocaleString()}}</p><p class="mt-1 text-sm text-stone-300">plants</p></div>
                <UIcon name="i-lucide-arrow-right" class="hidden size-5 text-moss-300 sm:block"/>
                <div class="border-t border-white/10 pt-4 sm:border-l sm:border-t-0 sm:pl-6 sm:pt-0"><p class="text-xs text-stone-400">No later than</p><p class="mt-2 text-xl font-semibold leading-tight sm:text-2xl">{{date(result.recommended_start_at)}}</p></div>
              </div>
            </div>
            <div class="mt-7"><p class="text-[.65rem] font-bold uppercase tracking-[.16em] text-stone-400">Calculation basis</p><dl class="mt-4 divide-y divide-white/10 border-y border-white/10"><div class="flex items-center justify-between gap-4 py-3.5"><dt class="text-sm text-stone-300">Expected sellable output</dt><dd class="tabular font-semibold">~{{result.target_quantity.toLocaleString()}} plants</dd></div><div class="flex items-center justify-between gap-4 py-3.5"><dt class="text-sm text-stone-300">Production yield <span class="ml-1 text-xs text-moss-300">{{source(result.yield_source)}}</span></dt><dd class="font-semibold">{{(result.yield*100).toFixed(1)}}%</dd></div><div class="flex items-center justify-between gap-4 py-3.5"><dt class="text-sm text-stone-300">Grow time <span class="ml-1 text-xs text-moss-300">{{source(result.grow_days_source)}}</span></dt><dd class="font-semibold">{{result.grow_days}} days</dd></div></dl></div><div class="mt-7"><p class="text-[.65rem] font-bold uppercase tracking-[.16em] text-stone-400">Capacity at recommended start</p><p class="mt-2 text-sm text-stone-300">Space required: <strong class="text-white">{{result.space_required.toLocaleString()}} units</strong></p><div class="mt-3 space-y-2"><div v-for="a in result.capacity_suggestions" :key="a.area_id" class="flex items-center justify-between rounded-lg border border-white/10 p-3 text-sm"><span>{{a.site_name}} · {{a.area_name}}</span><span :class="a.enough?'text-moss-300':'text-amber-300'">{{a.available.toLocaleString()}} available · {{a.enough?'Enough capacity':'Not enough capacity'}}</span></div><p v-if="!result.capacity_suggestions.length" class="rounded-lg border border-amber-300/20 bg-amber-300/5 p-3 text-sm text-amber-200">No active Growing Area is available. Add capacity under Sites.</p></div></div>
          </div>
        </template>
        <div v-else class="flex min-h-[30rem] flex-col items-center justify-center px-8 text-center"><span class="grid size-14 place-items-center rounded-full border border-white/10 bg-white/[.03] text-moss-300"><UIcon name="i-lucide-calendar-range" class="size-6"/></span><h2 class="mt-5 text-lg font-semibold">{{t('recommendationHere')}}</h2><p class="mt-2 max-w-xs text-sm leading-6 text-stone-400">{{t('recommendationCopy')}}</p></div>
      </section>
    </div>
  </div>
</template>
