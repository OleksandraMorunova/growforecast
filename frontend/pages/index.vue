<script setup lang="ts">
const { t } = useLocale()
useSeoMeta({
  title: 'GrowForecast — Production Forecasting for Plant Nurseries',
  description: 'Forecast future plant availability, plan production quantities, and use real nursery yield data instead of spreadsheets and guesswork.',
  ogTitle: 'GrowForecast — Production Forecasting for Plant Nurseries',
  ogDescription: 'Forecast future plant availability and plan production quantities from real nursery yield data.',
  ogType: 'website'
})
useHead({ link: [{ rel: 'canonical', href: 'https://growforecast.app/' }] })
</script>

<template>
  <div class="overflow-hidden">
    <LandingIntro />
    <section class="landing-alt relative min-h-[760px] overflow-hidden pb-20 pt-36 sm:min-h-[850px] sm:pt-44">
      <div class="pointer-events-none absolute inset-0 opacity-50" style="background-image:linear-gradient(to right,rgba(71,66,56,.08) 1px,transparent 1px);background-size:clamp(4rem,12vw,12rem) 100%" />
      <HeroGrowth />
      <div class="shell relative">
        <p class="eyebrow reveal">{{t('heroEyebrow')}}</p>
        <h1 class="font-display reveal mt-7 max-w-6xl text-[clamp(3.25rem,10vw,9.5rem)] leading-[.9] tracking-[-.055em] text-stone-950 dark:text-stone-50 [animation-delay:.08s]">{{t('heroTitle')}}<em class="font-normal text-moss-700 dark:text-moss-300">{{t('heroAccent')}}</em></h1>
        <div class="reveal mt-10 grid gap-8 border-t border-stone-300 pt-7 [animation-delay:.18s] sm:grid-cols-[1fr_auto] sm:items-end lg:ml-[34%]">
          <p class="max-w-lg text-lg leading-8 text-stone-600 dark:text-stone-300 sm:text-xl">{{t('heroCopy')}}</p>
          <div class="grid gap-3 min-[440px]:flex min-[440px]:flex-wrap"><UButton to="/register" size="lg" class="landing-primary justify-center">{{t('try')}} <span aria-hidden="true">↗</span></UButton><UButton to="#how-it-works" size="lg" class="landing-secondary justify-center">{{t('seeHow')}} <span aria-hidden="true">↓</span></UButton></div>
        </div>
        <div class="mt-16 flex items-center gap-3 text-[.65rem] font-semibold uppercase tracking-[.12em] text-stone-400 sm:mt-20 sm:text-xs sm:tracking-[.14em]"><span class="h-px w-8 shrink-0 bg-stone-400 sm:w-12" />{{t('scroll')}}</div>
      </div>
    </section>

    <ProductionStory />

    <section id="future-availability" class="landing-section landing-base">
      <LandingReveal class="shell"><div class="grid gap-10 lg:grid-cols-[.65fr_1.35fr] lg:items-end"><div><p class="eyebrow">{{t('availability')}}</p><h2 class="font-display mt-5 text-4xl leading-[1] tracking-[-.045em] sm:text-7xl">{{t('availabilityTitle')}}</h2><p class="mt-6 max-w-md text-lg leading-8 text-stone-600 dark:text-stone-300">{{t('availabilityCopy')}}</p></div><AvailabilityPreview /></div></LandingReveal>
    </section>

    <section class="landing-section landing-rule landing-alt">
      <LandingReveal class="shell"><div class="mb-12 max-w-3xl"><p class="eyebrow">{{t('plannerEyebrow')}}</p><h2 class="font-display mt-5 text-4xl leading-[1] tracking-[-.045em] sm:text-7xl">{{t('plannerTitle')}}</h2><p class="mt-6 max-w-xl text-lg leading-8 text-stone-600 dark:text-stone-300">{{t('plannerCopy')}}</p></div><LandingPlannerDemo /></LandingReveal>
    </section>

    <section class="landing-section landing-base">
      <LandingReveal class="shell"><p class="eyebrow">{{t('picture')}}</p><div class="mt-10 grid border-y border-stone-300 dark:border-stone-700 md:grid-cols-3"><article v-for="(item,index) in [{title:t('benefit1'),copy:t('benefit1Copy'),icon:'i-lucide-telescope'},{title:t('benefit2'),copy:t('benefit2Copy'),icon:'i-lucide-scale'},{title:t('benefit3'),copy:t('benefit3Copy'),icon:'i-lucide-handshake'}]" :key="item.title" class="py-9 md:px-8 md:py-12" :class="index ? 'border-t border-stone-300 dark:border-stone-700 md:border-l md:border-t-0' : ''"><UIcon :name="item.icon" class="size-6 text-moss-700 dark:text-moss-300" /><h3 class="mt-8 text-xl font-semibold tracking-[-.025em]">{{item.title}}</h3><p class="mt-3 max-w-sm leading-7 text-stone-600 dark:text-stone-300">{{item.copy}}</p></article></div></LandingReveal>
    </section>

    <section class="bg-[#20231f] py-24 text-white sm:py-36"><div class="shell text-center"><p class="eyebrow !text-moss-300">{{t('finalEyebrow')}}</p><h2 class="font-display mx-auto mt-6 max-w-5xl text-4xl leading-[1] tracking-[-.045em] sm:text-8xl">{{t('finalTitle')}}</h2><UButton to="/register" color="neutral" size="xl" class="mt-10" trailing-icon="i-lucide-arrow-right">{{t('startFree')}}</UButton><p class="mt-5 text-sm text-stone-400">{{t('beta')}}</p></div></section>
    <footer class="bg-[#20231f] pb-8 text-stone-500"><div class="shell flex flex-col gap-3 border-t border-white/10 pt-6 text-xs sm:flex-row sm:items-center sm:justify-between"><span>© {{new Date().getFullYear()}} GrowForecast</span><span>{{t('footer')}}</span></div></footer>
  </div>
</template>
