<script setup lang="ts">
import type { Plant, PlantInput } from '~/types/api';
useSeoMeta({ title: 'Edit Plant | GrowForecast', robots: 'noindex, nofollow' });
const id = Number(useRoute().params.id); const api = useApi();
const { data: plant, error: loadError } = await useAsyncData<Plant>(`plant-${id}`, () => api.plant(id)); const error = ref(''); const saving = ref(false)
async function save(input: PlantInput, image: File | null, removeImage: boolean) { saving.value = true; error.value = ''; try { await api.updatePlant(id, input); if (image) await api.uploadPlantImage(id, image); else if (removeImage && plant.value?.has_image) await api.deletePlantImage(id); await navigateTo('/app/plants'); } catch (e) { error.value = apiMessage(e); } finally { saving.value = false } }
</script>
<template><div class="app-page"><p class="eyebrow">Plants</p><h1 class="app-title mt-2">Edit plant</h1><p v-if="loadError" class="app-panel mt-6 border-red-200 p-5 text-sm text-red-700">Plant could not be loaded.</p><template v-else-if="plant"><p v-if="error" class="my-5 max-w-2xl rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700">{{error}}</p><PlantForm class="mt-7" :initial="plant" :image-url="plant.has_image ? api.plantImageUrl(plant.id, plant.image_updated_at) : undefined" submit-label="Save changes" :busy="saving" @submit="save" /></template></div></template>
