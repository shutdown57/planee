import { execSync } from 'node:child_process'
import { expect, test, type Page } from '@playwright/test'

const ownerLink = process.env.PLANEE_TEST_ADMIN_OWNER_LINK
const platformLink = process.env.PLANEE_TEST_PLATFORM_ADMIN_LINK
const platformEmail = process.env.PLANEE_TEST_PLATFORM_ADMIN_EMAIL
// Runs "planee platform-admin" in the API container, for example "docker compose exec -T api planee platform-admin".
const platformCommand = process.env.PLANEE_TEST_PLATFORM_ADMIN_COMMAND
const password = 'planee admin browser test 2026!'

async function accept(page: Page, invitation: string, name?: string) {
  await page.goto(invitation)
  if (name) {
    await page.getByLabel('Your name').fill(name)
    await page.getByLabel('Create a password').fill(password)
  }
  await page.getByRole('button', { name: 'Accept invitation' }).click()
  await expect(page).toHaveURL(/\/w\//)
}

async function invite(page: Page, address: string, button = 'Invite people') {
  await page.getByRole('button', { name: button, exact: true }).click()
  await page.getByLabel('Email', { exact: true }).fill(address)
  await page.getByRole('button', { name: 'Send invitation' }).click()
  const invitation = page.getByLabel('Invitation link')
  await expect(invitation).toBeVisible()
  return invitation.inputValue()
}

test('workspace settings work for every role', async ({ page: owner, browser, baseURL }) => {
  test.skip(!ownerLink || !platformLink || !platformEmail || !platformCommand, 'Set the PLANEE_TEST_ADMIN and PLANEE_TEST_PLATFORM_ADMIN variables.')
  const open = async () => (await browser.newContext({ baseURL })).newPage()
  const [admin, member, platform] = [await open(), await open(), await open()]
  const errors: string[] = []
  for (const page of [owner, admin, member, platform]) page.on('pageerror', error => errors.push(error.message))
  const row = (page: Page, name: string) => page.getByRole('listitem').filter({ has: page.getByText(name, { exact: true }) })
  const suffix = Date.now() + '@example.test'

  await accept(owner, ownerLink!, 'Olive Owner')
  const workspace = new URL(owner.url()).pathname
  const settings = workspace + '/people'
  await owner.goto(settings)
  await accept(admin, await invite(owner, 'admin-' + suffix), 'Ada Admin')
  await owner.reload()
  await accept(member, await invite(owner, 'member-' + suffix), 'Max Member')
  await owner.reload()

  await test.step('the owner changes roles, renames and manages invitations', async () => {
    await owner.getByRole('combobox', { name: /Role for .*Ada Admin/ }).click()
    await owner.getByRole('option', { name: 'Admin', exact: true }).click()
    await expect(owner.getByRole('combobox', { name: /Role for .*Ada Admin/ })).toHaveText('Admin')
    await owner.getByLabel('Workspace name').fill('Admin panel test')
    await owner.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(owner.getByText('Workspace name updated')).toBeVisible()
    await invite(owner, 'pending-' + suffix)
    const pending = row(owner, 'pending-' + suffix)
    await pending.getByRole('button', { name: 'Resend' }).click()
    await expect(owner.getByLabel('Invitation link')).toBeVisible()
    await pending.getByRole('button', { name: 'Revoke' }).click()
    await owner.getByRole('button', { name: 'Confirm' }).click()
    await expect(pending).toHaveCount(0)
    await expect(owner.getByRole('region', { name: 'Agents', exact: true })).toBeVisible()
  })

  await test.step('an admin invites and removes members but cannot change roles', async () => {
    await admin.goto(settings)
    await expect(row(admin, 'Max Member').getByRole('button', { name: 'Remove' })).toBeVisible()
    await expect(row(admin, 'Olive Owner').getByRole('button')).toHaveCount(0)
    await expect(admin.getByRole('combobox', { name: /Role for/ })).toHaveCount(0)
    await expect(admin.getByLabel('Workspace name')).toHaveCount(0)
    await expect(admin.getByRole('region', { name: 'Agents', exact: true })).toHaveCount(0)
    await admin.getByRole('button', { name: 'Access history' }).click()
    await expect(admin.getByRole('button', { name: 'Hide access history' })).toBeVisible()
  })

  await test.step('a member can only read the roster', async () => {
    await member.goto(settings)
    await expect(row(member, 'Olive Owner')).toBeVisible()
    for (const name of ['Invite people', 'Access history', 'Remove', 'Transfer ownership?']) {
      await expect(member.getByRole('button', { name, exact: true })).toHaveCount(0)
    }
  })

  await owner.goto(workspace)
  await owner.getByRole('button', { name: 'New project' }).click()
  await owner.getByLabel('Project name').fill('Private launch')
  await owner.getByRole('button', { name: 'Create project' }).click()
  await expect(owner.getByRole('heading', { name: 'Private launch', exact: true })).toBeVisible()
  const project = new URL(owner.url()).pathname

  await test.step('a platform admin manages the workspace without seeing private projects', async () => {
    await accept(platform, platformLink!, 'Pat Platform')
    await platform.goto(settings)
    await expect(platform.getByRole('main').getByRole('alert')).toBeVisible()
    execSync(`${platformCommand} grant --email ${platformEmail}`, { stdio: 'pipe' })
    await platform.goto(settings)
    await expect(platform.getByText('Platform Admin', { exact: true }).first()).toBeVisible()
    await expect(platform.getByLabel('Workspace name')).toHaveValue('Admin panel test')
    await expect(platform.getByRole('combobox', { name: /Role for .*Max Member/ })).toBeVisible()
    await platform.getByRole('button', { name: 'Access history' }).click()
    await expect(platform.getByRole('button', { name: 'Hide access history' })).toBeVisible()
    await platform.goto(workspace)
    await expect(platform.getByText('Private launch')).toHaveCount(0)
    await platform.goto(project)
    await expect(platform.getByRole('main').getByRole('alert')).toHaveText('Not found')
  })

  await test.step('a platform admin signs in to their own workspace, or to the default they choose', async () => {
    const signInAgain = async () => {
      await platform.getByRole('button', { name: 'Pat Platform' }).click()
      await platform.getByRole('menuitem', { name: 'Sign out' }).click()
      await platform.getByLabel('Email', { exact: true }).fill(platformEmail!)
      await platform.getByLabel('Password', { exact: true }).fill(password)
      await platform.getByRole('button', { name: 'Sign in', exact: true }).click()
    }
    await platform.goto(settings)
    await signInAgain()
    // The other workspace is first by name, but they do not belong to it.
    await expect(platform.getByRole('button', { name: 'Platform admin browser test', exact: true })).toBeVisible()
    await platform.goto('/settings')
    await platform.getByRole('combobox', { name: 'Default workspace' }).click()
    await platform.getByRole('option', { name: 'Admin panel test', exact: true }).click()
    await expect(platform.getByRole('combobox', { name: 'Default workspace' })).toHaveText('Admin panel test')
    await signInAgain()
    await expect(platform).toHaveURL(url => url.pathname === workspace)
  })

  await test.step('ownership moves and the former owner keeps only admin controls', async () => {
    await owner.goto(settings)
    await row(owner, 'Ada Admin').getByRole('button', { name: 'Transfer ownership?' }).click()
    await owner.getByRole('button', { name: 'Confirm' }).click()
    await expect(row(owner, 'Ada Admin').getByText('Owner', { exact: true })).toBeVisible()
    await expect(owner.getByRole('region', { name: 'Agents', exact: true })).toHaveCount(0)
    await expect(owner.getByLabel('Workspace name')).toHaveCount(0)
  })

  await test.step('the new owner removes a manager and recovers their project', async () => {
    await admin.goto(settings)
    await row(admin, 'Olive Owner').getByRole('button', { name: 'Remove' }).click()
    await admin.getByRole('button', { name: 'Confirm' }).click()
    await expect(row(admin, 'Olive Owner')).toHaveCount(0)
    await expect(admin.getByRole('heading', { name: 'Projects without a manager' })).toBeVisible()
    const recovery = await invite(admin, 'member-' + suffix, 'Invite manager')
    await accept(member, recovery)
    await expect(member.getByRole('heading', { name: 'Private launch', exact: true })).toBeVisible()
    await owner.goto(settings)
    await expect(owner.getByRole('main').getByRole('alert')).toBeVisible()
  })

  await test.step('revoking the platform grant applies to the next request', async () => {
    await platform.goto(settings)
    await expect(platform.getByRole('button', { name: 'Access history' })).toBeVisible()
    execSync(`${platformCommand} revoke --email ${platformEmail}`, { stdio: 'pipe' })
    await platform.getByRole('button', { name: 'Access history' }).click()
    await expect(platform.getByRole('main').getByRole('alert')).toBeVisible()
    await platform.reload()
    await expect(platform.getByRole('button', { name: 'Access history' })).toHaveCount(0)
  })
  expect(errors).toEqual([])
})
