import { expect, test } from '@playwright/test'

test('workspace owner delegates project work and sees agent updates', async ({ page, request }) => {
  test.setTimeout(60_000)
  const invite = process.env.PLANEE_TEST_AGENT_OWNER_LINK
  test.skip(!invite, 'Set PLANEE_TEST_AGENT_OWNER_LINK to a fresh development bootstrap invitation.')
  await page.goto(invite!)
  await page.getByLabel('Your name').fill('Agent workspace owner')
  await page.getByLabel('Create a password').fill('Planee agent browser test 2026!')
  await page.getByRole('button', { name: 'Accept invitation' }).click()
  await expect(page).toHaveURL(/\/w\/[0-9a-f]{32}$/)
  const workspaceID = new URL(page.url()).pathname.split('/').at(-1)!
  await page.getByRole('link', { name: 'Workspace settings' }).click()

  const agents = page.getByRole('region', { name: 'Agents', exact: true })
  await agents.getByLabel('Agent name').fill('Codex browser test')
  await agents.getByRole('button', { name: 'Add agent' }).click()
  const row = agents.getByRole('listitem').filter({ hasText: 'Codex browser test' })
  await expect(row).toBeVisible()
  await row.getByRole('checkbox', { name: 'Allow project creation' }).check()
  await expect(row.getByRole('checkbox')).toBeChecked()
  await row.getByRole('button', { name: 'Issue token' }).click()
  const tokenField = agents.getByLabel('Agent token', { exact: true })
  await expect(tokenField).toBeVisible()
  const token = await tokenField.inputValue()
  const agentHeaders = { Authorization: 'Bearer ' + token }
  const identity = await request.get('/api/v1/agent/me', { headers: agentHeaders })
  expect(identity.status()).toBe(200)
  expect(await identity.json()).toMatchObject({ name: 'Codex browser test', create_projects: true })
  await agents.getByRole('button', { name: 'Hide token' }).click()
  await expect(tokenField).toHaveCount(0)

  await page.getByRole('link', { name: 'Projects', exact: true }).click()
  await page.getByRole('button', { name: 'New project' }).click()
  await page.getByLabel('Project name').fill('Agent board')
  await page.getByRole('button', { name: 'Create project' }).click()
  await expect(page.getByRole('heading', { name: 'Agent board', exact: true })).toBeVisible()
  const projectID = new URL(page.url()).pathname.split('/').at(-1)!
  await page.getByRole('tab', { name: 'People' }).click()
  await page.getByRole('combobox', { name: 'Agent account' }).click()
  await page.getByRole('option', { name: 'Codex browser test' }).click()
  await page.getByRole('combobox', { name: 'Project role' }).click()
  await page.getByRole('option', { name: 'Manager' }).click()
  await page.getByRole('button', { name: 'Grant project access' }).click()
  await expect(page.getByRole('listitem').filter({ hasText: 'Codex browser test' })).toBeVisible()
  const projectAPI = '/api/v1/agent/workspaces/' + workspaceID + '/projects/' + projectID
  await page.getByRole('tab', { name: 'Kanban' }).click()
  await page.getByRole('button', { name: 'New task', exact: true }).click()
  await page.getByLabel('Title', { exact: true }).fill('Agent tutorial task')
  await page.getByRole('button', { name: 'Create task', exact: true }).click()
  const tutorialTask = page.getByRole('button', { name: 'Agent tutorial task', exact: true })
  await tutorialTask.click()
  await expect(page).toHaveURL(/task=[0-9a-f]{32}/)
  const taskID = new URL(page.url()).searchParams.get('task')
  const taskAPI = projectAPI + '/tasks/' + taskID
  const claim = await request.post(taskAPI + '/claim', { headers: agentHeaders })
  expect(claim.status()).toBe(200)
  const task = await claim.json()
  expect(task.assignee_id).toBeTruthy()
  const update = await request.patch(taskAPI + '/status', {
    headers: agentHeaders,
    data: { status: 'progress', version: task.version, note: 'Verify the agent tutorial' },
  })
  expect(update.status()).toBe(200)
  await page.reload()
  await expect(page.getByText('Verify the agent tutorial', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(page).toHaveURL(/\/projects\/[0-9a-f]{32}$/)
  await page.getByRole('tab', { name: 'People' }).click()
  await expect(page).toHaveURL(/\?view=people$/)

  const claimed = await request.post(projectAPI + '/claim', { headers: agentHeaders })
  expect(claimed.status()).toBe(200)
  await page.reload()
  const lead = page.locator('dl').filter({ has: page.getByText('Project lead', { exact: true }) })
  await expect(lead.locator('dd')).toHaveText('Codex browser test')

  const grants = page.getByRole('button', { name: /Project grants for Codex browser test/ })
  const beforeGrant = await request.post(projectAPI + '/tasks', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-board-card' },
    data: { title: 'Agent-managed delivery' },
  })
  expect(beforeGrant.status()).toBe(403)
  await grants.click()
  const grantDialog = page.getByRole('dialog', { name: /Project grants for Codex browser test/ })
  await grantDialog.getByRole('checkbox', { name: 'Tasks, Kanban, and schedule' }).check()
  await grantDialog.getByRole('checkbox', { name: 'Project chat' }).check()
  await grantDialog.getByRole('button', { name: 'Save settings' }).click()
  await expect(grantDialog).toBeHidden()
  await expect.poll(async () => (await (await request.get(projectAPI, { headers: agentHeaders })).json()).grants)
    .toEqual(['chat', 'tasks'])

  const syncProjectView = () => page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
  await page.getByRole('tab', { name: 'Kanban' }).click()
  const created = await request.post(projectAPI + '/tasks', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-board-card' },
    data: { title: 'Agent-managed delivery', start_date: '2026-12-22', finish_date: '2026-12-24' },
  })
  expect(created.status()).toBe(201)
  const card = await created.json()
  const moved = await request.post(projectAPI + '/tasks/' + card.id + '/move', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-board-move' },
    data: { version: card.version, status: 'progress', before_id: taskID },
  })
  expect(moved.status()).toBe(200)
  await syncProjectView()
  const inProgress = page.getByRole('group', { name: 'In progress', exact: true })
  await expect(inProgress.locator('.task-title')).toHaveText(['Agent tutorial task', 'Agent-managed delivery'])
  await inProgress.getByRole('button', { name: 'Move Agent tutorial task' }).press('Enter')
  await page.getByRole('menuitem', { name: 'Move down' }).press('Enter')
  await expect(inProgress.locator('.task-title')).toHaveText(['Agent-managed delivery', 'Agent tutorial task'])
  await page.reload()
  await expect(inProgress.locator('.task-title')).toHaveText(['Agent-managed delivery', 'Agent tutorial task'])

  await inProgress.getByRole('button', { name: 'Agent-managed delivery', exact: true }).click()
  const title = page.getByLabel('Title', { exact: true })
  await title.fill('A human draft')
  const changed = await request.patch(projectAPI + '/tasks/' + card.id, {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-board-edit' },
    data: { version: (await moved.json()).version, title: 'Updated by the agent' },
  })
  expect(changed.status()).toBe(200)
  const comment = await request.post(projectAPI + '/tasks/' + card.id + '/comments', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-task-comment' }, data: { body: 'An agent added this comment.' },
  })
  expect(comment.status()).toBe(200)
  await syncProjectView()
  await expect(page.getByText('An agent added this comment.', { exact: true })).toBeVisible()
  await expect(title).toHaveValue('A human draft')
  await expect(page.getByRole('button', { name: 'Save changes' })).toBeDisabled()
  await page.getByRole('button', { name: 'Close', exact: true }).click()

  await page.getByRole('tab', { name: 'Gantt' }).click()
  await expect(page.locator('.gantt_task_line').filter({ hasText: 'Updated by the agent' })).toBeVisible()
  const milestone = await request.post(projectAPI + '/milestones', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-gantt-milestone' },
    data: { title: 'Agent milestone', date: '2026-12-25' },
  })
  expect(milestone.status()).toBe(201)
  await syncProjectView()
  const links = page.getByRole('region', { name: 'Dependencies and milestones' })
  await expect(links.getByRole('button', { name: 'Agent milestone', exact: true })).toBeVisible()

  await page.getByRole('tab', { name: 'Chat' }).click()
  const message = await request.post(projectAPI + '/chat', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-project-message' },
    data: { body: 'An agent sent this project message.' },
  })
  expect(message.status()).toBe(201)
  await expect(page.getByText('An agent sent this project message.', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'People' }).click()
  await grants.click()
  await grantDialog.getByRole('checkbox', { name: 'Tasks, Kanban, and schedule' }).uncheck()
  await grantDialog.getByRole('button', { name: 'Save settings' }).click()
  await expect.poll(async () => (await (await request.get(projectAPI, { headers: agentHeaders })).json()).grants)
    .toEqual(['chat'])
  const afterRevoke = await request.post(projectAPI + '/tasks', {
    headers: { ...agentHeaders, 'Idempotency-Key': 'browser-board-card' },
    data: { title: 'Agent-managed delivery', start_date: '2026-12-22', finish_date: '2026-12-24' },
  })
  expect(afterRevoke.status()).toBe(403)

  await page.getByRole('button', { name: 'Language', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'فارسی' }).click()
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await page.getByRole('button', { name: /مجوزهای پروژه برای/ }).click()
  await expect(page.getByRole('checkbox', { name: 'گفت‌وگوی پروژه' })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'وظایف، کانبان و زمان‌بندی' })).not.toBeChecked()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'زبان', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'English' }).click()

  await page.getByRole('link', { name: 'Workspace settings' }).click()
  await row.getByRole('button', { name: 'Revoke token' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Confirm' }).click()
  await expect(row.getByText('No token issued')).toBeVisible()
  expect((await request.get('/api/v1/agent/me', { headers: agentHeaders })).status()).toBe(401)
})
