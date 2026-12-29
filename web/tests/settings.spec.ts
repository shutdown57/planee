import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

async function stubAccount(page: Page, initiallySignedIn = true) {
  let signedIn = initiallySignedIn
  let rejectLogout = true
  await page.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname.replace('/api/v1', '')
    if (path === '/auth/me') {
      if (!signedIn) return route.fulfill({ status: 401, json: { code: 'signInRequired' } })
      return route.fulfill({ json: { id: 'test-user', name: 'Taylor Owner', email: 'taylor@example.test', platform_admin: true } })
    }
    if (path === '/auth/logout') {
      if (rejectLogout) return route.fulfill({ status: 503, json: { code: 'databaseUnavailable' } })
      signedIn = false
      return route.fulfill({ status: 204 })
    }
    if (path === '/workspaces') return route.fulfill({ json: [{ id: 'test-workspace', name: 'Demo', role: 'owner' }] })
    if (path === '/notifications') return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
    if (path === '/events') return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
    return route.fulfill({ json: [] })
  })
  return { allowLogout: () => { rejectLogout = false } }
}

const wcagTags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']

test('account settings use the sidebar menu and apply a persisted theme before Nuxt starts', async ({ page }) => {
  await stubAccount(page)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/inbox')
  const account = page.getByRole('button', { name: 'Taylor Owner' })
  await expect(page.getByRole('link', { name: 'Workspace settings' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Select a workspace' }).click()
  await page.getByRole('menuitem', { name: 'Demo', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/test-workspace$/)
  await page.getByRole('link', { name: 'Notifications', exact: true }).click()
  await expect(page).toHaveURL(/\/inbox$/)
  await expect(page.getByRole('link', { name: 'Workspace settings' })).toBeVisible()
  await expect(page.locator('html')).toHaveClass(/\blight\b/)
  await account.press('Enter')
  await expect(page.getByRole('menuitem', { name: 'Settings', exact: true })).toBeFocused()
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
  await page.keyboard.press('Escape')
  await expect(account).toBeFocused()
  await account.press('Enter')
  await page.getByRole('menuitem', { name: 'Settings', exact: true }).press('Enter')
  await expect(page).toHaveURL(/\/settings$/)
  await expect(page.getByRole('heading', { name: 'Settings', exact: true })).toBeFocused()

  const appearance = page.getByRole('radiogroup', { name: 'Appearance' })
  await expect(appearance.getByRole('radio', { name: 'Light', exact: true })).toBeChecked()
  await appearance.getByRole('radio', { name: 'Dark', exact: true }).click()
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'dark')
  await expect.poll(() => page.evaluate(() => localStorage.getItem('planee_theme'))).toBe('dark')
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])

  // The generated HTML must apply the saved theme before the Nuxt bundle runs.
  const holdNuxt = '**/_nuxt/*.js'
  await page.route(holdNuxt, route => route.abort())
  await page.reload({ waitUntil: 'domcontentloaded' })
  await expect(page.locator('html')).toHaveClass(/\bdark\b/)
  await page.unroute(holdNuxt)
  await page.reload()
  await expect(appearance.getByRole('radio', { name: 'Dark', exact: true })).toBeChecked()

  await appearance.getByRole('radio', { name: 'System', exact: true }).click()
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'light')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'dark')
  await appearance.getByRole('radio', { name: 'Light', exact: true }).click()
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'light')
})

test('mobile account menu opens Persian settings and handles logout retries', async ({ page }) => {
  const accountApi = await stubAccount(page)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/inbox')
  const toggle = page.getByRole('button', { name: 'Toggle navigation' })
  await toggle.click()
  await page.getByRole('button', { name: 'Taylor Owner' }).press('Enter')
  await expect(page.getByRole('dialog').getByRole('menuitem', { name: 'Settings', exact: true })).toBeFocused()
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button', { name: 'Taylor Owner' })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(toggle).toBeFocused()
  await toggle.click()
  await page.getByRole('button', { name: 'Taylor Owner' }).click()
  await page.getByRole('menuitem', { name: 'Settings', exact: true }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Settings', exact: true })).toBeFocused()

  await page.getByRole('radiogroup', { name: 'Language' }).getByRole('radio', { name: 'فارسی' }).click()
  await expect(page).toHaveURL(/\/settings$/)
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expect(page.getByRole('heading', { name: 'تنظیمات', exact: true })).toBeVisible()
  await page.getByRole('radio', { name: 'تیره', exact: true }).click()
  await expect.poll(() => page.evaluate(() => localStorage.getItem('planee_theme'))).toBe('dark')
  await page.reload()
  await expect(page.getByRole('radio', { name: 'فارسی', exact: true })).toBeChecked()
  await expect(page.getByRole('radio', { name: 'تیره', exact: true })).toBeChecked()
  await page.getByRole('button', { name: 'باز یا بسته کردن ناوبری' }).click()
  await expect(page.getByRole('dialog')).toHaveCSS('right', '0px')

  const account = page.getByRole('button', { name: 'Taylor Owner' })
  await account.click()
  await page.getByRole('menuitem', { name: 'خروج از حساب' }).click()
  await expect(page.getByRole('alert')).toHaveText('پایگاه داده در دسترس نیست.')
  await expect(page).toHaveURL(/\/settings$/)
  accountApi.allowLogout()
  await account.click()
  await page.getByRole('menuitem', { name: 'خروج از حساب' }).click()
  await expect(page).toHaveURL(url => url.pathname === '/login')
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'dark')
  await expect(page.locator('html')).toHaveAttribute('lang', 'fa-IR')
  await page.goto('/settings')
  await expect(page).toHaveURL(url => url.pathname === '/login')
  await expect(page.getByRole('radio')).toHaveCount(0)
})

