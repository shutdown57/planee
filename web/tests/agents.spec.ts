import { expect, test } from '@playwright/test'

test('workspace owner provisions an agent and manages its project access', async ({ page, request }) => {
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
  await page.getByRole('tab', { name: 'People' }).click()

  const claimed = await request.post(projectAPI + '/claim', { headers: agentHeaders })
  expect(claimed.status()).toBe(200)
  await page.reload()
  await expect(page.getByText('Project lead · Codex browser test')).toBeVisible()

  await page.getByRole('link', { name: 'Workspace settings' }).click()
  await row.getByRole('button', { name: 'Revoke token' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Confirm' }).click()
  await expect(row.getByText('No token issued')).toBeVisible()
  expect((await request.get('/api/v1/agent/me', { headers: agentHeaders })).status()).toBe(401)
})
