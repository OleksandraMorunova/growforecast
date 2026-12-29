<script setup lang="ts">
const props=defineProps<{password:string}>()
const rules=computed(()=>[
  {label:'Use at least 12 characters',ok:props.password.length>=12},
  {label:'Add an uppercase letter',ok:/[A-Z]/.test(props.password)},
  {label:'Add a lowercase letter',ok:/[a-z]/.test(props.password)},
  {label:'Add a number',ok:/[0-9]/.test(props.password)},
  {label:'Add a special character',ok:/[^A-Za-z0-9]/.test(props.password)}
])
const score=computed(()=>rules.value.filter(rule=>rule.ok).length)
const next=computed(()=>rules.value.find(rule=>!rule.ok)?.label||'Strong password')
</script>
<template>
  <Transition name="password-hint">
    <div v-if="password" class="mt-2" aria-live="polite">
      <div class="flex gap-1" aria-hidden="true"><span v-for="index in 5" :key="index" class="h-1 flex-1 rounded-full transition-colors duration-300" :class="index<=score?'bg-moss-500':'bg-stone-200 dark:bg-stone-700'"/></div>
      <p class="mt-2 text-xs" :class="score===5?'font-medium text-moss-700 dark:text-moss-300':'text-stone-500'">{{next}}</p>
    </div>
  </Transition>
</template>
<style scoped>
.password-hint-enter-active,.password-hint-leave-active{transition:opacity .18s ease,transform .18s ease}.password-hint-enter-from,.password-hint-leave-to{opacity:0;transform:translateY(-3px)}
</style>
