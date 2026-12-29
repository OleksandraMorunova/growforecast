<script setup lang="ts">
const props=defineProps<{state:string}>()
const label=computed(()=>({available:'Pending',pending:'Pending',running:'Running',scheduled:'Scheduled',retryable:'Retryable',discarded:'Failed',completed:'Completed',cancelled:'Cancelled'} as Record<string,string>)[props.state]||props.state)
const colors:Record<string,'error'|'success'|'info'|'warning'|'neutral'>={discarded:'error',completed:'success',running:'info',retryable:'warning',scheduled:'neutral',cancelled:'neutral'}
const color=computed(()=>colors[props.state]||'neutral')
</script>
<template><UBadge :color="color" variant="subtle" size="sm">{{label}}</UBadge></template>
