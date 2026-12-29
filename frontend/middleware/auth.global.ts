export default defineNuxtRouteMiddleware(async (to) => {
  if (to.path.startsWith('/ops') && !['/ops/login','/ops/2fa','/ops/2fa/setup'].includes(to.path)) {
    const admin=await useOps().load()
    if(!admin)return navigateTo('/ops/login')
  }
  if (to.path.startsWith('/app') || to.path === '/onboarding') {
    const state = await useAuth().load()
    if (!state) return navigateTo(`/login?redirect=${encodeURIComponent(to.fullPath)}`)
    if (!state.nursery && to.path !== '/onboarding') return navigateTo('/onboarding')
    if (state.nursery && to.path === '/onboarding') return navigateTo('/app')
  }
})
