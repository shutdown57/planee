import { readFileSync } from 'node:fs'
import { AxeBuilder } from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { helpAssets, helpResourcePath, helpTopics } from '../app/help/catalog'

test('signed-out users cannot access Help or its private files', async ({ page, request }) => {
  for (const path of ['/help', '/help/agents', '/help/unknown-article', '/HELP/agents']) {
    const response = await request.get(path, { maxRedirects: 0 })
    expect(response.status(), path).toBe(302)
    expect(response.headers().location).toBe('/login?next=' + path)
    expect(response.headers()['cache-control']).toContain('no-store')
  }
  for (const method of ['GET', 'HEAD']) {
    for (const file of ['en.json', 'fa.json', ...Object.values(helpAssets)]) {
      const response = await request.fetch(helpResourcePath + file, { method })
      expect(response.status(), method + ' ' + file).toBe(401)
      expect(response.headers()['cache-control']).toContain('no-store')
    }
  }
  const legacy = ['SKILL.CFEtT8lV.md', 'openapi.D9lm4IjY.json']
  for (const file of legacy) expect((await request.get('/_nuxt/' + file)).status()).toBe(404)

  await page.goto('/help/agents#connect')
  await expect(page).toHaveURL(url => url.pathname === '/login')
  for (const path of ['/login', '/invite', '/reset']) {
    await page.goto(path)
    await expect(page.getByRole('main')).toBeVisible()
    await expect(page.getByRole('link', { name: /help/i })).toHaveCount(0)
  }
})

