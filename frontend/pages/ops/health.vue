<script setup lang="ts">
import type {WorkerHealth} from '~/types/opsJobs'
definePageMeta({layout:'ops'})
useSeoMeta({title:'Worker health | GrowForecast Ops',robots:'noindex,nofollow'})
const ops=useOps()
const {data,status,error,refresh}=await useAsyncData('ops-worker-health',()=>ops.request<WorkerHealth>('/jobs/workers'),{dedupe:'defer'})
const reload=()=>refresh({dedupe:'defer'})
useOpsJobPolling(reload,()=>status.value==='pending')
</script>
<template><div class="space-y-6"><header class="flex items-start justify-between gap-4"><div><p class="text-xs font-bold uppercase tracking-widest text-moss-700">System</p><h1 class="mt-2 text-3xl font-semibold">Worker health</h1><p class="mt-2 text-sm text-stone-500">River worker heartbeats and current queue activity. Refreshes every 20 seconds while visible.</p></div><UButton color="neutral" variant="outline" :loading="status==='pending'" @click="reload">Refresh</UButton></header><UAlert v-if="error" color="error" variant="subtle" title="Health monitoring unavailable" description="Worker status cannot be determined. Try refreshing."/><OpsWorkerHealth v-else-if="data" :health="data"/><USkeleton v-else class="h-64 w-full"/><NuxtLink to="/ops/jobs" class="text-sm text-moss-700 hover:underline">View background jobs →</NuxtLink></div></template>
