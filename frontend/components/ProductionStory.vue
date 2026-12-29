<script setup lang="ts">
const root = ref<HTMLElement>()
const { t } = useLocale()
const stages = computed(() => [{n:'500',label:t('started'),copy:t('startedCopy')},{n:'437',label:t('growing'),copy:t('growingCopy')},{n:'392',label:t('ready'),copy:t('readyCopy')}])
let context: { revert: () => void } | undefined
onMounted(async () => {
  if (!root.value || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const { default: gsap } = await import('gsap')
  const { ScrollTrigger } = await import('gsap/ScrollTrigger')
  gsap.registerPlugin(ScrollTrigger)
  context = gsap.context(() => {
    gsap.set('.story-stage', { opacity: .45, y: 24 })
    const timeline = gsap.timeline({ scrollTrigger: { trigger: root.value, start: 'top 72%', end: 'bottom 42%', scrub: .55 } })
    timeline.to('.story-stem', { scaleY: 1, duration: 1, ease: 'none' })
    timeline.to('.story-stage', { opacity: 1, y: 0, stagger: .3, duration: .5 }, 0)
    timeline.to('.story-leaf', { scale: 1, opacity: 1, stagger: .16, duration: .35 }, .5)
  }, root.value)
})
onBeforeUnmount(() => context?.revert())
</script>

<template>
  <section id="how-it-works" ref="root" class="landing-section bg-[#20231f] text-stone-100">
    <div class="shell grid gap-14 lg:grid-cols-[.85fr_1.15fr] lg:items-center">
      <div class="min-w-0"><p class="eyebrow !text-moss-300">{{t('storyEyebrow')}}</p><h2 class="font-display mt-5 max-w-xl break-words text-4xl leading-[1.05] tracking-[-.04em] sm:text-6xl">{{t('storyTitle')}}</h2><p class="mt-7 max-w-md text-base leading-7 text-stone-400">{{t('storyCopy')}}</p></div>
      <div class="relative mx-auto w-full max-w-2xl py-4 lg:py-8">
        <div class="story-stem absolute left-[2.05rem] top-14 h-[calc(100%-7rem)] w-px origin-top scale-y-0 bg-moss-400 sm:left-1/2" />
        <div class="space-y-9 sm:space-y-12">
          <article v-for="(stage,index) in stages" :key="stage.label" class="story-stage relative grid grid-cols-[4.2rem_minmax(0,1fr)] items-center gap-4 sm:grid-cols-2 sm:gap-14">
            <div class="relative z-10 flex size-[4.1rem] items-center justify-center rounded-full border border-moss-400/60 bg-[#20231f] sm:ml-auto"><span class="tabular text-lg font-semibold">{{stage.n}}</span><span v-if="index>0" class="story-leaf absolute -right-2 top-0 h-4 w-7 origin-bottom-left scale-0 rounded-[100%_0_100%_0] bg-moss-400 opacity-0"/></div>
            <div class="min-w-0"><p class="text-[.62rem] font-bold uppercase tracking-[.12em] text-moss-300">{{t('stage')}} {{index + 1}} {{t('of')}} 3</p><p class="mt-1 text-xl font-semibold">{{stage.label}}</p><p class="mt-1 text-sm leading-6 text-stone-400">{{stage.copy}}</p></div>
          </article>
        </div>
      </div>
    </div>
  </section>
</template>
