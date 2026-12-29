import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

type Reply = { status: number; code: string } | undefined
interface Write { section: string; body: Record<string, unknown> }

function initial() {
  return {
    version: 3, installation_address: 'https://192.0.2.10', public_address: '', recent_sign_in: true, trusted_proxies: [] as string[],
    sso: {
      enabled: false, issuer: '', client_id: '', secret_saved: false, key_available: true, connected: 0, without_password: 0,
      redirect_url: 'https://192.0.2.10/auth/callback', logout_url: 'https://192.0.2.10/auth/backchannel-logout',
    },
  }
}

// The API rules have their own integration tests, so the page is checked against a stand-in that remembers what is saved.
async function stub(page: Page, options: { admin?: boolean; change?: (settings: ReturnType<typeof initial>) => void } = {}) {
  const settings = initial()
  options.change?.(settings)
  const writes: Write[] = []
  const control = { settings, writes, refuse: undefined as Reply, signedOut: 0 }
  await page.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname.replace('/api/v1', '')
    if (path === '/auth/me') return route.fulfill({ json: { id: 'admin', name: 'Sam Admin', email: 'sam@example.test', platform_admin: options.admin ?? true } })
    if (path === '/auth/sso') return route.fulfill({ json: { enabled: settings.sso.enabled } })
    if (path === '/auth/logout') { control.signedOut++; return route.fulfill({ status: 204 }) }
    if (path === '/notifications') return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
    if (path === '/events') return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
    if (path === '/admin/system-settings') return route.fulfill({ json: settings })
    if (path.startsWith('/admin/system-settings/')) {
      const body = route.request().postDataJSON()
      const section = path.split('/').pop()!
      writes.push({ section, body })
      if (control.refuse) return route.fulfill({ status: control.refuse.status, json: { code: control.refuse.code } })
      settings.version++
      if (section === 'address') settings.public_address = body.address
      if (section === 'proxies') settings.trusted_proxies = body.proxies.map((item: string) => item.includes('/') ? item : item + '/32')
      if (section === 'sso') Object.assign(settings.sso, body.enabled ? { enabled: true, issuer: body.issuer, client_id: body.client_id, secret_saved: true } : { enabled: false })
      return route.fulfill({ json: settings })
    }
    return route.fulfill({ json: [] })
  })
  return control
}

async function audit(page: Page) {
  await page.evaluate(() => Promise.allSettled(document.getAnimations().filter(item => item.effect?.getTiming().iterations !== Infinity).map(item => item.finished)))
  expect((await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()).violations).toEqual([])
}

const noSideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)

