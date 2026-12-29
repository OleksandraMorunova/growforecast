<script setup lang="ts">
defineProps<{ title: string; description: string; action?: string; to?: string }>();
</script>
<template><div class="app-panel px-6 py-16 text-center"><span class="mx-auto grid size-11 place-items-center rounded-full bg-moss-50 text-moss-700 dark:bg-moss-900 dark:text-moss-200"><UIcon name="i-lucide-sprout" class="size-5" /></span><h2 class="mt-5 font-semibold text-stone-950 dark:text-stone-50">{{title}}</h2><p class="mx-auto mt-2 max-w-md text-sm leading-6 text-stone-500 dark:text-stone-300">{{description}}</p><UButton v-if="action && to" :to="to" class="mt-6" trailing-icon="i-lucide-arrow-right">{{action}}</UButton></div></template>
