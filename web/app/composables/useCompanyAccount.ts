const invitationKey = 'planee-invitation'

// The invitation token survives the trip to the company sign-in page in this tab only.
export function keepInvitation(token: string) {
  try { sessionStorage.setItem(invitationKey, token) } catch { /* Storage can be disabled. Open the link again. */ }
}

export function takeInvitation() {
  try {
    const token = sessionStorage.getItem(invitationKey) ?? ''
    sessionStorage.removeItem(invitationKey)
    return token
  } catch { return '' }
}

export function afterSignIn(next: unknown) {
  if (typeof next === 'string' && /^\/(?![/\\])/.test(next)) return next
  try { return sessionStorage.getItem(invitationKey) ? '/invite' : '/' } catch { return '/' }
}

export function useCompanyAccount() {
  const enabled = useState('planee-company-account', () => false)

  async function load() {
    // Without an answer, the password form still works.
    try { enabled.value = (await api<{ enabled?: boolean }>('/auth/sso')).enabled === true } catch { /* Keep the last state. */ }
    return enabled.value
  }

  // A page that leaves by itself keeps no history entry, so Back never returns to a page that is about to leave again.
  async function open(action: 'login' | 'connect', next: string, silent = false, replace = silent) {
    const { url } = await api<{ url: string }>('/auth/sso/' + action, { method: 'POST', body: { next, silent } })
    if (replace) window.location.replace(url)
    else window.location.assign(url)
  }

  return { enabled, load, open }
}