test('the account menu opens system settings below Settings, and each card saves by itself', async ({ page }) => {
  const control = await stub(page)
  await page.goto('/')
  await page.getByRole('button', { name: 'Sam Admin' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Settings', 'System settings', 'User management', 'Sign out'])
  await page.getByRole('menuitem', { name: 'System settings' }).click()
  await expect(page).toHaveURL(/\/system$/)
  await expect(page.getByRole('heading', { name: 'System settings' })).toBeFocused()

  // A draft in one card survives saving another.
  await page.getByLabel('Proxy addresses').fill('192.0.2.43\n198.51.100.0/24, 192.0.2.44')
  await page.getByRole('textbox', { name: 'Public address' }).fill('Planee.Example.com/')
  await page.getByRole('button', { name: 'Save address' }).click()
  await expect(page.getByRole('link', { name: 'Open Planee at this address to check it' })).toHaveAttribute('href', 'https://planee.example.com')
  await expect(page.getByRole('textbox', { name: 'Public address' })).toHaveValue('https://planee.example.com')
  await page.getByRole('button', { name: 'Save proxies' }).click()
  await expect(page.getByText('Saved.', { exact: true })).toBeVisible()
  await expect(page.getByLabel('Proxy addresses')).toHaveValue('192.0.2.43\n198.51.100.0/24\n192.0.2.44')
  expect(control.writes).toEqual([
    { section: 'address', body: { version: 3, address: 'https://planee.example.com' } },
    { section: 'proxies', body: { version: 4, proxies: ['192.0.2.43', '198.51.100.0/24', '192.0.2.44'] } },
  ])

  await expect(page.getByLabel('Client secret')).toHaveCount(0)
  await page.getByRole('checkbox', { name: 'Allow sign-in with a company account' }).click()
  await expect(page.getByLabel('Redirect address', { exact: true })).toHaveValue('https://192.0.2.10/auth/callback')
  await page.getByLabel('Address of the sign-in service').fill('sso.example.com/')
  await page.getByLabel('Client ID').fill('planee')
  await page.getByLabel('Client secret').fill('a secret for the test')
  await audit(page)
  await page.getByRole('button', { name: 'Check and save' }).click()
  await expect(page.getByText('Company sign-in is on.')).toBeVisible()
  expect(control.writes[2]).toEqual({ section: 'sso', body: { version: 5, enabled: true, issuer: 'https://sso.example.com', client_id: 'planee', client_secret: 'a secret for the test' } })
  await expect(page.getByLabel('Client secret')).toHaveValue('')
  await expect(page.getByText('Saved. Leave empty to keep it.')).toBeVisible()
  await page.getByRole('button', { name: 'Check and save' }).click()
  await expect.poll(() => control.writes.length).toBe(4)
  expect(control.writes[3]!.body.client_secret).toBe('')
})

test('a refusal names the field, and nothing typed is lost', async ({ page }) => {
  const control = await stub(page)
  await page.goto('/system')
  await page.getByRole('checkbox', { name: 'Allow sign-in with a company account' }).click()
  await page.getByLabel('Address of the sign-in service').fill('https://sso.example.com')
  await page.getByLabel('Client ID').fill('planee')
  await page.getByLabel('Client secret').fill('wrong secret')
  for (const [code, label, message] of [
    ['ssoCheckFailed', 'Address of the sign-in service', 'found no working company sign-in service'],
    ['invalidClientID', 'Client ID', 'Enter the client ID'],
    ['ssoClientRefused', 'Client secret', 'refused this client ID or secret'],
  ] as const) {
    control.refuse = { status: 422, code }
    await page.getByRole('button', { name: 'Check and save' }).click()
    const field = page.getByLabel(label)
    await expect(field).toBeFocused()
    await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(field).toHaveAccessibleDescription(new RegExp(message))
  }
  await expect(page.getByLabel('Client secret')).toHaveValue('wrong secret')
  await audit(page)
  control.refuse = { status: 422, code: 'invalidAddress' }
  await page.getByRole('textbox', { name: 'Public address' }).fill('https://planee.example.com/path')
  await page.getByRole('button', { name: 'Save address' }).click()
  await expect(page.getByRole('textbox', { name: 'Public address' })).toBeFocused()
  expect(control.writes.at(-1)!.body.address).toBe('https://planee.example.com/path')
  control.refuse = { status: 422, code: 'invalidProxies' }
  await page.getByLabel('Proxy addresses').fill('0.0.0.0/0')
  await page.getByRole('button', { name: 'Save proxies' }).click()
  await expect(page.getByLabel('Proxy addresses')).toHaveAccessibleDescription(/Very large ranges are not accepted/)

  control.refuse = { status: 409, code: 'settingsChanged' }
  control.settings.trusted_proxies = ['192.0.2.99/32']
  await page.getByRole('button', { name: 'Save proxies' }).click()
  await page.getByRole('button', { name: 'Reload settings' }).click()
  await expect(page.getByLabel('Proxy addresses')).toHaveValue('192.0.2.99')
})

test('changing or turning off company sign-in asks first', async ({ page }) => {
  const control = await stub(page, { change: settings => Object.assign(settings.sso, {
    enabled: true, issuer: 'https://sso.example.com', client_id: 'planee', secret_saved: true, connected: 12, without_password: 4,
  }) })
  await page.goto('/system')
  const save = page.getByRole('button', { name: 'Check and save' })
  await page.getByLabel('Address of the sign-in service').fill('https://other.example.com')
  await expect(page.getByLabel('Client secret')).toHaveAttribute('required')
  await page.getByLabel('Client secret').fill('new secret')
  await save.click()
  await expect(page.getByRole('alertdialog', { name: 'Change the sign-in service?' })).toContainText('Connected accounts: 12')
  await audit(page)
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(save).toBeFocused()
  expect(control.writes).toEqual([])
  await page.getByRole('checkbox', { name: 'Allow sign-in with a company account' }).click()
  await save.click()
  const dialog = page.getByRole('alertdialog', { name: 'Turn off company sign-in?' })
  await expect(dialog).toContainText('Of these, without a password: 4')
  await dialog.getByRole('button', { name: 'Turn off' }).click()
  await expect(page.getByText('Company sign-in is off.', { exact: true })).toBeVisible()
  expect(control.writes).toHaveLength(1)
  expect(control.writes[0]!.body.enabled).toBe(false)
})

test('an old sign-in or a missing key is explained before anything is typed', async ({ page }) => {
  const control = await stub(page, { change: settings => { settings.recent_sign_in = false; settings.sso.key_available = false } })
  await page.goto('/system')
  await expect(page.getByText('To change these settings, sign in again.')).toBeVisible()
  await expect(page.getByText('The Planee server has no encryption key')).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Public address' })).toBeDisabled()
  await expect(page.getByRole('checkbox', { name: 'Allow sign-in with a company account' })).toBeDisabled()
  await audit(page)
  control.settings.recent_sign_in = true
  await page.reload()
  await expect(page.getByRole('textbox', { name: 'Public address' })).toBeEnabled()
  control.refuse = { status: 403, code: 'signInAgain' }
  await page.getByRole('button', { name: 'Save address' }).click()
  await expect(page.getByText('Nothing was saved.')).toBeVisible()
  await page.getByRole('button', { name: 'Sign in again' }).click()
  await expect.poll(() => control.signedOut).toBe(1)
  await page.waitForURL(/\/login\?local=1&next=\/system$/)
})

test('other people get no menu item and no form', async ({ page }) => {
  await stub(page, { admin: false })
  await page.goto('/system')
  await expect(page.getByText('Only Platform Admins can change system settings.')).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Public address' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Sam Admin' }).click()
  await expect(page.getByRole('menuitem', { name: 'Settings', exact: true })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'System settings' })).toHaveCount(0)
})

test('works in Persian at phone width', async ({ page, baseURL }) => {
  await page.setViewportSize({ width: 320, height: 720 })
  await page.context().addCookies([{ name: 'planee_locale', value: 'fa', url: baseURL! }])
  await stub(page, { change: settings => Object.assign(settings.sso, { enabled: true, issuer: 'https://sso.example.com', client_id: 'planee', secret_saved: true }) })
  await page.goto('/system')
  await expect(page.getByRole('heading', { name: 'تنظیمات سامانه' })).toBeVisible()
  expect(await noSideways(page)).toBe(true)
  await audit(page)
  await page.getByRole('checkbox', { name: 'اجازهٔ ورود با حساب سازمانی' }).click()
  await page.getByRole('button', { name: 'بررسی و ذخیره' }).click()
  await expect(page.getByRole('alertdialog')).toBeVisible()
  expect(await noSideways(page)).toBe(true)
  await audit(page)
})
