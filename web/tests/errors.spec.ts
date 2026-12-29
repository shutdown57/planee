import { expect, test, type Page } from '@playwright/test'

const copy = {
  en: { missing: 'Page not found', home: 'Go to home', retry: 'Try again', down: 'Planee is temporarily unavailable. Try again shortly.', dir: 'ltr' },
  fa: { missing: 'صفحه یافت نشد', home: 'بازگشت به صفحهٔ اصلی', retry: 'دوباره تلاش کنید', down: 'Planee موقتاً در دسترس نیست. کمی بعد دوباره تلاش کنید.', dir: 'rtl' },
}

async function signIn(page: Page) {
  await page.route('**/api/v1/**', route => {
    switch (new URL(route.request().url()).pathname.replace('/api/v1', '')) {
      case '/auth/me': return route.fulfill({ json: { id: 'owner', name: 'Taylor Owner', email: 'owner@example.test' } })
      case '/workspaces': return route.fulfill({ json: [{ id: 'one', name: 'Design', role: 'owner' }] })
      case '/notifications': return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
      case '/events': return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
      case '/workspaces/one/projects': return route.fulfill({ json: [] })
      default: return route.fulfill({ status: 404, json: { code: 'notFound' } })
    }
  })
}

test('the web server answers every kind of address with the right status', async ({ request }) => {
  for (const path of ['/', '/login', '/invite', '/reset', '/inbox', '/my-tasks', '/settings', '/system', '/users', '/w/a', '/w/a/people', '/w/a/messages', '/w/a/my-tasks', '/w/a/projects/b']) {
    const response = await request.get(path)
    expect(response.status(), path).toBe(200)
    expect(response.headers()['cache-control'], path).toBe('no-cache')
    expect(response.headers()['x-frame-options'], path).toBe('DENY')
    expect(response.headers()['x-content-type-options'], path).toBe('nosniff')
    expect(response.headers()['referrer-policy'], path).toBe('no-referrer')
  }
  for (const path of ['/nope', '/w', '/w/a/nope', '/w/a/projects/b/c', '/metrics', '/index.html.gz', '/404.html']) {
    const response = await request.get(path)
    expect(response.status(), path).toBe(404)
    expect(response.headers()['content-type'], path).toContain('text/html')
    expect(response.headers()['cache-control'], path).toBe('no-store')
  }
  for (const path of ['/_nuxt/missing.js', '/_nuxt/', '/_planee/help']) {
    const response = await request.get(path)
    expect(response.status(), path).toBe(404)
    expect(response.headers()['cache-control'], path).toBe('no-store')
    expect(await response.text(), path).not.toContain('<html')
  }
  const missing = await request.get('/api/v1/nope')
  expect(missing.status()).toBeGreaterThanOrEqual(400)
  expect(missing.headers()['content-type']).toContain('application/problem+json')
  const large = await request.post('/api/v1/auth/login', { data: { email: 'a@example.test', password: 'x'.repeat(200_000) } })
  expect(large.status()).toBe(413)
  expect(await large.json()).toMatchObject({ status: 413, code: 'requestTooLarge' })
})

for (const locale of ['en', 'fa'] as const) {
  const text = copy[locale]
  test.describe('error pages in ' + locale, () => {
    test.beforeEach(({ context, baseURL }) => context.addCookies([{ name: 'planee_locale', value: locale, url: baseURL! }]))

    for (const signedIn of [true, false]) {
      for (const width of [375, 1280]) {
        test(`unknown address, ${signedIn ? 'signed in' : 'signed out'}, ${width}px`, async ({ page }) => {
          await page.setViewportSize({ width, height: 800 })
          if (signedIn) await signIn(page)
          const response = await page.goto('/w/one/unknown-page')
          expect(response!.status()).toBe(404)
          await expect(page.getByRole('heading', { name: text.missing, exact: true })).toBeVisible()
          await expect(page.locator('html')).toHaveAttribute('dir', text.dir)
          expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
          await page.getByRole('button', { name: text.home, exact: true }).click()
          await expect(page).toHaveURL(url => url.pathname === (signedIn ? '/' : '/login'))
          await expect(page.getByRole('heading', { name: text.missing, exact: true })).toHaveCount(0)
        })
      }
    }

    test('missing workspaces and projects offer a way back', async ({ page }) => {
      await signIn(page)
      for (const path of ['/w/gone', '/w/gone/people', '/w/one/projects/gone']) {
        await page.goto(path)
        const main = page.getByRole('main')
        await expect(main.getByRole('alert').first(), path).toBeVisible()
        await expect(main.getByRole('button', { name: text.retry, exact: true }).first(), path).toBeVisible()
        await main.getByRole('link', { name: text.home, exact: true }).click()
        await expect(page).toHaveURL(url => url.pathname === '/')
      }
    })

    test('an API outage explains itself and recovers', async ({ page }) => {
      await signIn(page)
      let down = true
      await page.route('**/api/v1/auth/me', route => down
        ? route.fulfill({ status: 502, json: { status: 502, code: 'serviceUnavailable' } })
        : route.fallback())
      await page.goto('/my-tasks')
      await expect(page.getByRole('alert')).toHaveText(text.down)
      down = false
      await page.getByRole('button', { name: text.retry, exact: true }).click()
      await expect(page.getByRole('alert').filter({ hasText: text.down })).toHaveCount(0)
      await expect(page.getByRole('main')).toBeVisible()
    })
  })
}
