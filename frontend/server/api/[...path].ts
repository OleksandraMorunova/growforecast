import { proxyRequest } from 'h3'
export default defineEventHandler((event) => {
  const config = useRuntimeConfig(event)
  const suffix = event.path.replace(/^\/api/, '')
  // A reverse proxy must pass OAuth redirects back to the browser. Following
  // them here would render Google's HTML under localhost, where its scripts
  // and form submission cannot work correctly.
  return proxyRequest(event, `${config.apiBase}${suffix}`, {
    fetchOptions: { redirect: 'manual' }
  })
})
