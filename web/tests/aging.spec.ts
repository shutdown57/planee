import { expect, test } from '@playwright/test'

const ownerLink = process.env.PLANEE_TEST_AGING_OWNER_LINK

test('Aging work opens task details, refreshes on edits, and supports Persian', async ({ page }) => {
  test.skip(!ownerLink, 'Set PLANEE_TEST_AGING_OWNER_LINK to a fresh development bootstrap invitation.')
  await page.goto(ownerLink!)
  await page.getByLabel('Your name').fill('Aging work owner')
  await page.getByLabel('Create a password').fill('planee aging work test account')
  await page.getByRole('button', { name: 'Accept invitation' }).click()
  await expect(page).toHaveURL(/\/w\//)

  await page.getByRole('button', { name: 'New project' }).click()
  await page.getByLabel('Project name').fill('Delivery workflow')
  await page.getByRole('button', { name: 'Create project' }).click()
  await expect(page.getByRole('heading', { name: 'Delivery workflow' })).toBeVisible()
  const project = new URL(page.url())
  const [, , workspaceID, , projectID] = project.pathname.split('/')
  const tasksURL = `/api/v1/workspaces/${workspaceID}/projects/${projectID}/tasks`

  await page.getByRole('tab', { name: 'Aging work' }).click()
  await expect(page.getByText('No tasks in progress or blocked')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Help with this screen' })).toHaveAttribute('href', /\/help\/projects.*#aging$/)

  const create = async (title: string, status: string) => {
    const result = await page.request.post(tasksURL, { headers: { Origin: project.origin }, data: { title, status } })
    expect(result.status()).toBe(201)
  }
  await create('Waiting on review', 'blocked')
  await create('Testing changes', 'progress')
  await create('Upcoming work', 'todo')

  const aging = page.getByRole('region', { name: 'Aging work' })
  await page.route('**/aging-work', route => route.fulfill({ status: 503 }), { times: 1 })
  await aging.getByRole('button', { name: 'Refresh' }).click()
  await expect(aging.getByRole('alert')).toBeVisible()
  await aging.getByRole('button', { name: 'Retry' }).click()
  await expect(aging.getByRole('listitem')).toHaveCount(2)
  await expect(aging.getByRole('listitem').first()).toContainText('Waiting on review')
  await expect(aging.getByRole('listitem').first()).toContainText('Blocked')
  await expect(aging.getByRole('listitem').first()).toContainText('Just started')
  await aging.getByRole('button', { name: 'Waiting on review' }).click()
  const drawer = page.getByRole('dialog')
  await expect(drawer.getByLabel('Title', { exact: true })).toHaveValue('Waiting on review')
  await drawer.getByLabel('Status', { exact: true }).click()
  await page.getByRole('option', { name: 'Done', exact: true }).click()
  await drawer.getByRole('button', { name: 'Save changes' }).click()
  await expect(drawer).toBeHidden()
  await expect(aging.getByRole('listitem')).toHaveCount(1)
  await expect(aging.getByRole('listitem')).toContainText('Testing changes')

  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await expect(page.getByRole('tab', { name: 'عمر کارهای فعال' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('region', { name: 'عمر کارهای فعال' })).toContainText('در حال انجام')
  await page.getByRole('region', { name: 'عمر کارهای فعال' }).getByRole('button', { name: 'Testing changes' }).click()
  await expect(page.getByRole('dialog').getByLabel('عنوان', { exact: true })).toHaveValue('Testing changes')
})
