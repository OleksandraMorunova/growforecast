<script setup lang="ts">
const { locale } = useLocale()
const direction = computed(() => locale.value === 'he' ? 'rtl' : 'ltr')
useHead({ htmlAttrs: { lang: locale, dir: direction } })
</script>

<template>
  <UApp>
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UApp>
</template>
