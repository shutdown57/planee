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
    if (path === '/workspaces/first/activity') {
      expect(url.searchParams.get('tz')).toBe('America/Los_Angeles')
      if (unavailable) {
        unavailable = false
        return route.fulfill({ status: 503, json: { code: 'databaseUnavailable' } })
      }
      return route.fulfill({ json: [
        { date: '2025-03-20', human_count: 3, agent_count: 1 },
        { date: '2025-03-21', human_count: 0, agent_count: 1 },
      ] })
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
  const card = page.getByRole('region', { name: 'Workspace activity' })
  await card.getByRole('button', { name: 'Retry' }).click()
  const grid = card.getByRole('grid')
  await expect(grid).toBeVisible()
  await expectContinuous(grid, '2024-03-22', '2025-03-21', 365)
  await expect(card.getByText('5 actions', { exact: true })).toBeVisible()
  const today = grid.getByRole('gridcell', { name: /March 21, 2025.*1 action.*Human: 0, Agent: 1/ })
  await expect(today).toHaveAttribute('tabindex', '0')
  await today.press('ArrowUp')
  const yesterday = grid.getByRole('gridcell', { name: /March 20, 2025.*4 actions.*Human: 3, Agent: 1/ })
  await expect(yesterday).toBeFocused()
  await expect(yesterday).toHaveAttribute('data-level', '3')
  await expect(card.getByText(/March 20, 2025.*Human: 3, Agent: 1/)).toBeVisible()
  await expect(grid.locator('[tabindex="0"]')).toHaveCount(1)
  await page.setViewportSize({ width: 320, height: 800 })
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await expect(today).toBeInViewport()
  expect((await new AxeBuilder({ page }).include('[aria-labelledby="' + await card.getAttribute('aria-labelledby') + '"]').withTags(['wcag2a', 'wcag2aa']).analyze()).violations).toEqual([])
  const later = card.getByRole('button', { name: 'Later dates' })
  await expect(later).toBeDisabled()
  await card.getByRole('button', { name: 'Earlier dates' }).click()
  await expect(later).toBeEnabled()
  await later.click()
  await expect(later).toBeDisabled()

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
  await page.setViewportSize({ width: 375, height: 800 })
  await expect(today).toBeInViewport()
  const chart = page.getByRole('region', { name: 'فعالیت فضای کاری' })
  const later = chart.getByRole('button', { name: 'تاریخ‌های جدیدتر' })
  await chart.getByRole('button', { name: 'تاریخ‌های قدیمی‌تر' }).click()
  await expect(later).toBeEnabled()
  await later.click()
  await expect(later).toBeDisabled()
})

test('activity refresh times out, keeps verified counts, and ignores a late response after switching workspaces', async ({ page }) => {
  await page.clock.install({ time: new Date('2025-03-21T18:00:00Z') })
  await stubActivity(page)
  let hold = false
  let release = () => {}
  await page.route('**/workspaces/first/activity?*', async route => {
    if (!hold) return route.fallback()
    await new Promise<void>(resolve => { release = resolve })
    await route.fulfill({ json: [{ date: '2025-03-21', human_count: 99, agent_count: 0 }] }).catch(() => {})
  })
  try {
    await page.goto('/w/first')
    const card = page.getByRole('region', { name: 'Workspace activity' })
    await expect(card.getByText('5 actions', { exact: true })).toBeVisible()
    const refresh = async () => {
      hold = true
      const sent = page.waitForRequest('**/workspaces/first/activity?*')
      await card.getByRole('button', { name: 'Refresh' }).click()
      await sent
    }
    await refresh()
    await page.clock.fastForward(15_100)
    await expect(card.getByRole('alert')).toHaveText('Loading workspace activity took too long.')
    await expect(card.getByText('5 actions', { exact: true })).toBeVisible()
    hold = false
    release()
    await card.getByRole('button', { name: 'Retry' }).click()
    await expect(card.getByRole('alert')).toHaveCount(0)
    await expect(card.getByText('5 actions', { exact: true })).toBeVisible()
    await expect(card.getByRole('gridcell', { name: /March 21, 2025.*1 action/ })).toBeVisible()

    await refresh()
    await page.getByRole('button', { name: 'First', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Second', exact: true }).click()
    await expect(card.getByText('0 actions', { exact: true })).toBeVisible()
    release()
    await expect(card.getByText('99 actions', { exact: true })).toHaveCount(0)
  } finally {
    release()
  }
})

test('the open chart advances at local midnight', async ({ page }) => {
  await page.clock.install({ time: new Date('2025-03-22T06:59:30Z') })
  await stubActivity(page)
  await page.goto('/w/first')
  const currentDay = page.getByRole('grid').locator('[aria-current="date"]')
  await expect(currentDay).toHaveAttribute('data-date', '2025-03-21')
  const nextRange = page.waitForRequest(request => {
    const url = new URL(request.url())
    return url.pathname.endsWith('/workspaces/first/activity') && url.searchParams.get('to') === '2025-03-23'
  })
  await page.clock.fastForward(30_500)
  await nextRange
  await expect(currentDay).toHaveAttribute('data-date', '2025-03-22')
})

test.describe('touch and contrast', () => {
  test.use({ hasTouch: true, viewport: { width: 375, height: 800 } })

  test('the chart keeps its dark palette and exposes counts in forced colors on touch screens', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('planee_theme', 'dark'))
    await page.clock.setFixedTime(new Date('2025-03-21T18:00:00Z'))
    await stubActivity(page)
    await page.goto('/w/first')
    const chart = page.getByRole('region', { name: 'Workspace activity' })
    const day = chart.getByRole('gridcell', { name: /March 20, 2025.*Human: 3, Agent: 1/ })
    await expect(page.locator('html')).toHaveClass(/\bdark\b/)
    await expect.poll(() => day.evaluate(cell => getComputedStyle(cell, '::before').backgroundColor))
      .toBe('rgb(65, 174, 144)')
    await page.emulateMedia({ forcedColors: 'active' })
    await expect.poll(() => day.evaluate(cell => getComputedStyle(cell, '::before').forcedColorAdjust)).toBe('none')
    await day.tap()
    await expect(chart.getByText(/March 20, 2025.*Human: 3, Agent: 1/)).toBeVisible()
  })
})