test('signed-out users can recover from missing links and email in both languages', async ({ page }) => {
  await page.goto('/invite')
  await expect(page.getByText('Open the complete invitation link you received.', { exact: false })).toBeVisible()
  await page.goto('/reset')
  await page.getByRole('link', { name: 'Request a new reset link' }).click()
  await expect(page.getByRole('heading', { name: 'Reset your password' })).toBeVisible()
  await page.route('**/api/v1/auth/forgot-password', route => route.fulfill({ status: 204 }))
  await page.getByLabel('Email', { exact: true }).fill('help-recovery-missing@example.test')
  await page.getByRole('button', { name: 'Send reset link', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('If an account matches')
  await expect(page.getByText('If the email does not arrive', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await expect(page.getByText('اگر ایمیل نرسید', { exact: false })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await page.goto('/reset')
  await expect(page.getByRole('link', { name: 'درخواست پیوند بازنشانی تازه' })).toHaveAttribute('href', '/login?recover=1')
})

test.describe('authenticated Help Center', () => {
  const password = 'Planee help browser test password!'
  const invitation = process.env.PLANEE_TEST_HELP_OWNER_LINK
  let cookies: Awaited<ReturnType<import('@playwright/test').BrowserContext['cookies']>>
  test.skip(!invitation, 'Set PLANEE_TEST_HELP_OWNER_LINK to a fresh bootstrap invitation.')

  test.beforeAll(async ({ browser, baseURL }) => {
    const context = await browser.newContext({ baseURL })
    try {
      const page = await context.newPage()
      await page.goto(invitation!)
      await page.getByLabel('Your name').fill('Help test owner')
      await page.getByLabel('Create a password').fill(password)
      await page.getByRole('button', { name: 'Accept invitation' }).click()
      await expect(page).toHaveURL(/\/w\//)
      cookies = await context.cookies()
    } finally {
      await context.close()
    }
  })

  test.beforeEach(async ({ context }) => { await context.addCookies(cookies) })

  test('signed-in help loads deep links, guides, and original downloads', async ({ page }) => {
    await page.goto('/help/agents#connect')
    await expect(page.getByRole('heading', { name: 'Connect a coding agent', exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Register MCP and verify the account' })).toBeFocused()
    await expect(page.getByRole('link', { name: 'Return to Planee' })).toHaveAttribute('href', '/')
    for (const [topic, file, source] of [
      ['skill', 'SKILL.md', 'skills/planee/SKILL.md'],
      ['agent-reference', 'openapi.json', 'api/openapi.json'],
    ]) {
      await page.goto('/help/' + topic)
      const link = page.getByRole('link', { name: 'Download ' + file })
      await expect(link).toHaveAttribute('download', file)
      const href = await link.getAttribute('href')
      const response = await page.context().request.get(href!)
      expect(response.ok()).toBe(true)
      expect(response.headers()['cache-control']).toContain('no-store')
      expect(await response.body()).toEqual(readFileSync(new URL('../../' + source, import.meta.url)))
    }
    await page.goto('/help/agents#install')
    for (const [file, magic] of [
      ['planee-agent-linux-amd64', '\x7fELF'],
      ['planee-agent-linux-arm64', '\x7fELF'],
      ['planee-agent-windows-amd64.exe', 'MZ'],
    ] as const) {
      const link = page.getByRole('link', { name: 'Download ' + file })
      await expect(link).toHaveAttribute('download', file)
      const response = await page.context().request.get((await link.getAttribute('href'))!)
      expect(response.ok()).toBe(true)
      expect(response.headers()['cache-control']).toContain('no-store')
      const body = await response.body()
      expect(body.subarray(0, magic.length).toString('latin1')).toBe(magic)
      expect(body.length).toBeGreaterThan(1_000_000)
    }
    await expect(page.locator('section:has(> h2#install)').getByText('PowerShell', { exact: true })).toHaveCount(2)

    await page.goto('/help/account#certificate')
    const certificate = page.locator('section:has(> h2#certificate)')
    const download = certificate.getByRole('link', { name: 'Download planee-root-ca.crt' })
    await expect(download).toHaveAttribute('download', 'planee-root-ca.crt')
    // The test server uses plain HTTP, so it has no certificate authority.
    expect((await page.context().request.get((await download.getAttribute('href'))!)).status()).toBe(404)
    await expect(certificate.getByText('PowerShell', { exact: true })).toHaveCount(2)
    for (const command of ['Import-Certificate', 'trust-source/anchors/', 'update-ca-certificates', '/etc/pki/ca-trust/source/anchors/']) {
      await expect(certificate.locator('code').filter({ hasText: command })).toBeVisible()
    }
    await page.getByRole('button', { name: 'Language', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
    await expect(page.getByRole('heading', { name: 'اعتماد به گواهی Planee' })).toBeVisible()
    await expect(certificate.locator('code').filter({ hasText: 'Import-Certificate' })).toBeVisible()
    await page.getByRole('button', { name: 'زبان', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'English' }).click()

    await page.goto('/help/unknown-article')
    await expect(page.getByRole('heading', { name: 'Help article not found' })).toBeVisible()
    await page.getByRole('link', { name: 'All help topics' }).click()
    await expect(page.getByRole('heading', { name: 'Help Center', exact: true })).toBeVisible()
  })

  test('agent tutorial explains task editing and recovery in both languages', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await page.goto('/help/agents#try')
    const exercise = page.locator('section:has(> h2#try)')
    const recovery = page.locator('section:has(> h2#troubleshoot)')
    const reference = page.getByRole('table').getByRole('row').filter({ hasText: 'list_task_activity' })

    await expect(exercise).toContainText('Set its start date to 2026-12-22, its finish date to 2026-12-24, and its priority to High')
    await expect(exercise).toContainText('get_task')
    await exercise.getByRole('button', { name: 'Copy prompt' }).click()
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('its priority to High')
    await expect(recovery).toContainText('interactive Codex session')
    await expect(recovery).toContainText('agentProjectGrantRequired')
    await exercise.getByRole('link', { name: 'Set up project grants' }).click()
    await expect(page).toHaveURL(/\/help\/agents#provision$/)
    await expect(page.locator('h2#provision')).toBeFocused()
    await exercise.getByRole('link', { name: 'Look up task editing tools' }).click()
    await expect(page).toHaveURL(/\/help\/agent-reference#tools$/)
    await expect(reference).toContainText('a fresh request_key')
    await expect(reference).toContainText('null')

    await page.goto('/help/agents#try')
    await page.getByRole('button', { name: 'Language', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(exercise).toContainText('اولویت را زیاد بگذار')
    await expect(exercise).toContainText('get_task')
    await exercise.getByRole('button', { name: 'کپی درخواست' }).click()
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('اولویت را زیاد بگذار')
    await expect(recovery).toContainText('نشست تعاملی Codex')
    await expect(recovery).toContainText('agentProjectGrantRequired')
    await exercise.getByRole('link', { name: 'تنظیم مجوزهای پروژه' }).click()
    await expect(page).toHaveURL(/\/help\/agents#provision$/)
    await expect(page.locator('h2#provision')).toBeFocused()
    await exercise.getByRole('link', { name: 'مشاهدهٔ ابزارهای ویرایش کار' }).click()
    await expect(page).toHaveURL(/\/help\/agent-reference#tools$/)
    await expect(reference).toContainText('نسخهٔ فعلی کار')
  })

  test('Persian and English search, keyboard focus, and mobile reflow', async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 800 })
    await page.goto('/help')
    const field = page.getByRole('searchbox', { name: 'Search help' })
    await field.fill('SKILL.md')
    await field.press('Enter')
    await expect(page).toHaveURL(/\?q=SKILL.md$/)
    await expect(page.getByRole('link', { name: /Use the Planee skill/ })).toBeVisible()
    await page.getByRole('button', { name: 'Language', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
    await expect(page).toHaveURL(/\?q=SKILL.md$/)
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(page.locator('html')).toHaveAttribute('lang', 'fa-IR')
    const persian = page.getByRole('searchbox', { name: 'جست‌وجوی راهنما' })
    await persian.fill('نقطه‌عطف')
    await persian.press('Enter')
    await page.getByRole('link', { name: /زمان‌بندی کار با گانت/ }).click()
    await expect(page).toHaveURL(/\/help\/schedule#milestone$/)
    await expect(page.getByRole('heading', { name: 'ساخت و ویرایش نقطهٔ عطف' })).toBeFocused()
    await page.getByRole('button', { name: 'زبان', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'English' }).click()
    await expect(page).toHaveURL(/\/help\/schedule#milestone$/)
    await expect(page.getByRole('heading', { name: 'Create and edit a milestone' })).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('dir', 'ltr')
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
    await page.goto('/help?q=Aging%20work')
    await expect(page.getByRole('main').locator('a[href="/help/projects#aging"]')).toBeVisible()
    await page.getByRole('button', { name: 'Language', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
    await page.getByRole('searchbox', { name: 'جست‌وجوی راهنما' }).fill('عمر كارهاي فعال')
    await page.getByRole('searchbox', { name: 'جست‌وجوی راهنما' }).press('Enter')
    await page.getByRole('main').locator('a[href="/help/projects#aging"]').click()
    await expect(page.getByRole('heading', { name: 'بررسی عمر کارهای فعال' })).toBeFocused()
    await page.getByRole('button', { name: 'زبان', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'English' }).click()
    await page.goto('/help?q=unfindableexample')
    await expect(page.getByRole('status')).toContainText('No help articles matched')
  })

  test('project tabs, task search, and the task drawer link to their own procedures', async ({ page }) => {
    await page.goto('/')
    await expect(page).toHaveURL(/\/w\//)
    const workspace = new URL(page.url())
    const projectResponse = await page.request.post('/api/v1/workspaces/' + workspace.pathname.split('/')[2] + '/projects', {
      headers: { Origin: workspace.origin }, data: { name: 'Help procedures' },
    })
    expect(projectResponse.status()).toBe(201)
    const project = await projectResponse.json()
    const url = workspace.pathname + '/projects/' + project.id
    const taskURL = '/api/v1/workspaces/' + workspace.pathname.split('/')[2] + '/projects/' + project.id + '/tasks'
    const headers = { Origin: workspace.origin }
    const created = await page.request.post(taskURL, { headers, data: { title: 'Test conflicting edits', status: 'todo' } })
    expect(created.status()).toBe(201)
    const task = await created.json()

    await page.goto(url)
    const screenHelp = page.getByRole('link', { name: 'Help with this screen', exact: true })
    for (const [tab, href] of [
      ['Kanban', '/help/tasks#board'],
      ['List', '/help/tasks#details'],
      ['Gantt', '/help/schedule#dates'],
      ['Aging work', '/help/projects#aging'],
      ['Chat', '/help/messages#project-chat'],
      ['People', '/help/people#invite'],
    ]) {
      await page.getByRole('tab', { name: tab, exact: true }).click()
      await expect(screenHelp).toHaveAttribute('href', href!)
    }
    await page.getByRole('button', { name: 'Search', exact: true }).click()
    const search = page.getByRole('dialog', { name: 'Search tasks' })
    await search.getByRole('link', { name: 'Help with this screen' }).click()
    await expect(page.getByRole('heading', { name: 'Search the active workspace' })).toBeFocused()

    await page.goto(url + '?task=' + task.id)
    const drawer = page.getByRole('dialog', { name: 'Task details' })
    const title = drawer.getByLabel('Title', { exact: true })
    await expect(title).toHaveValue('Test conflicting edits')
    await expect(drawer.getByRole('link', { name: 'Help with this screen' })).toHaveAttribute('href', '/help/tasks#details')
    await title.fill('My local draft')
    const remoteUpdate = await page.request.put(taskURL + '/' + task.id, {
      headers, data: { title: 'Teammate’s saved edit', status: 'todo', priority: 'none', version: task.version },
    })
    expect(remoteUpdate.ok()).toBe(true)
    await drawer.getByRole('button', { name: 'Save changes' }).click()
    await expect(drawer.getByRole('link', { name: 'Help with this screen' })).toHaveAttribute('href', '/help/tasks#conflicts')
    await drawer.getByRole('button', { name: 'Keep my draft' }).click()
    await expect(title).toHaveValue('My local draft')
    await expect(drawer.getByRole('button', { name: 'Save changes' })).toBeEnabled()

    const latest = await remoteUpdate.json()
    const secondUpdate = await page.request.put(taskURL + '/' + task.id, {
      headers, data: { title: 'Latest saved edit', status: 'todo', priority: 'none', version: latest.version },
    })
    expect(secondUpdate.ok()).toBe(true)
    await drawer.getByRole('button', { name: 'Save changes' }).click()
    await drawer.getByRole('button', { name: 'Load saved task' }).click()
    await expect(title).toHaveValue('Latest saved edit')

    await title.fill('Draft while a teammate completes the task')
    const saved = await secondUpdate.json()
    const completion = await page.request.put(taskURL + '/' + task.id, {
      headers, data: { title: saved.title, status: 'done', priority: 'none', version: saved.version },
    })
    expect(completion.ok()).toBe(true)
    const completed = await completion.json()
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(drawer.locator(`time[datetime="${completed.completed_at}"]`)).toBeVisible({ timeout: 15_000 })
    await expect(title).toHaveValue('Draft while a teammate completes the task')
    await expect(drawer.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  })

  for (const locale of ['en-US', 'fa-IR']) {
    test('help pages pass accessibility checks in ' + locale, async ({ browser, baseURL, page: signedIn }) => {
      const storageState = await signedIn.context().storageState()
      storageState.cookies = storageState.cookies.filter(cookie => cookie.name !== 'planee_locale')
      const context = await browser.newContext({ baseURL, locale, storageState, viewport: { width: 360, height: 800 } })
      try {
        const page = await context.newPage()
        for (const path of ['/help', '/help/agent-reference', '/help/agents']) {
          await page.goto(path)
          await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toBeVisible()
          await expect(page.locator('html')).toHaveAttribute('lang', locale)
          const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
          expect(results.violations, path).toEqual([])
          expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(360)
        }
      } finally {
        await context.close()
      }
    })
  }

  test('every article renders all its section anchors in both languages', async ({ page }) => {
    for (const language of ['en', 'fa']) {
      for (const [topic, meta] of Object.entries(helpTopics)) {
        await page.goto('/help/' + topic)
        const main = page.getByRole('main')
        await expect(main.getByRole('heading', { level: 1 })).toBeVisible()
        await expect(page.locator('html')).toHaveAttribute('lang', language === 'en' ? 'en-US' : 'fa-IR')
        for (const id of meta.sections) {
          await expect(main.locator('h2[id="' + id + '"]')).toBeVisible()
        }
      }
      if (language === 'en') {
        await page.getByRole('button', { name: 'Language', exact: true }).click()
        await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
        await expect(page.locator('html')).toHaveAttribute('lang', 'fa-IR')
      }
    }
  })

  test('revoked sessions lose access and Back cannot restore the article', async ({ page, browser, baseURL }) => {
    const context = await browser.newContext({ baseURL })
    try {
      const me = await page.context().request.get('/api/v1/auth/me')
      const { email } = await me.json()
      const separate = await context.newPage()
      await separate.goto('/login')
      await separate.getByLabel('Email', { exact: true }).fill(email)
      await separate.getByLabel('Password', { exact: true }).fill(password)
      await separate.getByRole('button', { name: 'Sign in', exact: true }).click()
      await expect(separate.getByRole('link', { name: 'Help', exact: true })).toBeVisible()
      await separate.goto('/help/agents')
      await expect(separate.getByRole('heading', { name: 'Connect a coding agent', exact: true })).toBeVisible()
      await separate.goto('/help/skill')
      await expect(separate.getByRole('heading', { name: 'Use the Planee skill', exact: true })).toBeVisible()
      const session = await context.cookies()
      const logout = await context.request.post('/api/v1/auth/logout', { headers: { Origin: new URL(baseURL!).origin } })
      expect(logout.status()).toBe(204)
      // Replay the original cookie to verify server-side revocation independently of cookie clearing.
      await context.addCookies(session)
      for (const file of ['en.json', 'fa.json', ...Object.values(helpAssets)]) {
        expect((await context.request.get(helpResourcePath + file)).status()).toBe(401)
      }
      await separate.goBack()
      await expect(separate).toHaveURL(url => url.pathname === '/login')
      await expect(separate.getByRole('heading', { name: 'Connect a coding agent', exact: true })).toHaveCount(0)
    } finally {
      await context.close()
    }
  })

  test('a failed protected content request exposes no article', async ({ page }) => {
    await page.route('**' + helpResourcePath + 'en.json', route => route.fulfill({ status: 503 }))
    await page.goto('/help/agents')
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Connect a coding agent', exact: true })).toHaveCount(0)
  })
})
