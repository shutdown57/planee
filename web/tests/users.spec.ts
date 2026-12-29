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
  // Colors are only final once a dialog has faded in.
  await page.evaluate(() => Promise.allSettled(document.getAnimations().filter(item => item.effect?.getTiming().iterations !== Infinity).map(item => item.finished)))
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

  await test.step('give a person their own workspace, then let them create another', async () => {
    const ownerContext = await browser.newContext({ baseURL })
    const owner = await ownerContext.newPage()
    await admin.getByRole('button', { name: 'Invite people' }).click()
    await admin.getByLabel('Email', { exact: true }).fill('olive-' + Date.now() + '@example.test')
    await admin.getByRole('combobox', { name: 'Workspace', exact: true }).click()
    await admin.getByRole('option', { name: 'New workspace' }).click()
    await admin.getByLabel('Workspace name').fill('Olive workspace')
    await expect(admin.getByRole('listbox')).toHaveCount(0)
    await audit(admin)
    await admin.getByRole('button', { name: 'Send invitation' }).click()
    await accept(owner, await admin.getByRole('textbox', { name: 'Invitation link' }).inputValue(), 'Olive Owner')
    await admin.keyboard.press('Escape')
    await expect(owner.getByRole('button', { name: 'New project' })).toBeVisible()
    await owner.getByRole('button', { name: 'Olive workspace' }).click()
    await owner.getByRole('menuitem', { name: 'New workspace' }).click()
    await expect(owner.getByLabel('Workspace name')).toBeFocused()
    await audit(owner)
    await owner.keyboard.press('Escape')
    await expect(owner.getByRole('dialog')).toHaveCount(0)
    await owner.getByRole('button', { name: 'Olive workspace' }).click()
    await owner.getByRole('menuitem', { name: 'New workspace' }).click()
    await owner.getByLabel('Workspace name').fill('Second olive workspace')
    await owner.getByRole('button', { name: 'Create workspace' }).click()
    await expect(owner.getByRole('button', { name: 'Second olive workspace' })).toBeVisible()
    await expect(owner.getByRole('button', { name: 'New project' })).toBeVisible()
    const workspaceURL = owner.url()
    const colleague = await ownerContext.newPage()
    await colleague.goto(workspaceURL)
    await expect(colleague.getByRole('button', { name: 'New project' })).toBeVisible()
    await owner.goto(workspaceURL + '/people')
    await owner.getByRole('button', { name: 'Delete workspace' }).click()
    const confirm = owner.getByRole('button', { name: 'Delete permanently' })
    await expect(confirm).toBeDisabled()
    await owner.getByLabel('Type the workspace name to confirm').fill('Olive workspace')
    await expect(confirm).toBeDisabled()
    await audit(owner)
    await owner.keyboard.press('Escape')
    await expect(owner.getByRole('dialog')).toHaveCount(0)
    await expect(owner.getByRole('button', { name: 'Delete workspace' })).toBeFocused()
    await owner.getByRole('button', { name: 'Delete workspace' }).click()
    await owner.getByLabel('Type the workspace name to confirm').fill('Second olive workspace')
    await confirm.click()
    await expect(owner.getByRole('button', { name: 'Olive workspace', exact: true })).toBeVisible()
    expect(owner.url()).not.toBe(workspaceURL)
    await owner.getByRole('button', { name: 'Olive workspace', exact: true }).click()
    await expect(owner.getByRole('menuitem', { name: 'New workspace' })).toBeVisible()
    await expect(owner.getByRole('menuitem', { name: 'Second olive workspace' })).toHaveCount(0)
    await owner.keyboard.press('Escape')
    await colleague.goto(workspaceURL + '/people')
    await expect(colleague.getByText('This workspace is unavailable.')).toBeVisible()
    await colleague.close()

    await owner.setViewportSize({ width: 375, height: 800 })
    await owner.goto(new URL(owner.url()).pathname + '/people')
    await owner.getByRole('button', { name: 'Language', exact: true }).click()
    await owner.getByRole('menuitemradio', { name: 'فارسی' }).click()
    await owner.getByRole('button', { name: 'حذف فضای کاری' }).click()
    await owner.getByLabel('برای تأیید، نام فضای کاری را بنویسید').fill('Olive workspace')
    expect(await owner.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await audit(owner)
    await owner.getByRole('button', { name: 'حذف برای همیشه' }).click()
    await expect(owner.getByRole('heading', { name: 'فضاهای کاری شما' })).toBeVisible()
    await expect(owner).toHaveURL(/\/$/)
    await owner.getByRole('button', { name: 'فضای کاری جدید' }).click()
    await expect(owner.getByLabel('نام فضای کاری')).toBeVisible()
    await audit(owner)
    await ownerContext.close()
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
    await expect(person).toHaveURL(url => url.pathname === '/login')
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
    await expect(person).toHaveURL(url => url.pathname === '/login')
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

  await test.step('system settings are saved and appear in the history', async () => {
    const saveProxies = async (value: string) => {
      await admin.getByLabel('Proxy addresses').fill(value)
      await admin.getByRole('button', { name: 'Save proxies' }).click()
      await expect(admin.getByText('Saved.', { exact: true })).toBeVisible()
      await admin.reload()
      await expect(admin.getByLabel('Proxy addresses')).toHaveValue(value)
    }
    await admin.getByRole('button', { name: 'Uma Admin' }).click()
    await admin.getByRole('menuitem', { name: 'System settings' }).click()
    await saveProxies('192.0.2.250')
    await saveProxies('')
    await admin.getByRole('checkbox', { name: 'Allow sign-in with a company account' }).click()
    await admin.getByLabel('Address of the sign-in service').fill('http://127.0.0.1:1')
    await admin.getByLabel('Client ID').fill('planee')
    await admin.getByLabel('Client secret').fill('unused')
    await admin.getByRole('button', { name: 'Check and save' }).click()
    await expect(admin.getByLabel('Address of the sign-in service')).toHaveAccessibleDescription(/Nothing was saved/)
    expect((await person.request.get('/api/v1/admin/system-settings')).status()).toBe(403)
    await admin.goto('/users')
    await admin.getByRole('button', { name: 'Access history' }).click()
    await expect(admin.getByRole('list', { name: 'Access history' }).getByRole('listitem').filter({ hasText: '192.0.2.250/32' })).toContainText('Trusted proxies changed')
    await admin.getByRole('button', { name: 'Hide access history' }).click()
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
