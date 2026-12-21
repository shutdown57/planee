import { readFileSync } from 'node:fs'
import { expect, test } from '@playwright/test'

type Messages = { [key: string]: string | Messages }

function catalog(locale: string): Messages {
  return JSON.parse(readFileSync(new URL(`../i18n/locales/${locale}.json`, import.meta.url), 'utf8'))
}

function entries(messages: Messages, prefix = ''): [string, string][] {
  return Object.entries(messages).flatMap(([key, value]) => typeof value === 'string'
    ? [[prefix + key, value]]
    : entries(value, prefix + key + '.'))
}

test('English and Persian catalogs have the same keys and interpolation parameters', () => {
  const en = Object.fromEntries(entries(catalog('en')))
  const fa = Object.fromEntries(entries(catalog('fa')))
  expect(Object.keys(fa).sort()).toEqual(Object.keys(en).sort())
  const parameters = (message: string) => [...message.matchAll(/\{\w+\}/g)].map(match => match[0]).sort()
  for (const [key, value] of Object.entries(en)) {
    const translated = fa[key]!
    expect(translated.trim(), key).not.toBe('')
    expect(translated, key).not.toBe(value)
    expect(parameters(translated), key).toEqual(parameters(value))
  }
})

test('detects Persian on a direct auth route and persists an explicit choice', async ({ browser, baseURL }) => {
  const context = await browser.newContext({ locale: 'fa-IR', baseURL })
  const page = await context.newPage()
  try {
    await page.goto('/reset')
    await expect(page.locator('html')).toHaveAttribute('lang', 'fa-IR')
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
    await expect(page.getByText('پیوند بازنشانی را از ایمیل خود باز کنید.')).toBeVisible()
    await page.getByRole('button', { name: 'زبان', exact: true }).click()
    await page.getByRole('menuitemradio', { name: 'English' }).click()
    await expect(page.getByText('Open the reset link from your email.')).toBeVisible()
    await expect(page).toHaveURL(/\/reset$/)
    await page.reload()
    await expect(page.locator('html')).toHaveAttribute('dir', 'ltr')
    await expect(page.getByText('Choose a new password')).toBeVisible()
  } finally {
    await context.close()
  }
})

test('preserves the invitation token and renders an API error after switching language', async ({ page }) => {
  await page.route('**/api/v1/auth/invite', route => {
    expect(route.request().postDataJSON()).toEqual({ token: 'localization-test-token' })
    return route.fulfill({ json: { email: 'owner@example.test', workspace: 'Design 2026', project: '', existing_account: false } })
  })
  await page.route('**/api/v1/auth/accept-invite', route => {
    expect(route.request().postDataJSON().token).toBe('localization-test-token')
    return route.fulfill({ status: 410, json: { status: 410, code: 'invitationExpired', title: 'This invitation expired, was revoked, or was already used' } })
  })
  await page.goto('/invite#localization-test-token')
  await expect(page).toHaveURL(/\/invite$/)
  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await expect(page.getByText('پیوستن به', { exact: false })).toBeVisible()
  await page.getByLabel('نام شما', { exact: true }).fill('کاربر آزمایشی')
  await page.getByLabel('ایجاد گذرواژه', { exact: true }).fill('localization test password')
  await page.getByRole('button', { name: 'پذیرش دعوت‌نامه' }).click()
  await expect(page.getByRole('alert')).toHaveText('این دعوت‌نامه منقضی یا لغو شده یا قبلاً استفاده شده است.')
})

test('Persian scheduling round-trips through the real API and mirrors the project UI', async ({ page }) => {
  const ownerLink = process.env.PLANEE_TEST_FA_OWNER_LINK
  test.skip(!ownerLink, 'Set PLANEE_TEST_FA_OWNER_LINK to a fresh development bootstrap invitation.')
  const runtimeErrors: string[] = []
  page.on('pageerror', error => runtimeErrors.push(error.message))
  await page.goto(ownerLink!)
  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await page.getByLabel('نام شما', { exact: true }).fill('مدیر آزمایشی')
  await page.getByLabel('ایجاد گذرواژه', { exact: true }).fill('localization test password')
  await page.getByRole('button', { name: 'پذیرش دعوت‌نامه' }).click()

  await page.getByRole('button', { name: 'پروژهٔ جدید', exact: true }).click()
  await page.getByLabel('نام پروژه').fill('برنامهٔ انتشار')
  await page.getByRole('button', { name: 'ایجاد پروژه', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'برنامهٔ انتشار' })).toBeVisible()

  await page.getByRole('button', { name: 'کار جدید', exact: true }).click()
  await expect(page.getByRole('button', { name: 'بستن', exact: true })).toBeVisible()
  await page.getByLabel('عنوان', { exact: true }).fill('بازبینی نسخه')
  await page.getByLabel('تاریخ شروع').fill('۱۴۰۵/۱۰/۳۱')
  await expect(page.getByText('تاریخ معتبری با قالب نشان‌داده‌شده وارد کنید.')).toBeVisible()
  await page.getByLabel('تاریخ شروع').fill('۱۴۰۵/۱۰/۰۵')
  await page.getByLabel('تاریخ پایان').fill('١٤٠٥/١٠/٠٧')
  await page.getByLabel('برچسب‌ها').fill('نهایی، Release')
  const saved = page.waitForResponse(response => response.request().method() === 'POST' && response.url().endsWith('/tasks'))
  await page.getByRole('button', { name: 'ایجاد کار', exact: true }).click()
  expect((await saved).request().postDataJSON()).toMatchObject({
    start_date: '2026-12-26', finish_date: '2026-12-28', labels: ['نهایی', 'Release'],
  })
  await expect(page.getByRole('button', { name: 'بازبینی نسخه', exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'گانت' }).click()
  await expect(page.locator('.gantt_grid_head_cell')).toHaveText('کار')
  await expect(page.locator('.gantt_task_scale')).toContainText('دی')
  expect(await page.locator('.gantt_grid').evaluate(grid =>
    grid.getBoundingClientRect().left > document.querySelector('.gantt_task')!.getBoundingClientRect().left,
  )).toBe(true)

  const url = page.url()
  await page.getByRole('button', { name: 'زبان', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()
  await expect(page.getByRole('tab', { name: 'Gantt' })).toBeVisible()
  await expect(page.locator('.gantt_grid_head_cell')).toHaveText('Task')
  await expect(page).toHaveURL(url)

  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await page.getByRole('button', { name: 'باز یا بسته کردن ناوبری' }).click()
  await expect(page.getByRole('link', { name: 'کارهای من', exact: true })).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCSS('right', '0px')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)

  await page.getByRole('button', { name: 'مدیر آزمایشی' }).click()
  await page.getByRole('menuitem', { name: 'تنظیمات', exact: true }).click()
  await expect(page).toHaveURL(/\/settings$/)
  await page.getByRole('radio', { name: 'سیستم', exact: true }).click()
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'dark')
  await expect.poll(() => page.evaluate(() => localStorage.getItem('planee_theme'))).toBe('system')
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.goto(url)
  await expect(page.locator('html')).toHaveAttribute('data-gantt-theme', 'dark')
  await expect(page.locator('.gantt_task_scale')).toContainText('دی')
  await page.emulateMedia({ colorScheme: 'light' })
  await expect(page.locator('html')).toHaveAttribute('data-gantt-theme', 'terrace')
  await expect(page.locator('.gantt_task_scale')).toContainText('دی')
  expect(runtimeErrors).toEqual([])
})
