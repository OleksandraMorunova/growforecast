<script setup lang="ts">
const { t } = useLocale()
const rows = [
  { plant: 'Hydrangea Limelight', size: '2L', values: [84, 184, 267, 482, 620] },
  { plant: 'Lavender Hidcote', size: '1L', values: [120, 280, 410, 610, 740] },
  { plant: 'Rose Bonica', size: '3L', values: [0, 42, 190, 320, 390] }
]
const periods = computed(() => [t('now'), `+2 ${t('weeks')}`, `+4 ${t('weeks')}`, `+8 ${t('weeks')}`, `+12 ${t('weeks')}`])
const root = ref<HTMLElement>()
let context: { revert: () => void } | undefined
onMounted(async () => {
  if (!root.value || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const { default: gsap } = await import('gsap')
  const { ScrollTrigger } = await import('gsap/ScrollTrigger')
  gsap.registerPlugin(ScrollTrigger)
  context = gsap.context(() => {
    const timeline = gsap.timeline({ scrollTrigger: { trigger: root.value, start: 'top 82%', once: true } })
    timeline.from('.forecast-shell', { opacity: .72, y: 50, rotateX: 5, duration: .8, ease: 'power3.out' })
    timeline.from('.forecast-row', { x: 40, stagger: .14, duration: .6, ease: 'power3.out' }, '-=.35')
    timeline.from('.forecast-value', { y: 12, stagger: .03, duration: .3, ease: 'back.out(1.7)' }, '-=.5')
  }, root.value)
})
onBeforeUnmount(() => context?.revert())
</script>

<template>
  <div ref="root"><div class="forecast-shell overflow-hidden rounded-xl border border-stone-700 bg-[#242723] text-stone-100 shadow-[0_30px_80px_rgba(30,33,29,.16)]">
    <div class="flex items-start justify-between gap-3 border-b border-white/10 px-4 py-4 sm:px-5"><div class="min-w-0"><p class="text-sm font-semibold">{{t('availability')}}</p><p class="mt-1 text-xs text-stone-500">{{t('sellable')}}</p></div><span class="shrink-0 rounded-full border border-moss-400/30 bg-moss-400/10 px-2 py-1 text-[.58rem] font-bold uppercase tracking-wider text-moss-300 sm:px-2.5 sm:text-[.65rem]">{{t('live')}}</span></div>
    <div class="divide-y divide-white/8 md:hidden">
      <article v-for="row in rows" :key="row.plant" class="forecast-row p-4 sm:p-5">
        <div class="flex items-baseline justify-between gap-4"><h3 class="min-w-0 font-semibold">{{row.plant}}</h3><span class="shrink-0 text-xs text-stone-400">{{row.size}} {{t('container')}}</span></div>
        <dl class="mt-4 grid grid-cols-5 overflow-hidden rounded-lg border border-white/8 bg-black/10">
          <div v-for="(value,index) in row.values" :key="periods[index]" class="min-w-0 border-l border-white/8 px-0.5 py-3 text-center first:border-l-0"><dt class="truncate text-[.55rem] font-semibold uppercase tracking-tight text-stone-400">{{periods[index]}}</dt><dd class="forecast-value tabular mt-1.5 text-sm font-semibold text-white sm:text-base">{{value}}</dd></div>
        </dl>
      </article>
    </div>
    <div class="hidden overflow-x-auto md:block"><table class="min-w-[680px] w-full text-left text-sm"><thead><tr class="text-[.65rem] uppercase tracking-wider text-stone-500"><th class="px-5 py-4 font-semibold">{{t('plant')}}</th><th v-for="period in periods" :key="period" class="px-4 py-4 text-right font-semibold">{{period}}</th></tr></thead><tbody><tr v-for="row in rows" :key="row.plant" class="forecast-row border-t border-white/8"><td class="px-5 py-5"><span class="block font-semibold">{{row.plant}}</span><span class="mt-1 block text-xs text-stone-500">{{row.size}} {{t('container')}}</span></td><td v-for="value in row.values" :key="value" class="forecast-value tabular px-4 py-5 text-right text-base font-semibold">{{value}}</td></tr></tbody></table></div>
  </div></div>
</template>
