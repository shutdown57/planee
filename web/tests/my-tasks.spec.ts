import { expect, test, type Page } from '@playwright/test'

const hallmarkLink = process.env.PLANEE_TEST_TASKS_HALLMARK_LINK
const workspaceLink = process.env.PLANEE_TEST_TASKS_WORKSPACE_LINK

test('refresh cancels a pending drawer when the assignment disappears', async ({ page }) => {
  const projectPath = '/api/v1/workspaces/workspace/projects/project'
  let assigned = true
  let releaseProject!: () => void
  const projectReady = new Promise<void>(resolve => { releaseProject = resolve })
  await page.route('**/api/v1/**', async route => {
    const path = new URL(route.request().url()).pathname
    switch (path) {
      case '/api/v1/auth/me':
        return route.fulfill({ json: { id: 'owner', name: 'Owner', email: 'owner@example.test' } })
      case '/api/v1/my-tasks':
        return route.fulfill({ json: assigned ? [{
          id: 'assignment', title: 'Temporary assignment', status: 'todo', workspace_id: 'workspace',
          workspace_name: 'Workspace', project_id: 'project', project_name: 'Project',
        }] : [] })
      case projectPath:
        await projectReady
        return route.fulfill({ json: { id: 'project', name: 'Project', archived: false } }).catch(() => {
          // The client aborts this response when the assignment disappears.
        })
      case '/api/v1/notifications':
        return route.fulfill({ json: { items: [], cursor: 0, next_before: 0 } })
      case '/api/v1/events':
        return route.fulfill({ contentType: 'text/event-stream', body: 'event: ready\ndata: {}\n\n' })
      default:
        return route.fulfill({ json: [] })
    }
  })

  try {
    await page.goto('/my-tasks')
    const projectRequest = page.waitForRequest(request => new URL(request.url()).pathname === projectPath)
    await page.getByRole('button', { name: /Temporary assignment/ }).click()
    await projectRequest
    const cancelled = page.waitForEvent('requestfailed', request => new URL(request.url()).pathname === projectPath)
    assigned = false
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await expect(page.getByText('No assigned tasks', { exact: true })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'All my tasks' })).toBeFocused()
    await cancelled
  } finally {
    releaseProject()
  }
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

async function acceptWorkspace(page: Page, link: string, name?: string) {
  await page.goto(link)
  if (name) {
    await page.getByLabel('Your name').fill(name)
    await page.getByLabel('Create a password').fill('planee workspace tasks test account')
  }
  await page.getByRole('button', { name: 'Accept invitation' }).click()
  await expect(page).toHaveURL(/\/w\/[a-f0-9]{32}$/)
  return new URL(page.url()).pathname
}

