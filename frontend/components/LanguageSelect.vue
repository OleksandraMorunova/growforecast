<script setup lang="ts">
import type { AppLocale } from '~/composables/useLocale'
const { locale, setLocale, locales, t } = useLocale()
const open = ref(false)
const root = ref<HTMLElement | null>(null)
const current = computed(() => locales.find(item => item.code === locale.value) ?? locales[0])
function choose(code: AppLocale) { setLocale(code); open.value = false }
function closeOutside(event: PointerEvent) {
  if (open.value && root.value && !root.value.contains(event.target as Node)) open.value = false
}
onMounted(() => document.addEventListener('pointerdown', closeOutside))
onBeforeUnmount(() => document.removeEventListener('pointerdown', closeOutside))
</script>

<template>
  <div ref="root" class="relative" @keydown.esc="open=false">
    <button type="button" class="focus-ring inline-flex h-9 items-center gap-1.5 rounded-full border border-current/20 px-2.5 text-xs font-bold transition hover:bg-current/5" :aria-label="t('language')" :aria-expanded="open" @click="open=!open">
      <UIcon name="i-lucide-languages" class="size-4" /><span>{{current.short}}</span><UIcon name="i-lucide-chevron-down" class="size-3 opacity-60" />
    </button>
    <div v-if="open" class="absolute end-0 z-50 mt-2 w-48 overflow-hidden rounded-xl border border-stone-200 bg-white p-1.5 text-stone-900 shadow-xl dark:border-stone-700 dark:bg-[#20231f] dark:text-stone-100">
      <button v-for="item in locales" :key="item.code" type="button" class="flex w-full items-center justify-between rounded-lg px-3 py-2.5 text-start text-sm transition hover:bg-stone-100 dark:hover:bg-white/10" :class="item.code===locale ? 'font-bold text-moss-700 dark:text-moss-300' : ''" @click="choose(item.code)"><span>{{item.label}}</span><UIcon v-if="item.code===locale" name="i-lucide-check" class="size-4" /></button>
    </div>
  </div>
</template>
