import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

const wcagTags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']
interface Start { action: string; next: string; silent: boolean }

// The provider is replaced by the page it would send the browser back to.
async function stub(page: Page, options: { enabled?: boolean; signedIn?: boolean; connected?: boolean; back?: (start: Start) => string }) {
  const starts: Start[] = []
  let signedIn = options.signedIn ?? false
  await page.route('**/api/v1/**', async route => {
    const url = new URL(route.request().url())
    const path = url.pathname.replace('/api/v1', '')
    if (path === '/auth/sso') return route.fulfill({ json: { enabled: options.enabled ?? true } })
    if (path.startsWith('/auth/sso/')) {
      const start = { action: path.split('/').pop()!, ...route.request().postDataJSON() } as Start
      starts.push(start)
      return route.fulfill({ json: { url: url.origin + (options.back?.(start) ?? '/login?local=1&next=' + encodeURIComponent(start.next)) } })
    }
    if (path === '/auth/login') return route.fulfill({ json: {} })
    if (path === '/auth/logout') {
      signedIn = false
      return route.fulfill({ json: { url: url.origin + '/login?local=1' } })
    }
    if (path === '/auth/invite') return route.fulfill({ json: { email: 'new@example.test', workspace: 'Demo', project: '', existing_account: false } })
    if (path === '/auth/me') {
      if (!signedIn) return route.fulfill({ status: 401, json: { code: 'signInRequired' } })
      return route.fulfill({ json: { id: 'person', name: 'Taylor', email: 'taylor@example.test', platform_admin: false, sso_connected: options.connected ?? false } })
    }
    if (path === '/notifications') return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
    if (path === '/events') return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
    return route.fulfill({ json: [] })
  })
  return starts
}

const companyButton = (page: Page) => page.getByRole('button', { name: 'Continue with company account' })

test('checks for a company session once, then offers both ways to sign in', async ({ page }) => {
  const starts = await stub(page, {})
  await page.goto('/inbox')
  await expect(companyButton(page)).toBeVisible()
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  expect(starts).toEqual([{ action: 'login', next: '/inbox', silent: true }])
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
  await companyButton(page).click()
  await expect.poll(() => starts.length).toBe(2)
  expect(starts[1]).toEqual({ action: 'login', next: '/inbox', silent: false })
  // The button was used on another address of this installation: nobody has to click it twice.
  await page.goto('/login?company=1&next=/inbox')
  await expect.poll(() => starts.length).toBe(3)
  expect(starts[2]).toEqual({ action: 'login', next: '/inbox', silent: false })
})

test('stays a password page when company sign-in is off or unreachable', async ({ page }) => {
  const starts = await stub(page, { enabled: false })
  await page.goto('/login')
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  await expect(companyButton(page)).toHaveCount(0)
  expect(starts).toEqual([])
  await page.route('**/api/v1/auth/sso', route => route.fulfill({ json: { enabled: true } }))
  await page.route('**/api/v1/auth/sso/login', route => route.fulfill({ status: 503, json: { code: 'ssoUnavailable' } }))
  await page.goto('/login')
  await expect(page.getByText('The company sign-in service is unavailable.')).toBeVisible()
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
})

test('explains problems and connects an existing account after one password sign-in', async ({ page }) => {
  const starts = await stub(page, { back: () => '/reset' })
  await page.goto('/login?sso=ssoDenied')
  await expect(page.getByText('Your company account does not have access to Planee.')).toBeVisible()
  await page.goto('/login?sso=notARealCode')
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await page.goto('/login?sso=ssoConnect&next=%2Finbox')
  await expect(page.getByRole('status')).toContainText('Sign in with its password once')
  await expect(companyButton(page)).toHaveCount(0)
  await page.getByLabel('Email').fill('taylor@example.test')
  await page.getByLabel('Password', { exact: true }).fill('a password for the test')
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page).toHaveURL(/\/reset$/)
  expect(starts).toEqual([{ action: 'connect', next: '/inbox', silent: false }])
})

test('an invitation survives the company sign-in page', async ({ page }) => {
  const starts = await stub(page, { back: start => start.next })
  const tokens: string[] = []
  page.on('request', request => { if (request.url().endsWith('/auth/invite')) tokens.push(request.postDataJSON().token) })
  await page.goto('/invite#the-token')
  await companyButton(page).click()
  await expect.poll(() => tokens).toEqual(['the-token', 'the-token'])
  await expect(page.getByRole('heading', { name: /Demo/ })).toBeVisible()
  expect(starts).toEqual([{ action: 'login', next: '/invite', silent: false }])
  expect(await page.evaluate(() => sessionStorage.getItem('planee-invitation'))).toBeNull()
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
})

test('Settings connects the company account, and signing out follows the provider', async ({ page }) => {
  await stub(page, { signedIn: true, back: () => '/settings?sso=ssoExpired' })
  await page.goto('/settings')
  await page.getByRole('button', { name: 'Connect company account' }).click()
  await expect(page.getByText('This sign-in expired or was started in another browser.')).toBeVisible()
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
  await page.getByRole('button', { name: 'Taylor' }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login\?local=1$/)
  await expect(companyButton(page)).toBeVisible()
})

test('company sign-in fits a phone in Persian', async ({ browser, baseURL }) => {
  const context = await browser.newContext({ locale: 'fa-IR', baseURL, viewport: { width: 360, height: 740 } })
  const page = await context.newPage()
  try {
    await stub(page, { signedIn: true, connected: true })
    await page.goto('/settings')
    await expect(page.getByText('حساب سازمانی شما متصل است.')).toBeVisible()
    await context.clearCookies()
    await page.unrouteAll()
    await stub(page, {})
    await page.goto('/login')
    await expect(page.getByRole('button', { name: 'ادامه با حساب سازمانی' })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
  } finally {
    await context.close()
  }
})
