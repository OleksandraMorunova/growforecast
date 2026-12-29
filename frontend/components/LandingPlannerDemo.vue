<script setup lang="ts">
const { locale, t } = useLocale()
const quantity = ref(500)
const requiredAt = ref('2027-06-01')
const safeQuantity = computed(() => Math.min(999999, Math.max(1, Number(quantity.value) || 1)))
const startQuantity = computed(() => Math.ceil(safeQuantity.value / .812))
const startAt = computed(() => {
  const parsed = new Date(`${requiredAt.value || '2027-06-01'}T00:00:00Z`)
  const date = Number.isNaN(parsed.getTime()) || parsed.getUTCFullYear() < 2026 || parsed.getUTCFullYear() > 2100 ? new Date('2027-06-01T00:00:00Z') : parsed
  date.setUTCDate(date.getUTCDate() - 116)
  return date
})
function normalizeQuantity() { quantity.value = safeQuantity.value }
const localeTags: Record<AppLocale, string> = { en:'en-US', uk:'uk-UA', es:'es-ES', he:'he-IL', pl:'pl-PL', de:'de-DE', fr:'fr-FR', 'pt-BR':'pt-BR', it:'it-IT', nl:'nl-NL' }
const localeTag = computed(() => localeTags[locale.value] ?? 'en-US')
const formatDate = (value: Date) => new Intl.DateTimeFormat(localeTag.value, { month: 'long', day: 'numeric', year: 'numeric', timeZone: 'UTC' }).format(value)
</script>

<template>
  <div class="grid overflow-hidden rounded-xl border border-stone-300 bg-paper dark:border-stone-700 dark:bg-[#171915] lg:grid-cols-[.9fr_1.1fr]">
    <div class="border-b border-stone-200 p-5 dark:border-stone-700 sm:p-9 lg:border-b-0 lg:border-r"><div class="flex items-center justify-between gap-4"><p class="text-sm font-semibold">Hydrangea Limelight / 2L</p><span class="text-[.65rem] font-bold uppercase tracking-[.14em] text-stone-400">{{t('demo')}}</span></div><div class="mt-8 space-y-6"><UFormField :label="t('need')"><UInput v-model.number="quantity" type="number" min="1" max="999999" size="xl" class="w-full" :ui="{ trailing: 'pointer-events-none pe-3' }" @blur="normalizeQuantity"><template #trailing><span class="input-unit text-sm text-stone-400">{{t('units')}}</span></template></UInput></UFormField><UFormField :label="t('readyBy')"><UInput v-model="requiredAt" type="date" min="2026-01-01" max="2100-12-31" size="xl" class="w-full" /></UFormField></div><p class="mt-7 text-xs leading-5 text-stone-500">{{t('demoNote')}}</p></div>
    <div class="bg-[#20231f] p-5 text-white sm:p-9"><p class="eyebrow !text-moss-300">{{t('recommended')}}</p><div class="mt-7 grid gap-6 min-[360px]:grid-cols-2"><div><p class="text-sm text-stone-400">{{t('startApprox')}}</p><p class="tabular mt-2 text-4xl font-semibold tracking-[-.04em] sm:text-5xl">{{startQuantity.toLocaleString(localeTag)}}</p><p class="mt-1 text-sm text-stone-500">{{t('units')}}</p></div><div><p class="text-sm text-stone-400">{{t('by')}}</p><p class="mt-3 break-words text-lg font-semibold leading-tight sm:text-2xl">{{formatDate(startAt)}}</p></div></div><dl class="mt-10 grid gap-4 border-t border-white/10 pt-6 text-sm sm:grid-cols-2"><div><dt class="text-stone-500">{{t('historicalYield')}}</dt><dd class="mt-1 font-semibold">81.2%</dd></div><div><dt class="text-stone-500">{{t('avgGrow')}}</dt><dd class="mt-1 font-semibold">116 {{t('days')}}</dd></div></dl></div>
  </div>
</template>
