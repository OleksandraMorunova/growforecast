<script setup lang="ts">
import type { PlantInput } from '~/types/api'
const props = defineProps<{ initial?: PlantInput; submitLabel: string; busy?: boolean; imageUrl?: string }>()
const emit = defineEmits<{ submit: [PlantInput, File | null, boolean] }>()
const form = reactive<PlantInput>(props.initial ? {
  name: props.initial.name,
  variety: props.initial.variety,
  container_size: props.initial.container_size,
  default_grow_days: props.initial.default_grow_days,
  space_units: props.initial.space_units
} : { name: '', variety: '', container_size: '', default_grow_days: 90, space_units: 1 })
const imageFile = ref<File | null>(null)
const previewUrl = ref('')
const removeImage = ref(false)
function chooseImage(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0] || null
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
  imageFile.value = file
  previewUrl.value = file ? URL.createObjectURL(file) : ''
  removeImage.value = false
}
function clearImage() {
  if (previewUrl.value) URL.revokeObjectURL(previewUrl.value)
  previewUrl.value = ''
  imageFile.value = null
  removeImage.value = true
}
onBeforeUnmount(() => { if (previewUrl.value) URL.revokeObjectURL(previewUrl.value) })
</script>
<template><form class="app-panel max-w-2xl p-5 sm:p-7" @submit.prevent="emit('submit',{...form},imageFile,removeImage)"><div class="mb-7 flex flex-col gap-4 border-b border-stone-200 pb-7 dark:border-stone-700 sm:flex-row sm:items-center"><div class="grid size-24 shrink-0 place-items-center overflow-hidden rounded-xl border border-stone-200 bg-stone-100 text-stone-400 dark:border-stone-700 dark:bg-stone-800"><img v-if="previewUrl || (imageUrl && !removeImage)" :src="previewUrl || imageUrl" alt="Plant preview" class="h-full w-full object-cover"/><UIcon v-else name="i-lucide-image-plus" class="size-7"/></div><div><p class="text-sm font-semibold">Plant photo <span class="font-normal text-stone-400">(optional)</span></p><p class="mt-1 text-xs leading-5 text-stone-500 dark:text-stone-300">JPEG, PNG, or WebP. Maximum 5 MB.</p><div class="mt-3 flex flex-wrap gap-2"><label class="focus-ring inline-flex cursor-pointer items-center gap-2 rounded-lg bg-moss-700 px-3 py-2 text-xs font-semibold text-white hover:bg-moss-800"><UIcon name="i-lucide-upload" class="size-4"/>Choose image<input class="sr-only" type="file" accept="image/jpeg,image/png,image/webp" @change="chooseImage"/></label><button v-if="previewUrl || (imageUrl && !removeImage)" type="button" class="rounded-lg px-3 py-2 text-xs font-semibold text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-950/30" @click="clearImage">Remove</button></div></div></div><div class="grid gap-5 sm:grid-cols-2"><UFormField label="Name" required><UInput v-model.trim="form.name" required placeholder="Hydrangea" size="lg" class="w-full" /></UFormField><UFormField label="Variety" hint="Optional"><UInput v-model.trim="form.variety" placeholder="Limelight" size="lg" class="w-full" /></UFormField><UFormField label="Container size" required><UInput v-model.trim="form.container_size" required placeholder="2L" size="lg" class="w-full" /></UFormField><UFormField label="Default grow days" required><UInput v-model.number="form.default_grow_days" required min="1" type="number" size="lg" class="w-full" /></UFormField><UFormField label="Space units per plant" description="Capacity consumed by one plant in production." required><UInput v-model.number="form.space_units" required min="0.01" step="0.01" type="number" size="lg" class="w-full" /></UFormField></div><div class="mt-7 flex flex-wrap gap-3"><UButton type="submit" size="lg" :loading="busy">{{submitLabel}}</UButton><UButton to="/app/plants" color="neutral" variant="ghost" size="lg">Cancel</UButton></div></form></template>
