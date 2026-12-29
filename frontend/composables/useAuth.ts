import type { AuthState } from '~/types/api'
export const useAuth = () => {
  const state = useState<AuthState | null>('auth', () => null)
  const loaded = useState('auth-loaded', () => false)
  const request = import.meta.server ? useRequestFetch() : $fetch
  const load = async (force=false) => {
    if (loaded.value && !force) return state.value
    try {
      state.value = await request<AuthState>('/api/auth/me', { credentials:'include' })
      if (state.value.user.preferred_locale) useLocale().setLocale(state.value.user.preferred_locale)
    } catch { state.value = null }
    loaded.value = true
    return state.value
  }
  const mutate = async <T>(path:string, method:'POST'|'PUT'|'DELETE', body?:unknown) => $fetch<T>(path, { method, body: body as any, credentials:'include', headers: state.value?.csrf_token ? {'X-CSRF-Token':state.value.csrf_token} : undefined })
  return { state, loaded, load, mutate }
}
