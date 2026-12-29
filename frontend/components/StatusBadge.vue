<script setup lang="ts">
defineProps<{ status: string }>();
const { t } = useLocale()
</script>
<template><span class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold" :class="status==='ready'?'bg-moss-100 text-moss-800':status==='growing'?'bg-amber-100 text-amber-800':status==='completed'?'bg-stone-200 text-stone-700':'bg-red-100 text-red-700'"><span class="size-1.5 rounded-full bg-current" />{{ t(status) }}</span></template>