test('workspace and global My Tasks preserve the selected workspace', async ({ page, browser, baseURL }) => {
  test.skip(!hallmarkLink || !workspaceLink, 'Set both My Tasks invitations for the same fresh account.')
  const hallmark = await acceptWorkspace(page, hallmarkLink!, 'Scope test owner')
  const workspace = await acceptWorkspace(page, workspaceLink!)
  const origin = new URL(page.url()).origin
  const account = await (await page.request.get('/api/v1/auth/me')).json()
  const memberships = await (await page.request.get('/api/v1/workspaces')).json()
  expect(memberships.map((item: { name: string }) => item.name)).toEqual(['Hallmark visual baseline', 'My workspace'])
  const fixture = async (path: string, project: string, title: string) => {
    const projects = '/api/v1/workspaces/' + path.split('/').at(-1) + '/projects'
    const created = await page.request.post(projects, { headers: { Origin: origin }, data: { name: project } })
    expect(created.status()).toBe(201)
    const { id } = await created.json()
    const task = await page.request.post(`${projects}/${id}/tasks`, {
      headers: { Origin: origin }, data: { title, assignee_id: account.id },
    })
    expect(task.status()).toBe(201)
    const payload = await task.json()
    return `${path}/projects/${id}?task=${payload.id}`
  }
  const hallmarkTask = await fixture(hallmark, 'Hallmark project', 'Hallmark assignment')
  await fixture(workspace, 'Delivery project', 'Delivery assignment')
  await page.reload()

  const coldTab = await browser.newContext({ baseURL, storageState: await page.context().storageState() })
  try {
    const direct = await coldTab.newPage()
    await direct.goto('/my-tasks')
    await expect(direct.getByRole('button', { name: 'Select a workspace' })).toBeVisible()
    await expect(direct.getByRole('button', { name: /Hallmark assignment/ })).toBeVisible()
    await direct.goto(`${hallmark}/my-tasks`)
    await expect(direct.getByRole('button', { name: 'Hallmark visual baseline', exact: true })).toBeVisible()
    await expect(direct.getByRole('button', { name: /Hallmark assignment/ })).toBeVisible()
    await expect(direct.getByRole('button', { name: /Delivery assignment/ })).toHaveCount(0)
    await direct.goto('/w/00000000000000000000000000000000/my-tasks')
    await expect(direct.getByRole('alert')).toHaveText('Not found')
    await expect(direct.getByRole('button', { name: 'Select a workspace' })).toBeVisible()
    await direct.getByRole('link', { name: 'All my tasks', exact: true }).click()
    await expect(direct.getByRole('button', { name: 'Hallmark visual baseline', exact: true })).toBeVisible()
    await direct.evaluate(workspaceId => {
      sessionStorage.setItem('planee-selected-workspace', JSON.stringify({ userId: 'previous-account', workspaceId }))
    }, hallmark.split('/').at(-1))
    await direct.reload()
    await expect(direct.getByRole('button', { name: 'Select a workspace' })).toBeVisible()
  } finally {
    await coldTab.close()
  }

  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await page.getByRole('link', { name: 'کارهای من', exact: true }).click()
  await expect(page).toHaveURL(origin + workspace + '/my-tasks')
  await expect(page.getByRole('button', { name: 'My workspace', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: /Delivery assignment/ })).toBeVisible()
  await expect(page.getByRole('button', { name: /Hallmark assignment/ })).toHaveCount(0)

  await page.route('**/api/v1/my-tasks', route => route.fulfill({ status: 503 }), { times: 1 })
  await page.getByRole('link', { name: 'همهٔ کارهای من', exact: true }).click()
  await expect(page).toHaveURL(origin + '/my-tasks')
  await expect(page.getByRole('alert')).toBeVisible()
  await page.getByRole('button', { name: 'تلاش دوباره' }).click()
  await expect(page.getByRole('button', { name: /Delivery assignment/ })).toContainText('My workspace')
  await page.getByRole('button', { name: /Hallmark assignment/ }).click()
  const drawer = page.getByRole('dialog')
  await expect(drawer.getByLabel('عنوان', { exact: true })).toHaveValue('Hallmark assignment')
  const projectLink = drawer.getByRole('link', { name: 'باز کردن پروژه در زبانهٔ جدید' })
  await expect(projectLink).toHaveAttribute('href', hallmarkTask)
  await expect(projectLink).toHaveAttribute('target', '_blank')
  await expect(page).toHaveURL(origin + '/my-tasks')
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await expect(page.getByRole('button', { name: 'My workspace', exact: true })).toBeVisible()
  await page.keyboard.press('Control+k')
  await expect(page.getByRole('dialog')).toContainText('My workspace')
  await page.keyboard.press('Escape')
  await page.reload()
  await expect(page.getByRole('button', { name: 'My workspace', exact: true })).toBeVisible()
  await page.goBack()
  await expect(page).toHaveURL(origin + workspace + '/my-tasks')
  await page.goForward()
  await expect(page).toHaveURL(origin + '/my-tasks')
  await expect(page.getByRole('button', { name: 'My workspace', exact: true })).toBeVisible()

  let releaseScoped!: () => void
  const slowScope = new Promise<void>(resolve => { releaseScoped = resolve })
  const scopedEndpoint = '**/api/v1/workspaces/' + workspace.split('/').at(-1) + '/my-tasks'
  await page.route(scopedEndpoint, async route => {
    await slowScope
    await route.continue().catch(() => { /* Navigation may cancel the request. */ })
  }, { times: 1 })
  const requestedScope = page.waitForRequest(scopedEndpoint)
  await page.getByRole('link', { name: 'کارهای من', exact: true }).click()
  await requestedScope
  await expect(page.getByRole('button', { name: /Hallmark assignment/ })).toHaveCount(0)
  await page.getByRole('link', { name: 'همهٔ کارهای من', exact: true }).click()
  await expect(page.getByRole('button', { name: /Hallmark assignment/ })).toBeVisible()
  releaseScoped()

  await page.setViewportSize({ width: 390, height: 844 })
  // Wait for the sidebar component to switch layouts before toggling it.
  await expect(page.locator('[data-slot="sidebar"][data-state]:not([data-mobile])')).toHaveCount(0)
  await page.getByRole('button', { name: 'باز یا بسته کردن ناوبری' }).press('Enter')
  const mobileSidebar = page.getByRole('dialog', { name: 'نوار کناری' })
  await expect(mobileSidebar).toBeVisible()
  await mobileSidebar.getByRole('link', { name: 'کارهای من', exact: true }).press('Enter')
  await expect(page).toHaveURL(origin + workspace + '/my-tasks')
  await expect(page.getByRole('button', { name: /Delivery assignment/ })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  const logout = await page.request.post('/api/v1/auth/logout', { headers: { Origin: origin } })
  expect(logout.status()).toBe(204)
  await page.reload()
  await expect(page).toHaveURL(url => url.pathname === '/login')
  expect(await page.evaluate(() => sessionStorage.getItem('planee-selected-workspace'))).toBeNull()
})
