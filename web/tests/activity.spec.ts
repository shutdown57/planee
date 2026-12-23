import { expect, test, type Locator, type Page } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'

test.use({ timezoneId: 'America/Los_Angeles' })

async function stubActivity(page: Page) {
  let unavailable = false
  await page.route('**/api/v1/**', async route => {
    const url = new URL(route.request().url())
    const path = url.pathname.replace('/api/v1', '')
    if (path === '/auth/me') return route.fulfill({ json: { id: 'my-user', name: 'Taylor', email: 'taylor@example.test' } })
    if (path === '/workspaces') return route.fulfill({ json: [{ id: 'first', name: 'First', role: 'owner' }, { id: 'second', name: 'Second', role: 'member' }] })
    if (path === '/events') return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
    if (path === '/notifications') return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
    if (path === '/workspaces/first/my-activity') {
      expect(url.searchParams.get('tz')).toBe('America/Los_Angeles')
      if (unavailable) {
        unavailable = false
        return route.fulfill({ status: 503, json: { code: 'databaseUnavailable' } })
      }
      return route.fulfill({ json: [{ date: '2025-03-20', count: 4 }, { date: '2025-03-21', count: 1 }] })
    }
    return route.fulfill({ json: [] })
  })
  return { failNext: () => { unavailable = true } }
}

async function expectContinuous(grid: Locator, start: string, last: string, length: number) {
  const values = await grid.getByRole('gridcell').evaluateAll(cells => cells.map(cell => cell.getAttribute('data-date')!).sort())
  expect(values).toHaveLength(length)
  expect(values[0]).toBe(start)
  expect(values.at(-1)).toBe(last)
  expect(values.every((date, index) => !index || Date.parse(date) - Date.parse(values[index - 1]!) === 86_400_000)).toBe(true)
}

test('the workspace heatmap fills every date, exposes keyboard details and clears when switching workspaces', async ({ page }) => {
  await page.clock.setFixedTime(new Date('2025-03-21T18:00:00Z'))
  const mock = await stubActivity(page)
  mock.failNext()
  await page.goto('/w/first')
  const card = page.getByRole('region', { name: 'My activity' })
  await card.getByRole('button', { name: 'Retry' }).click()
  const grid = card.getByRole('grid')
  await expect(grid).toBeVisible()
  await expectContinuous(grid, '2024-03-22', '2025-03-21', 365)
  await expect(card.getByText('5 actions', { exact: true })).toBeVisible()
  const today = grid.getByRole('gridcell', { name: /March 21, 2025.*1 action$/ })
  await expect(today).toHaveAttribute('tabindex', '0')
  await today.press('ArrowUp')
  const yesterday = grid.getByRole('gridcell', { name: /March 20, 2025.*4 actions$/ })
  await expect(yesterday).toBeFocused()
  await expect(yesterday).toHaveAttribute('data-level', '3')
  await expect(grid.locator('[tabindex="0"]')).toHaveCount(1)
  await page.setViewportSize({ width: 320, height: 800 })
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  expect((await new AxeBuilder({ page }).include('[aria-labelledby="' + await card.getAttribute('aria-labelledby') + '"]').withTags(['wcag2a', 'wcag2aa']).analyze()).violations).toEqual([])

  // Switch in the application so the reused page must replace its prior data.
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.getByRole('button', { name: 'First', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Second', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/second$/)
  await expect(card.getByText('0 actions', { exact: true })).toBeVisible()
  await expect(grid.locator('[data-level]:not([data-level="0"])')).toHaveCount(0)
})

test('an explicit calendar survives reload and language changes, including leap Esfand and Nowruz', async ({ page }) => {
  await page.clock.setFixedTime(new Date('2025-03-21T18:00:00Z'))
  await stubActivity(page)
  await page.goto('/settings')
  const calendar = page.getByRole('radiogroup', { name: 'Calendar' })
  await expect(calendar.getByRole('radio', { name: 'Follow language' })).toBeChecked()
  await calendar.getByRole('radio', { name: 'Jalali (Solar Hijri)' }).click()
  await page.reload()
  await expect(calendar.getByRole('radio', { name: 'Jalali (Solar Hijri)' })).toBeChecked()

  await page.goto('/w/first')
  const grid = page.getByRole('grid')
  await expect(grid).toBeVisible()
  await expectContinuous(grid, '2024-03-21', '2025-03-21', 366)
  await expect(grid.locator('[data-date="2025-03-20"]')).toHaveAccessibleName(/Esfand 30, 1403.*4 actions/)
  await expect(grid.locator('[data-date="2025-03-21"]')).toHaveAccessibleName(/Farvardin 1, 1404.*1 action/)
  await expect(grid.getByRole('rowheader').first()).toHaveText('Sat')

  await page.goto('/settings')
  await page.getByRole('radiogroup', { name: 'Language' }).getByRole('radio', { name: 'فارسی' }).click()
  const persianSettings = page.getByRole('radiogroup', { name: 'تقویم', exact: true })
  await expect(persianSettings.getByRole('radio', { name: 'هجری شمسی (جلالی)' })).toBeChecked()
  await persianSettings.getByRole('radio', { name: 'میلادی', exact: true }).click()
  await page.getByRole('button', { name: 'First', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Second', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/second$/)
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expect(grid.locator('[data-date="2025-03-21"]')).toHaveAccessibleName(/۲۰۲۵/)
  const today = grid.locator('[data-date="2025-03-21"]')
  await today.press('ArrowRight')
  await expect(grid.locator('[data-date="2025-03-14"]')).toBeFocused()
})