test('a failed language download keeps the current language and preference', async ({ page }) => {
  await stubAccount(page)
  await page.goto('/settings')
  const languages = page.getByRole('radiogroup', { name: 'Language' })
  await expect(languages.getByRole('radio', { name: 'English' })).toBeChecked()
  await page.route('**/_nuxt/*.js', route => route.abort())
  await languages.getByRole('radio', { name: 'فارسی' }).click()
  await expect(page.getByRole('alert')).toHaveText('Could not load the language. Refresh the page and try again.')
  await expect(page.locator('html')).toHaveAttribute('dir', 'ltr')
  await expect(languages.getByRole('radio', { name: 'English' })).toBeChecked()

  await page.unroute('**/_nuxt/*.js')
  await page.reload()
  await expect(languages.getByRole('radio', { name: 'English' })).toBeChecked()
  await languages.getByRole('radio', { name: 'فارسی' }).click()
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
})

test('the default workspace opens in new tabs and survives failures and lost access', async ({ page, context }) => {
  const own = { id: 'own', name: 'My workspace', role: 'owner' }
  const other = { id: 'other', name: 'Another team', role: null }
  let items = [own, other]
  let saved: string | null = null
  let failing = true
  const sent: unknown[] = []
  await context.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname.replace('/api/v1', '')
    if (path === '/auth/me') return route.fulfill({ json: { id: 'test-user', name: 'Taylor Owner', email: 'taylor@example.test', platform_admin: true, default_workspace_id: saved } })
    if (path === '/workspaces') return route.fulfill({ json: items })
    if (path === '/default-workspace' && route.request().method() === 'PUT') {
      const body = route.request().postDataJSON() as { workspace_id: string | null }
      sent.push(body)
      if (failing) return route.fulfill({ status: 503, json: { code: 'databaseUnavailable' } })
      saved = body.workspace_id
      return route.fulfill({ status: 204 })
    }
    if (path === '/notifications') return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
    if (path === '/events') return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
    return route.fulfill({ json: [] })
  })
  const opens = async (path: string, name: string, url: RegExp) => {
    const tab = await context.newPage()
    await tab.goto(path)
    await expect(tab).toHaveURL(url)
    await expect(tab.getByRole('button', { name, exact: true })).toBeVisible()
    return tab
  }

  await page.goto('/settings')
  const choice = page.getByRole('combobox', { name: 'Default workspace' })
  await expect(choice).toHaveText('Automatic')
  const pick = async (name: string) => {
    await choice.click()
    await page.getByRole('option', { name, exact: true }).click()
  }
  await pick('Another team')
  await expect(page.getByRole('alert')).toHaveText('Database unavailable')
  await expect(choice).toHaveText('Automatic')
  failing = false
  await pick('Another team')
  await expect(choice).toHaveText('Another team')
  await expect(choice).toBeFocused()
  await expect(page.getByRole('alert')).toHaveCount(0)
  // This tab had no workspace yet, so it uses the new default.
  await expect(page.getByRole('button', { name: 'Another team', exact: true })).toBeVisible()
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])

  await (await opens('/inbox', 'Another team', /\/inbox$/)).close()
  const tab = await opens('/', 'Another team', /\/w\/other$/)
  // A workspace that is already open in the tab wins over the default.
  await tab.goto('/w/own')
  await expect(tab.getByRole('button', { name: 'My workspace', exact: true })).toBeVisible()
  await tab.goto('/')
  await expect(tab).toHaveURL(/\/w\/own$/)
  await tab.close()

  await pick('Automatic')
  await expect(choice).toHaveText('Automatic')
  expect(sent).toEqual([{ workspace_id: 'other' }, { workspace_id: 'other' }, { workspace_id: null }])
  await (await opens('/', 'My workspace', /\/w\/own$/)).close()

  await pick('Another team')
  await expect(choice).toHaveText('Another team')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('radio', { name: 'فارسی', exact: true }).click()
  await expect(page.getByRole('combobox', { name: 'فضای کاری پیش‌فرض' })).toHaveText('Another team')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  expect((await new AxeBuilder({ page }).withTags(wcagTags).analyze()).violations).toEqual([])
  await page.getByRole('radio', { name: 'English', exact: true }).click()
  await expect(choice).toBeVisible()

  // Without access to the default, the person's own workspace opens and there is nothing left to choose.
  items = [own]
  const fallback = await opens('/', 'My workspace', /\/w\/own$/)
  await fallback.goto('/settings')
  await expect(fallback.getByRole('radiogroup')).toHaveCount(3)
  await expect(fallback.getByRole('combobox')).toHaveCount(0)
})
