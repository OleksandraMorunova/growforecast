<script setup lang="ts">
const { ot, dateTime: opsDateTime, date: opsDate } = useOpsLocale()
definePageMeta({ layout: false })
useSeoMeta({ title: 'Ops sign in | GrowForecast', robots: 'noindex,nofollow' })
</script>

<template>
  <main class="flex min-h-[100svh] items-center bg-[#ebe9e2] px-4 py-5 text-stone-950 transition-colors dark:bg-[#111310] dark:text-stone-100 sm:px-6 sm:py-8">
    <section class="mx-auto grid w-full max-w-[56rem] overflow-hidden rounded-[1.5rem] border border-stone-300/70 bg-white shadow-[0_20px_60px_rgba(31,35,29,.13)] dark:border-white/10 dark:bg-[#1b1e1a] dark:shadow-[0_24px_80px_rgba(0,0,0,.4)] lg:grid-cols-[.9fr_1.1fr]">
      <div class="relative hidden min-h-[34rem] overflow-hidden bg-[#20231f] p-9 text-white lg:flex lg:flex-col">
        <div class="absolute -right-24 -top-24 size-80 rounded-full border border-white/10" />
        <div class="absolute -bottom-40 -left-32 size-96 rounded-full border border-white/10" />
        <div class="relative flex items-center gap-2 text-base font-semibold tracking-[-.02em]"><BrandMark /><span>GrowForecast</span><span class="rounded-full border border-amber-300/25 bg-amber-300/10 px-2 py-0.5 text-[.65rem] font-bold tracking-[.14em] text-amber-200">OPS</span></div>
        <div class="relative my-auto max-w-xs py-10"><p class="text-[.68rem] font-bold uppercase tracking-[.2em] text-moss-300">{{ot('internalOperations')}}</p><h1 class="mt-4 text-[2.25rem] font-semibold leading-[1.08] tracking-[-.045em]">{{ot('loginTitle')}}</h1><p class="mt-5 text-sm leading-6 text-stone-300">{{ot('loginHelp')}}</p></div>
        <div class="relative flex items-center gap-2 text-xs text-stone-400"><UIcon name="i-lucide-lock-keyhole" class="size-3.5" />{{ot('approvedOnly')}}</div>
      </div>
      <div class="flex min-h-0 flex-col justify-center px-6 py-8 sm:px-10 sm:py-10 lg:px-12">
        <div class="mb-7 flex items-center gap-2 font-semibold lg:hidden"><BrandMark /><span>GrowForecast</span><span class="rounded-full bg-amber-100 px-2 py-0.5 text-[.65rem] font-bold tracking-[.12em] text-amber-800">OPS</span></div>
        <p class="text-xs font-bold uppercase tracking-[.18em] text-moss-700 dark:text-moss-300">{{ot('secureAccess')}}</p>
        <h2 class="mt-3 text-3xl font-semibold tracking-[-.04em] text-stone-950 dark:text-white">{{ot('signInOperations')}}</h2>
        <p class="mt-3 max-w-sm text-sm leading-6 text-stone-600 dark:text-stone-300">Sign in with an approved Google or Apple account. Your authenticator is required next.</p>
        <div class="mt-7 space-y-3">
          <a href="/api/ops/auth/google/start" class="focus-ring flex h-12 w-full items-center justify-center gap-3 rounded-xl border border-stone-300 bg-white px-4 text-sm font-semibold text-stone-900 transition hover:border-stone-400 hover:bg-stone-50 dark:border-white/15 dark:bg-white/[.06] dark:text-white dark:hover:bg-white/10"><UIcon name="i-simple-icons-google" class="size-4" />{{ot('continueGoogle')}}</a>
          <a href="/api/ops/auth/apple/start" class="focus-ring flex h-12 w-full items-center justify-center gap-3 rounded-xl bg-stone-950 px-4 text-sm font-semibold text-white transition hover:bg-stone-800 dark:bg-white dark:text-stone-950 dark:hover:bg-stone-200"><UIcon name="i-simple-icons-apple" class="size-5" />{{ot('continueApple')}}</a>
        </div>
        <div class="mt-6 flex items-start gap-2.5 border-t border-stone-200 pt-5 dark:border-white/10"><UIcon name="i-lucide-shield-check" class="mt-0.5 size-4 shrink-0 text-moss-700 dark:text-moss-300" /><p class="text-xs leading-5 text-stone-500 dark:text-stone-400">Protected by an administrator allowlist and mandatory two-factor authentication.</p></div>
        <NuxtLink to="/" class="mt-5 self-start text-xs font-semibold text-stone-500 hover:text-stone-900 dark:text-stone-400 dark:hover:text-white">← Back to GrowForecast</NuxtLink>
      </div>
    </section>
  </main>
</template>
