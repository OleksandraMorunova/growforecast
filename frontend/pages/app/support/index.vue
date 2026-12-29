<script setup lang="ts">
useSeoMeta({ title: 'Support | GrowForecast', robots: 'noindex,nofollow' })
const auth = useAuth()
const request = import.meta.server ? useRequestFetch() : $fetch
const archived = ref(false)
const { data, error, pending, refresh } = await useAsyncData<any[]>('support-tickets', () => request<any[]>(`/api/support?archived=${archived.value}`, { credentials: 'include' }), { watch: [archived] })
const busy = ref<number | null>(null)
const archive = async (ticket: any, value: boolean) => {
  busy.value = ticket.id
  try { await auth.mutate(`/api/support/${ticket.id}/archive`, 'PUT', { archived: value }); await refresh() }
  finally { busy.value = null }
}
const statusTone = (status: string) => ({open:'bg-blue-100 text-blue-800 dark:bg-blue-400/15 dark:text-blue-200',in_progress:'bg-amber-100 text-amber-800 dark:bg-amber-400/15 dark:text-amber-200',waiting_for_customer:'bg-violet-100 text-violet-800 dark:bg-violet-400/15 dark:text-violet-200',resolved:'bg-emerald-100 text-emerald-800 dark:bg-emerald-400/15 dark:text-emerald-200',closed:'bg-stone-200 text-stone-700 dark:bg-white/10 dark:text-stone-300'}[status] || '')
</script>

<template>
  <div class="app-page max-w-6xl">
    <div class="flex flex-wrap items-end justify-between gap-4">
      <div><p class="eyebrow">GrowForecast Support</p><h1 class="app-title mt-2">My requests</h1><p class="mt-2 max-w-2xl text-sm leading-6 text-stone-600 dark:text-stone-300">Ask about your account, production data, forecast, or anything that is not working. Replies stay here and are also sent to your email.</p></div>
      <UButton to="/app/support/new" icon="i-lucide-message-square-plus">Contact support</UButton>
    </div>

    <div class="mt-7 flex w-fit rounded-lg border border-stone-200 bg-white p-1 dark:border-white/10 dark:bg-[#1b1e19]">
      <button class="rounded-md px-4 py-2 text-sm font-semibold transition" :class="!archived?'bg-stone-900 text-white dark:bg-white dark:text-stone-950':'text-stone-500 dark:text-stone-400'" @click="archived=false">Active</button>
      <button class="rounded-md px-4 py-2 text-sm font-semibold transition" :class="archived?'bg-stone-900 text-white dark:bg-white dark:text-stone-950':'text-stone-500 dark:text-stone-400'" @click="archived=true">Archive</button>
    </div>

    <div v-if="pending" class="app-panel mt-5 p-6"><USkeleton class="h-16 w-full"/><USkeleton class="mt-3 h-16 w-full"/></div>
    <p v-else-if="error" class="mt-5 rounded-lg border border-red-300 bg-red-50 p-4 text-sm text-red-700 dark:border-red-400/20 dark:bg-red-400/10 dark:text-red-200">Support requests could not be loaded. Please refresh the page.</p>
    <div v-else-if="data?.length" class="app-panel mt-5 overflow-x-auto">
      <table class="data-table"><thead><tr><th>Request</th><th>Status</th><th>Last update</th><th><span class="sr-only">Actions</span></th></tr></thead><tbody>
        <tr v-for="ticket in data" :key="ticket.id">
          <td class="min-w-72"><NuxtLink :to="`/app/support/${ticket.id}`" class="font-semibold text-moss-700 dark:text-moss-300">{{ticket.subject}}</NuxtLink><p class="mt-1 text-xs text-stone-500 dark:text-stone-400">{{ticket.reference}} · {{ticket.category.replaceAll('_',' ')}} · created {{new Date(ticket.created_at).toLocaleDateString()}}</p></td>
          <td><span class="inline-flex whitespace-nowrap rounded-full px-2.5 py-1 text-[.68rem] font-bold uppercase tracking-wide" :class="statusTone(ticket.status)">{{ticket.status.replaceAll('_',' ')}}</span></td>
          <td class="whitespace-nowrap text-stone-600 dark:text-stone-300">{{new Date(ticket.updated_at).toLocaleString()}}</td>
          <td class="text-right"><UButton color="neutral" variant="ghost" size="sm" :icon="archived?'i-lucide-archive-restore':'i-lucide-archive'" :loading="busy===ticket.id" @click="archive(ticket,!archived)">{{archived?'Restore':'Archive'}}</UButton></td>
        </tr>
      </tbody></table>
    </div>
    <div v-else-if="archived" class="mt-5"><EmptyState title="Archive is empty" description="Requests you archive appear here. Resolved or closed requests are archived automatically after one month." /></div>
    <div v-else class="mt-5"><EmptyState title="No active support requests" description="Contact GrowForecast Support when you need help with your account, forecast, or production data." action="Contact support" to="/app/support/new"/></div>
  </div>
</template>
