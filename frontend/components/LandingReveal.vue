<script setup lang="ts">
const root = ref<HTMLElement>()
let context: { revert: () => void } | undefined
onMounted(async () => {
  if (!root.value || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const { default: gsap } = await import('gsap')
  const { ScrollTrigger } = await import('gsap/ScrollTrigger')
  gsap.registerPlugin(ScrollTrigger)
  context = gsap.context(() => {
    const content = root.value!.firstElementChild || root.value!
    gsap.fromTo(content,
      { opacity: 0, y: 84, scale: .975 },
      { opacity: 1, y: 0, scale: 1, duration: 1.15, ease: 'power4.out', scrollTrigger: { trigger: root.value, start: 'top 88%', once: true } }
    )
  }, root.value)
})
onBeforeUnmount(() => context?.revert())
</script>
<template><div ref="root"><slot /></div></template>
