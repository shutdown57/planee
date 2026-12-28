import { execSync } from 'node:child_process'
import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

const adminLink = process.env.PLANEE_TEST_USERS_ADMIN_LINK
const adminEmail = process.env.PLANEE_TEST_USERS_ADMIN_EMAIL
const platformCommand = process.env.PLANEE_TEST_PLATFORM_ADMIN_COMMAND
const password = 'planee user management test 2026!'

async function accept(page: Page, invitation: string, name: string) {
  await page.goto(invitation)
  await page.getByLabel('Your name').fill(name)
  await page.getByLabel('Create a password').fill(password)
  await page.getByRole('button', { name: 'Accept invitation' }).click()
  await expect(page).toHaveURL(/\/w\//)
}

async function signIn(page: Page, email: string, secret: string) {
  await page.goto('/login')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Password', { exact: true }).fill(secret)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
}

async function audit(page: Page) {
  const result = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze()
  expect(result.violations).toEqual([])
}

test('a platform admin manages accounts from the account menu', async ({ page: admin, browser, baseURL }) => {
  test.skip(!adminLink || !adminEmail || !platformCommand, 'Set the PLANEE_TEST_USERS_ADMIN and PLANEE_TEST_PLATFORM_ADMIN_COMMAND variables.')
  test.setTimeout(60_000)
  const context = await browser.newContext({ baseURL })
  const person = await context.newPage()
  const errors: string[] = []
  for (const page of [admin, person]) page.on('pageerror', error => errors.push(error.message))
  const email = 'managed-' + Date.now() + '@example.test'
  await accept(admin, adminLink!, 'Uma Admin')

  await test.step('other accounts get no menu item, page or data', async () => {
    await admin.getByRole('button', { name: 'Uma Admin' }).click()
    await expect(admin.getByRole('menuitem', { name: 'Settings', exact: true })).toBeVisible()
    await expect(admin.getByRole('menuitem', { name: 'User management' })).toHaveCount(0)
    await admin.goto('/users')
    await expect(admin.getByText('Only Platform Admins can manage users.')).toBeVisible()
    expect((await admin.request.get('/api/v1/admin/users')).status()).toBe(403)
  })

  execSync(`${platformCommand} grant --email ${adminEmail}`, { stdio: 'pipe' })
  await admin.goto('/')
  await admin.getByRole('button', { name: 'Uma Admin' }).click()
  await admin.getByRole('menuitem', { name: 'User management' }).click()
  await expect(admin).toHaveURL(/\/users$/)
  await expect(admin.getByRole('heading', { name: 'User management' })).toBeFocused()

  await test.step('invite a person', async () => {
    await admin.getByRole('button', { name: 'Invite people' }).click()
    await admin.getByLabel('Email', { exact: true }).fill(email)
    await expect(admin.getByRole('combobox', { name: 'Workspace', exact: true })).toHaveText('User management test')
    await admin.getByRole('button', { name: 'Send invitation' }).click()
    await accept(person, await admin.getByRole('textbox', { name: 'Invitation link' }).inputValue(), 'Manny Managed')
    await admin.keyboard.press('Escape')
  })

  const search = admin.getByRole('searchbox', { name: 'Search by name or email' })
  const row = admin.getByRole('listitem').filter({ hasText: email })
  const actions = row.getByRole('button', { name: /Actions for .*Manny Managed/ })
  const act = async (item: string) => {
    await actions.click()
    await admin.getByRole('menuitem', { name: item }).click()
    const dialog = admin.getByRole('alertdialog')
    await expect(dialog).toContainText('Manny Managed')
    await dialog.getByRole('button', { name: item }).click()
  }

  await test.step('search shows the account and protects Platform Admins', async () => {
    await search.fill(adminEmail!)
    const own = admin.getByRole('listitem').filter({ hasText: adminEmail! })
    await expect(own.getByText('Platform Admin', { exact: true })).toBeVisible()
    await expect(own.getByRole('button')).toHaveCount(0)
    await search.fill(email)
    await expect(row).toContainText('User management test')
    await expect(row).toContainText('Last sign-in')
    await expect(admin.getByRole('list', { name: 'User management' }).getByRole('listitem')).toHaveCount(1)
    await audit(admin)
    await actions.click()
    await admin.getByRole('menuitem', { name: 'Suspend' }).click()
    await expect(admin.getByRole('alertdialog')).toBeVisible()
    await audit(admin)
    await admin.getByRole('button', { name: 'Cancel' }).click()
    await expect(actions).toBeFocused()
  })

  await test.step('sign out ends the open session', async () => {
    await act('Sign out everywhere')
    await expect(row.getByText('Signed out on all devices.')).toBeVisible()
    await expect(person).toHaveURL(/\/login$/)
    await signIn(person, email, password)
    await expect(person.getByRole('button', { name: 'Manny Managed' })).toBeVisible()
  })

  await test.step('a reset link sets a new password', async () => {
    await act('Reset password')
    const reset = await admin.getByRole('textbox', { name: 'Password reset link' }).inputValue()
    await admin.keyboard.press('Escape')
    await expect(admin.getByRole('dialog')).toHaveCount(0)
    const response = await person.request.post('/api/v1/auth/reset-password', {
      headers: { Origin: new URL(baseURL!).origin }, data: { token: reset.split('#')[1], password: password + ' new' },
    })
    expect(response.status()).toBe(204)
    await signIn(person, email, password + ' new')
    await expect(person.getByRole('button', { name: 'Manny Managed' })).toBeVisible()
  })

  await test.step('suspension blocks sign-in until the account is reactivated', async () => {
    await act('Suspend')
    await expect(row.getByText('Suspended', { exact: true })).toBeVisible()
    await expect(person).toHaveURL(/\/login$/)
    await signIn(person, email, password + ' new')
    await expect(person.getByRole('alert')).toHaveText('This account is suspended. Contact your Planee administrator.')
    await admin.getByRole('combobox', { name: 'Show accounts' }).click()
    await admin.getByRole('option', { name: 'Active', exact: true }).click()
    await expect(admin.getByText('No matching accounts')).toBeVisible()
    await admin.getByRole('combobox', { name: 'Show accounts' }).click()
    await admin.getByRole('option', { name: 'Suspended', exact: true }).click()
    await act('Reactivate')
    await expect(row.getByText('Account reactivated.')).toBeVisible()
    await signIn(person, email, password + ' new')
    await expect(person.getByRole('button', { name: 'Manny Managed' })).toBeVisible()
  })

  await test.step('the history and the narrow Persian layout work', async () => {
    await admin.getByRole('button', { name: 'Access history' }).click()
    const history = admin.getByRole('list', { name: 'Access history' }).getByRole('listitem').filter({ hasText: email })
    await expect(history).toHaveCount(4)
    await expect(history.first()).toContainText('Account reactivated')
    await expect(history.first()).toContainText('Uma Admin')
    await admin.setViewportSize({ width: 375, height: 800 })
    await admin.getByRole('button', { name: 'Language', exact: true }).click()
    await admin.getByRole('menuitemradio', { name: 'فارسی' }).click()
    await expect(admin.getByRole('heading', { name: 'مدیریت کاربران' })).toBeVisible()
    expect(await admin.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await audit(admin)
  })

  await test.step('losing the role closes the page', async () => {
    execSync(`${platformCommand} revoke --email ${adminEmail}`, { stdio: 'pipe' })
    await admin.getByRole('searchbox').fill('any')
    await expect(admin.getByText('فقط مدیران سامانه می‌توانند کاربران را مدیریت کنند.')).toBeVisible()
  })
  await context.close()
  expect(errors).toEqual([])
})
