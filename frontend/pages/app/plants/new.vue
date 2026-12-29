<script setup lang="ts">
import type { PlantInput } from '~/types/api';
useSeoMeta({ title: 'Add Plant | GrowForecast', robots: 'noindex, nofollow' });
const api = useApi(); const error = ref(''); const limitReached=ref(false); const saving = ref(false)
async function save(input: PlantInput, image: File | null) { saving.value = true; error.value = ''; limitReached.value=false; try { const plant = await api.createPlant(input); if (image) await api.uploadPlantImage(plant.id, image); await navigateTo('/app/plants'); } catch (e) { error.value = apiMessage(e); limitReached.value=apiErrorCode(e)==='plan_limit_reached'; } finally { saving.value = false } }
</script>
<template><div class="app-page"><p class="eyebrow">Plants</p><h1 class="app-title mt-2">Add plant</h1><p class="mb-7 mt-2 text-sm text-stone-500">Add a crop and its normal production duration.</p><p v-if="error" class="mb-4 max-w-2xl rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700">{{error}} <UButton v-if="limitReached" to="/pricing" size="xs" color="error" variant="soft" class="ml-2">View plans</UButton></p><PlantForm submit-label="Create plant" :busy="saving" @submit="save" /></div></template>
