<script setup lang="ts">
useSeoMeta({ robots: 'noindex,nofollow' })
const route=useRoute(), auth=useAuth(), request=import.meta.server?useRequestFetch():$fetch
const {data:t,refresh}=await useAsyncData(`support-${route.params.id}`,()=>request<any>(`/api/support/${route.params.id}`,{credentials:'include'}))
const body=ref(''),busy=ref(false),archiveBusy=ref(false),messageError=ref('')
const send=async()=>{busy.value=true;messageError.value='';try{await auth.mutate(`/api/support/${route.params.id}/messages`,'POST',{body:body.value});body.value='';await refresh()}catch(e){messageError.value=apiMessage(e)}finally{busy.value=false}}
const archive=async(value:boolean)=>{archiveBusy.value=true;try{await auth.mutate(`/api/support/${route.params.id}/archive`,'PUT',{archived:value});await refresh()}finally{archiveBusy.value=false}}
const statusTones:Record<string,string>={open:'bg-blue-100 text-blue-800 dark:bg-blue-400/15 dark:text-blue-200',in_progress:'bg-amber-100 text-amber-800 dark:bg-amber-400/15 dark:text-amber-200',waiting_for_customer:'bg-violet-100 text-violet-800 dark:bg-violet-400/15 dark:text-violet-200',resolved:'bg-emerald-100 text-emerald-800 dark:bg-emerald-400/15 dark:text-emerald-200',closed:'bg-stone-200 text-stone-700 dark:bg-white/10 dark:text-stone-300'}
const statusTone=computed(()=>statusTones[String(t.value?.status)]||'')
</script>

<template>
  <div v-if="t" class="app-page max-w-4xl">
    <NuxtLink to="/app/support" class="text-sm font-medium text-stone-500 hover:text-stone-900 dark:text-stone-400 dark:hover:text-white">← My requests</NuxtLink>
    <div class="mt-5 flex flex-wrap items-start justify-between gap-4 border-b border-stone-200 pb-6 dark:border-white/10">
      <div><div class="flex flex-wrap items-center gap-2"><p class="text-sm text-stone-500 dark:text-stone-400">{{t.reference}}</p><span class="rounded-full px-2.5 py-1 text-[.68rem] font-bold uppercase tracking-wide" :class="statusTone">{{t.status.replaceAll('_',' ')}}</span></div><h1 class="app-title mt-2">{{t.subject}}</h1><p class="mt-2 text-sm capitalize text-stone-500 dark:text-stone-400">{{t.category.replaceAll('_',' ')}} · updated {{new Date(t.updated_at).toLocaleString()}}</p></div>
      <UButton color="neutral" variant="outline" size="sm" :icon="t.archived_at?'i-lucide-archive-restore':'i-lucide-archive'" :loading="archiveBusy" @click="archive(!t.archived_at)">{{t.archived_at?'Restore':'Archive'}}</UButton>
    </div>

    <div class="mt-6 space-y-3">
      <article v-for="m in t.messages" :key="m.id" class="w-fit max-w-[min(42rem,88%)] rounded-xl border px-4 py-3" :class="m.author_type==='customer'?'ml-auto border-moss-600/20 bg-moss-700 text-white dark:bg-moss-800':'border-stone-200 bg-white text-stone-900 dark:border-white/10 dark:bg-[#1b1e19] dark:text-stone-100'">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1"><p class="text-xs font-bold" :class="m.author_type==='customer'?'text-moss-100':'text-moss-700 dark:text-moss-300'">{{m.author_type==='admin'?'GrowForecast Support':m.author}}</p><time class="text-[11px] opacity-60">{{new Date(m.created_at).toLocaleString()}}</time></div>
        <p class="mt-2 whitespace-pre-wrap text-sm leading-6">{{m.body}}</p>
      </article>
    </div>

    <div v-if="t.archived_at" class="mt-6 rounded-xl border border-stone-200 bg-stone-50 p-4 text-sm text-stone-600 dark:border-white/10 dark:bg-white/[.03] dark:text-stone-300">This request is archived. Restore it to continue the conversation.</div>
    <form v-else-if="t.status!=='closed'" class="mt-6 rounded-xl border border-stone-200 bg-white p-4 dark:border-white/10 dark:bg-[#1b1e19]" @submit.prevent="send">
      <label class="text-sm font-semibold text-stone-900 dark:text-stone-100" for="support-reply">Reply</label><p class="mt-1 text-xs text-stone-500 dark:text-stone-400">Your message will be added to this conversation and sent to GrowForecast Support.</p>
      <UTextarea id="support-reply" v-model="body" required :rows="4" placeholder="Write a reply…" class="mt-3 w-full"/>
      <div class="mt-3 flex items-center justify-between gap-3"><p class="text-xs text-red-600 dark:text-red-300">{{messageError}}</p><UButton type="submit" icon="i-lucide-send" :loading="busy">Send reply</UButton></div>
    </form>
    <div v-else class="mt-6 rounded-xl border border-stone-200 bg-stone-50 p-4 text-sm text-stone-600 dark:border-white/10 dark:bg-white/[.03] dark:text-stone-300">This request is closed. Create a new request if you need more help.</div>
  </div>
</template>
