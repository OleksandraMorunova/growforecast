<script setup lang="ts">
const { ot, dateTime: opsDateTime, date: opsDate } = useOpsLocale()
definePageMeta({ layout: false })
useSeoMeta({ title: 'Set up two-factor authentication | GrowForecast', robots: 'noindex,nofollow' })
const request = import.meta.server ? useRequestFetch() : $fetch
const data = await request<{secret:string;qr_data_url:string}>('/api/ops/auth/2fa/setup', { credentials:'include' })
const code=ref(''), recovery=ref<string[]>([]), error=ref(''), busy=ref(false), copied=ref(false)
const copySecret=async()=>{await navigator.clipboard.writeText(data.secret);copied.value=true;setTimeout(()=>copied.value=false,1800)}
const submit=async()=>{busy.value=true;error.value='';try{const r=await $fetch<{recovery_codes:string[]}>('/api/ops/auth/2fa/setup',{method:'POST',body:{code:code.value.replace(/\s/g,'')},credentials:'include'});recovery.value=r.recovery_codes}catch(e){error.value=apiMessage(e)}finally{busy.value=false}}
</script>

<template>
  <main class="min-h-[100svh] bg-[#10120f] px-4 py-6 text-stone-100 sm:px-6 sm:py-10">
    <section v-if="!recovery.length" class="mx-auto w-full max-w-4xl overflow-hidden rounded-3xl border border-white/10 bg-[#1a1d18] shadow-2xl">
      <header class="border-b border-white/10 px-6 py-5 sm:px-8"><div class="flex items-center gap-2 text-sm font-semibold"><BrandMark/>GrowForecast <span class="rounded-full bg-amber-300/10 px-2 py-0.5 text-[.65rem] font-bold tracking-wider text-amber-200">OPS</span></div></header>
      <div class="grid lg:grid-cols-[1.15fr_.85fr]">
        <div class="px-6 py-7 sm:px-8 sm:py-8">
          <p class="text-xs font-bold uppercase tracking-[.18em] text-moss-300">{{ot('requiredSecurity')}}</p>
          <h1 class="mt-3 text-3xl font-semibold tracking-[-.04em] text-white">{{ot('setup2fa')}}</h1>
          <p class="mt-3 max-w-xl text-sm leading-6 text-stone-300">You need an authenticator app on your phone. It creates a new six-digit code every 30 seconds.</p>
          <ol class="mt-7 space-y-6">
            <li class="flex gap-4"><span class="grid size-7 shrink-0 place-items-center rounded-full bg-moss-300 text-xs font-bold text-moss-950">1</span><div><h2 class="font-semibold text-white">{{ot('openAuthenticator')}}</h2><p class="mt-1 text-sm leading-6 text-stone-400">Use 1Password, Google Authenticator, Microsoft Authenticator, or Apple Passwords. Choose <strong class="text-stone-200">Add account</strong> and then <strong class="text-stone-200">Scan QR code</strong>.</p></div></li>
            <li class="flex gap-4"><span class="grid size-7 shrink-0 place-items-center rounded-full bg-moss-300 text-xs font-bold text-moss-950">2</span><div class="min-w-0"><h2 class="font-semibold text-white">{{ot('scanQr')}}</h2><p class="mt-1 text-sm leading-6 text-stone-400">If scanning is unavailable, enter this setup key manually:</p><div class="mt-3 flex items-center gap-2 rounded-lg border border-white/10 bg-black/20 p-2 pl-3"><code class="min-w-0 flex-1 break-all text-xs text-stone-200">{{data.secret}}</code><button class="shrink-0 rounded-md px-2.5 py-1.5 text-xs font-semibold text-moss-300 hover:bg-white/5" type="button" @click="copySecret">{{copied?ot('copied'):ot('copy')}}</button></div></div></li>
            <li class="flex gap-4"><span class="grid size-7 shrink-0 place-items-center rounded-full bg-moss-300 text-xs font-bold text-moss-950">3</span><div class="w-full"><h2 class="font-semibold text-white">{{ot('enterSixDigit')}}</h2><p class="mt-1 text-sm leading-6 text-stone-400">Enter the current code shown beside GrowForecast in your app.</p><form class="mt-3" @submit.prevent="submit"><input v-model="code" inputmode="numeric" autocomplete="one-time-code" maxlength="8" autofocus placeholder="000 000" class="h-12 w-full rounded-xl border border-white/15 bg-[#0f110e] px-4 text-center font-mono text-xl tracking-[.28em] text-white outline-none focus:border-moss-300"><p v-if="error" class="mt-2 text-sm text-red-300">{{error}}</p><button type="submit" :disabled="busy || code.replace(/\s/g,'').length!==6" class="mt-3 h-11 w-full rounded-xl bg-moss-300 text-sm font-bold text-moss-950 transition hover:bg-moss-200 disabled:cursor-not-allowed disabled:opacity-40">{{busy?ot('checking'):ot('enable2fa')}}</button></form></div></li>
          </ol>
        </div>
        <aside class="grid place-items-center border-t border-white/10 bg-[#151713] p-7 lg:border-l lg:border-t-0"><div class="text-center"><div class="rounded-2xl bg-white p-4 shadow-xl"><img :src="data.qr_data_url" alt="GrowForecast two-factor setup QR code" class="size-56 sm:size-64"></div><p class="mt-4 text-xs text-stone-400">Scan with your phone’s authenticator app</p></div></aside>
      </div>
    </section>

    <section v-else class="mx-auto w-full max-w-xl rounded-3xl border border-white/10 bg-[#1a1d18] p-6 shadow-2xl sm:p-8">
      <div class="grid size-11 place-items-center rounded-full bg-moss-300/15 text-moss-300"><UIcon name="i-lucide-shield-check" class="size-5"/></div><h1 class="mt-5 text-3xl font-semibold tracking-[-.04em]">{{ot('recoveryCodes')}}</h1><p class="mt-3 text-sm leading-6 text-stone-300">Store these somewhere safe, such as your password manager. Each code works once if you lose access to your authenticator. They will not be shown again.</p><div class="mt-6 grid grid-cols-2 gap-2 rounded-xl border border-white/10 bg-black/20 p-4 font-mono text-sm"><span v-for="c in recovery" :key="c" class="rounded bg-white/5 px-2 py-1 text-center">{{c}}</span></div><UButton to="/ops" block class="mt-6">{{ot('savedCodes')}}</UButton>
    </section>
  </main>
</template>
